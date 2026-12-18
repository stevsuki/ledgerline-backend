package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/internal/mocks"
)

type sharedFixture struct {
	repo    *mocks.SharedBudgetRepository
	users   *mocks.UserRepository
	service domain.SharedBudgetService
}

func newSharedFixture() sharedFixture {
	repo := &mocks.SharedBudgetRepository{}
	users := &mocks.UserRepository{}
	return sharedFixture{
		repo:    repo,
		users:   users,
		service: NewSharedBudgetService(repo, users, &mocks.TxManager{}, &mocks.AuditLogRepository{}),
	}
}

func sharedView(role domain.SharedRole) *domain.SharedBudget {
	return &domain.SharedBudget{
		ID:             uuid.New(),
		OwnerID:        uuid.New(),
		Name:           "Household",
		Currency:       domain.CurrencyIDR,
		ViewerRole:     role,
		ViewerMemberID: uuid.New(),
	}
}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()
	require.Error(t, err)
	domainErr, ok := domain.AsError(err)
	require.True(t, ok, "expected a domain error, got %v", err)
	assert.Equal(t, code, domainErr.Code)
}

func TestSharedBudget_Figures(t *testing.T) {
	t.Parallel()

	budget := domain.SharedBudget{
		Categories: []domain.SharedCategory{
			{MonthlyLimit: 5_000_000, Spent: 4_925_000},
			{MonthlyLimit: 4_000_000, Spent: 2_315_000},
		},
		Spent:       7_240_000,
		Contributed: 9_000_000,
	}

	assert.Equal(t, int64(9_000_000), budget.Limit())
	assert.Equal(t, int64(1_760_000), budget.Balance())
	assert.Equal(t, 80, budget.UsedPercent(), "floored, never rounded up")
	assert.Equal(t, 98, budget.Categories[0].UsedPercent())
	assert.Equal(t, 0, domain.SharedBudget{Spent: 100}.UsedPercent(), "no limit, nothing to measure against")
}

func TestSharedBudgetService_GetSplitsTheMonthByMember(t *testing.T) {
	t.Parallel()
	f := newSharedFixture()
	ctx := context.Background()
	today := time.Date(2026, time.August, 27, 0, 0, 0, 0, time.UTC)
	from := time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC)
	until := from.AddDate(0, 1, 0)

	viewer := sharedView(domain.SharedRoleOwner)
	owner, partner, gone := uuid.New(), uuid.New(), uuid.New()

	f.repo.On("GetForUser", ctx, viewer.ID, owner).Return(viewer, nil)
	f.repo.On("ListCategories", ctx, viewer.ID, from, until).Return([]domain.SharedCategory{}, nil)
	f.repo.On("ListMembers", ctx, viewer.ID).Return([]domain.SharedMember{
		{UserID: &owner, Status: domain.SharedMemberActive, Role: domain.SharedRoleOwner},
		{UserID: &partner, Status: domain.SharedMemberActive, Role: domain.SharedRoleMember},
		{Email: "later@example.com", Status: domain.SharedMemberInvited, Role: domain.SharedRoleMember},
	}, nil)
	f.repo.On("MonthSums", ctx, viewer.ID, from, until).Return(domain.SharedMonthSums{
		Spent:       7_500_000,
		Contributed: 9_000_000,
		ByUser: map[uuid.UUID]domain.SharedUserSums{
			owner:   {Spent: 4_350_000, Contributed: 5_000_000},
			partner: {Spent: 2_890_000, Contributed: 4_000_000},
			gone:    {Spent: 260_000},
		},
	}, nil)

	budget, err := f.service.Get(ctx, owner, viewer.ID, today)
	require.NoError(t, err)

	assert.Equal(t, from, budget.Month)
	assert.Equal(t, 2, budget.ActiveMembers, "an open invitation is not a member yet")
	assert.Equal(t, int64(4_350_000), budget.Members[0].Spent)
	assert.Equal(t, int64(4_000_000), budget.Members[1].Contributed)
	assert.Equal(t, int64(0), budget.Members[2].Spent)
	assert.Equal(t, int64(260_000), budget.FormerSpent, "a former member's spending still adds up to the total")
	assert.Equal(t, int64(0), budget.FormerContributed)
}

func TestSharedBudgetService_OwnerOnlyActions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	today := time.Now()
	name := "Groceries"
	limit := int64(1_000_000)

	cases := []struct {
		name string
		call func(svc domain.SharedBudgetService, userID, id uuid.UUID) error
	}{
		{"rename", func(svc domain.SharedBudgetService, userID, id uuid.UUID) error {
			_, err := svc.Update(ctx, userID, id, domain.UpdateSharedBudgetInput{Name: &name}, today)
			return err
		}},
		{"delete", func(svc domain.SharedBudgetService, userID, id uuid.UUID) error {
			return svc.Delete(ctx, userID, id)
		}},
		{"invite", func(svc domain.SharedBudgetService, userID, id uuid.UUID) error {
			_, err := svc.Invite(ctx, userID, id, "sari@example.com")
			return err
		}},
		{"remove member", func(svc domain.SharedBudgetService, userID, id uuid.UUID) error {
			return svc.RemoveMember(ctx, userID, id, uuid.New())
		}},
		{"add category", func(svc domain.SharedBudgetService, userID, id uuid.UUID) error {
			_, err := svc.CreateCategory(ctx, userID, id, domain.SharedCategoryInput{Name: &name, MonthlyLimit: &limit})
			return err
		}},
		{"delete category", func(svc domain.SharedBudgetService, userID, id uuid.UUID) error {
			return svc.DeleteCategory(ctx, userID, id, uuid.New(), today)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newSharedFixture()
			viewer := sharedView(domain.SharedRoleMember)
			userID := uuid.New()
			f.repo.On("GetForUser", ctx, viewer.ID, userID).Return(viewer, nil)

			assertCode(t, tc.call(f.service, userID, viewer.ID), domain.CodeSharedOwnerOnly)
			f.repo.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
			f.repo.AssertNotCalled(t, "CreateMember", mock.Anything, mock.Anything)
		})
	}
}

func TestSharedBudgetService_NotAMemberReadsAsNotFound(t *testing.T) {
	t.Parallel()
	f := newSharedFixture()
	ctx := context.Background()
	id, userID := uuid.New(), uuid.New()
	notFound := domain.NotFound(domain.CodeSharedBudgetNotFound, "shared budget not found")
	f.repo.On("GetForUser", ctx, id, userID).Return(nil, notFound)

	_, err := f.service.Get(ctx, userID, id, time.Now())
	assertCode(t, err, domain.CodeSharedBudgetNotFound)

	_, err = f.service.AddEntry(ctx, userID, id, domain.CreateSharedEntryInput{
		Kind: domain.SharedEntryContribution, Amount: 1,
	}, time.Now())
	assertCode(t, err, domain.CodeSharedBudgetNotFound)
}

func TestSharedBudgetService_OwnerCannotLeave(t *testing.T) {
	t.Parallel()
	f := newSharedFixture()
	ctx := context.Background()
	viewer := sharedView(domain.SharedRoleOwner)
	userID := uuid.New()
	f.repo.On("GetForUser", ctx, viewer.ID, userID).Return(viewer, nil)

	assertCode(t, f.service.Leave(ctx, userID, viewer.ID), domain.CodeSharedOwnerCannotLeave)
}

func TestSharedBudgetService_MemberLeaves(t *testing.T) {
	t.Parallel()
	f := newSharedFixture()
	ctx := context.Background()
	viewer := sharedView(domain.SharedRoleMember)
	userID := uuid.New()
	f.repo.On("GetForUser", ctx, viewer.ID, userID).Return(viewer, nil)
	f.repo.On("DeleteMember", ctx, viewer.ViewerMemberID, viewer.ID).Return(nil)

	require.NoError(t, f.service.Leave(ctx, userID, viewer.ID))
	f.repo.AssertExpectations(t)
}

func TestSharedBudgetService_Invite(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	cases := []struct {
		name  string
		email string
		code  string
	}{
		{"not an address", "sari", domain.CodeSharedInvalidEmail},
		{"yourself, in another case", " Owner@Example.com ", domain.CodeSharedInviteSelf},
		{"somebody else", "Sari@Example.com", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newSharedFixture()
			viewer := sharedView(domain.SharedRoleOwner)
			userID := uuid.New()
			f.repo.On("GetForUser", ctx, viewer.ID, userID).Return(viewer, nil)
			f.users.On("GetByID", ctx, userID).Return(&domain.User{ID: userID, Email: "owner@example.com"}, nil)
			f.repo.On("CreateMember", ctx, mock.MatchedBy(func(m *domain.SharedMember) bool {
				return m.Email == "sari@example.com" && m.Status == domain.SharedMemberInvited &&
					m.Role == domain.SharedRoleMember && m.UserID == nil
			})).Return(nil)

			member, err := f.service.Invite(ctx, userID, viewer.ID, tc.email)
			if tc.code != "" {
				assertCode(t, err, tc.code)
				f.repo.AssertNotCalled(t, "CreateMember", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "sari@example.com", member.Email, "stored lower-cased")
		})
	}
}

func TestSharedBudgetService_AcceptOnlyYourOwnInvite(t *testing.T) {
	t.Parallel()
	f := newSharedFixture()
	ctx := context.Background()
	userID, inviteID := uuid.New(), uuid.New()
	f.users.On("GetByID", ctx, userID).Return(&domain.User{ID: userID, Email: "Sari@Example.com"}, nil)
	f.repo.On("GetInvite", ctx, inviteID, "sari@example.com").
		Return(nil, domain.NotFound(domain.CodeSharedInviteNotFound, "invitation not found"))

	_, err := f.service.AcceptInvite(ctx, userID, inviteID)
	assertCode(t, err, domain.CodeSharedInviteNotFound)
	f.repo.AssertNotCalled(t, "Activate", mock.Anything, mock.Anything, mock.Anything)
}

func TestSharedBudgetService_RemoveMemberNeverTheOwner(t *testing.T) {
	t.Parallel()
	f := newSharedFixture()
	ctx := context.Background()
	viewer := sharedView(domain.SharedRoleOwner)
	userID, ownerRow := uuid.New(), uuid.New()
	f.repo.On("GetForUser", ctx, viewer.ID, userID).Return(viewer, nil)
	f.repo.On("GetMember", ctx, ownerRow, viewer.ID).Return(&domain.SharedMember{ID: ownerRow, Role: domain.SharedRoleOwner}, nil)

	assertCode(t, f.service.RemoveMember(ctx, userID, viewer.ID, ownerRow), domain.CodeSharedOwnerCannotLeave)
}

func TestSharedBudgetService_DeleteCategoryInUse(t *testing.T) {
	t.Parallel()
	f := newSharedFixture()
	ctx := context.Background()
	today := time.Date(2026, time.August, 27, 0, 0, 0, 0, time.UTC)
	viewer := sharedView(domain.SharedRoleOwner)
	userID, categoryID := uuid.New(), uuid.New()
	f.repo.On("GetForUser", ctx, viewer.ID, userID).Return(viewer, nil)
	f.repo.On("GetCategory", ctx, categoryID, viewer.ID).Return(&domain.SharedCategory{ID: categoryID, Name: "Groceries"}, nil)
	f.repo.On("CountCategoryEntries", ctx, categoryID, mock.Anything, mock.Anything).Return(int64(2), nil)

	err := f.service.DeleteCategory(ctx, userID, viewer.ID, categoryID, today)
	assertCode(t, err, domain.CodeSharedCategoryInUse)
	f.repo.AssertNotCalled(t, "DeleteCategory", mock.Anything, mock.Anything, mock.Anything)
}

func TestSharedBudgetService_AddEntryValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	today := time.Date(2026, time.August, 27, 0, 0, 0, 0, time.UTC)
	tomorrow := today.AddDate(0, 0, 1)
	foreign := uuid.New()

	cases := []struct {
		name  string
		input domain.CreateSharedEntryInput
		code  string
	}{
		{"unknown kind", domain.CreateSharedEntryInput{Kind: "refund", Amount: 1}, domain.CodeSharedEntryInvalidKind},
		{"zero amount", domain.CreateSharedEntryInput{Kind: domain.SharedEntryContribution}, domain.CodeSharedEntryInvalidAmount},
		{"expense with no category", domain.CreateSharedEntryInput{Kind: domain.SharedEntryExpense, Amount: 1}, domain.CodeSharedEntryInvalidCategory},
		{"in the future", domain.CreateSharedEntryInput{Kind: domain.SharedEntryContribution, Amount: 1, OccurredOn: &tomorrow}, domain.CodeSharedEntryInvalidDate},
		{"another budget's category", domain.CreateSharedEntryInput{Kind: domain.SharedEntryExpense, Amount: 1, CategoryID: &foreign}, domain.CodeSharedEntryInvalidCategory},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newSharedFixture()
			viewer := sharedView(domain.SharedRoleMember)
			userID := uuid.New()
			f.repo.On("GetForUser", ctx, viewer.ID, userID).Return(viewer, nil)
			f.repo.On("GetCategory", ctx, foreign, viewer.ID).
				Return(nil, domain.NotFound(domain.CodeSharedCategoryNotFound, "shared category not found"))

			_, err := f.service.AddEntry(ctx, userID, viewer.ID, tc.input, today)
			assertCode(t, err, tc.code)
			f.repo.AssertNotCalled(t, "CreateEntry", mock.Anything, mock.Anything)
		})
	}
}

func TestSharedBudgetService_AddEntryAuditNamesTheCategory(t *testing.T) {
	t.Parallel()
	userID, categoryID := uuid.New(), uuid.New()
	ctx := domain.WithAuditActor(context.Background(), domain.AuditActor{UserID: userID})
	today := time.Date(2026, time.August, 27, 0, 0, 0, 0, time.UTC)

	repo, audit := &mocks.SharedBudgetRepository{}, &mocks.AuditLogRepository{}
	service := NewSharedBudgetService(repo, &mocks.UserRepository{}, &mocks.TxManager{}, audit)
	viewer := sharedView(domain.SharedRoleMember)

	repo.On("GetForUser", ctx, viewer.ID, userID).Return(viewer, nil)
	repo.On("GetCategory", ctx, categoryID, viewer.ID).
		Return(&domain.SharedCategory{ID: categoryID, Name: "Groceries"}, nil)
	repo.On("CreateEntry", ctx, mock.Anything).Return(nil)
	repo.On("GetEntry", ctx, mock.Anything, viewer.ID).Return(&domain.SharedEntry{}, nil)
	audit.On("Create", mock.Anything, mock.MatchedBy(func(log *domain.AuditLog) bool {
		detail, ok := log.Details.(domain.MoneyEntryDetail)
		return ok && detail.Label == "Household · expense · Groceries"
	})).Return(nil).Once()

	_, err := service.AddEntry(ctx, userID, viewer.ID, domain.CreateSharedEntryInput{
		Kind: domain.SharedEntryExpense, Amount: 1, CategoryID: &categoryID,
	}, today)
	require.NoError(t, err)
	audit.AssertExpectations(t)
}

func TestSharedBudgetService_DeleteEntry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	author, other := uuid.New(), uuid.New()

	cases := []struct {
		name    string
		role    domain.SharedRole
		caller  uuid.UUID
		allowed bool
	}{
		{"its author", domain.SharedRoleMember, author, true},
		{"the owner", domain.SharedRoleOwner, other, true},
		{"another member", domain.SharedRoleMember, other, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newSharedFixture()
			viewer := sharedView(tc.role)
			entryID := uuid.New()
			f.repo.On("GetForUser", ctx, viewer.ID, tc.caller).Return(viewer, nil)
			f.repo.On("GetEntry", ctx, entryID, viewer.ID).Return(&domain.SharedEntry{
				ID: entryID, UserID: &author, Kind: domain.SharedEntryContribution, Amount: 1,
			}, nil)
			f.repo.On("DeleteEntry", ctx, entryID, viewer.ID).Return(nil)

			err := f.service.DeleteEntry(ctx, tc.caller, viewer.ID, entryID)
			if tc.allowed {
				require.NoError(t, err)
				return
			}
			assertCode(t, err, domain.CodeSharedEntryNotYours)
			assert.True(t, errors.Is(err, domain.ErrForbidden))
			f.repo.AssertNotCalled(t, "DeleteEntry", mock.Anything, mock.Anything, mock.Anything)
		})
	}
}
