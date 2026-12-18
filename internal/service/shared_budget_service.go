package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

const (
	sharedNameMaxLength = 100
	sharedNoteMaxLength = 255
)

// SharedBudgetService: a budget kept by several accounts. Every call is made as one
// of them, and a budget the caller is not an active member of reads as not found.
type SharedBudgetService struct {
	repo         domain.SharedBudgetRepository
	userRepo     domain.UserRepository
	txManager    domain.TxManager
	auditLogRepo domain.AuditLogRepository
}

func NewSharedBudgetService(
	repo domain.SharedBudgetRepository,
	userRepo domain.UserRepository,
	txManager domain.TxManager,
	auditLogRepo domain.AuditLogRepository,
) domain.SharedBudgetService {
	return &SharedBudgetService{
		repo:         repo,
		userRepo:     userRepo,
		txManager:    txManager,
		auditLogRepo: auditLogRepo,
	}
}

var (
	errSharedOwnerOnly = domain.Forbidden(domain.CodeSharedOwnerOnly,
		"only the owner of this shared budget can do that")
	errSharedOwnerCannotLeave = domain.Conflict(domain.CodeSharedOwnerCannotLeave,
		"the owner cannot leave a shared budget; delete it instead")
)

func (s *SharedBudgetService) List(ctx context.Context, userID uuid.UUID) ([]domain.SharedBudget, error) {
	return s.repo.ListForUser(ctx, userID)
}

func (s *SharedBudgetService) Get(ctx context.Context, userID, id uuid.UUID, today time.Time) (*domain.SharedBudget, error) {
	budget, err := s.repo.GetForUser(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if err := s.fill(ctx, budget, today); err != nil {
		return nil, err
	}
	return budget, nil
}

// fill reads the month's figures onto a budget header.
func (s *SharedBudgetService) fill(ctx context.Context, budget *domain.SharedBudget, today time.Time) error {
	from, until := sharedMonth(today)

	categories, err := s.repo.ListCategories(ctx, budget.ID, from, until)
	if err != nil {
		return err
	}
	members, err := s.repo.ListMembers(ctx, budget.ID)
	if err != nil {
		return err
	}
	sums, err := s.repo.MonthSums(ctx, budget.ID, from, until)
	if err != nil {
		return err
	}

	budget.Month = from
	budget.Categories = categories
	budget.Members = members
	budget.Spent = sums.Spent
	budget.Contributed = sums.Contributed
	budget.FormerSpent, budget.FormerContributed = sums.Spent, sums.Contributed

	active := 0
	for i := range budget.Members {
		member := &budget.Members[i]
		if member.Status != domain.SharedMemberActive || member.UserID == nil {
			continue
		}
		active++
		own := sums.ByUser[*member.UserID]
		member.Spent, member.Contributed = own.Spent, own.Contributed
		budget.FormerSpent -= own.Spent
		budget.FormerContributed -= own.Contributed
	}
	budget.ActiveMembers = active
	return nil
}

func (s *SharedBudgetService) Create(
	ctx context.Context, userID uuid.UUID, input domain.CreateSharedBudgetInput, today time.Time,
) (*domain.SharedBudget, error) {
	name, err := checkSharedName(input.Name)
	if err != nil {
		return nil, err
	}
	if !input.Currency.Valid() {
		return nil, domain.InvalidInput(domain.CodeSharedInvalidCurrency,
			"currency must be one of IDR, USD, SGD").WithField("currency")
	}

	owner, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	budgetID, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generate id: %w", err)
	}
	memberID, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generate id: %w", err)
	}

	budget := &domain.SharedBudget{ID: budgetID, OwnerID: userID, Name: name, Currency: input.Currency}
	joined := time.Now()
	err = s.txManager.Do(ctx, func(ctx context.Context) error {
		if err := s.repo.Create(ctx, budget); err != nil {
			return err
		}
		return s.repo.CreateMember(ctx, &domain.SharedMember{
			ID:             memberID,
			SharedBudgetID: budgetID,
			UserID:         &userID,
			Email:          normalizeEmail(owner.Email),
			Role:           domain.SharedRoleOwner,
			Status:         domain.SharedMemberActive,
			JoinedAt:       &joined,
		})
	})
	if err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleShared, domain.AuditVerbCreate, sharedRecordOf(budget, ""))
	return s.Get(ctx, userID, budgetID, today)
}

func (s *SharedBudgetService) Update(
	ctx context.Context, userID, id uuid.UUID, input domain.UpdateSharedBudgetInput, today time.Time,
) (*domain.SharedBudget, error) {
	budget, err := s.ownerView(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if input.Name != nil {
		if budget.Name, err = checkSharedName(*input.Name); err != nil {
			return nil, err
		}
	}
	if err := s.repo.Update(ctx, budget); err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleShared, domain.AuditVerbUpdate, sharedRecordOf(budget, ""))
	return s.Get(ctx, userID, id, today)
}

func (s *SharedBudgetService) Delete(ctx context.Context, userID, id uuid.UUID) error {
	budget, err := s.ownerView(ctx, id, userID)
	if err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleShared, domain.AuditVerbDelete, sharedRecordOf(budget, ""))
	return nil
}

// Leave: a member walks away; what they recorded stays on the budget.
func (s *SharedBudgetService) Leave(ctx context.Context, userID, id uuid.UUID) error {
	budget, err := s.repo.GetForUser(ctx, id, userID)
	if err != nil {
		return err
	}
	if budget.IsOwner() {
		return errSharedOwnerCannotLeave
	}
	if err := s.repo.DeleteMember(ctx, budget.ViewerMemberID, id); err != nil {
		return err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleShared, domain.AuditVerbDelete,
		sharedRecordOf(budget, "left"))
	return nil
}

/* ── members ─────────────────────────────────────────────────────────── */

// Invite: addressed to an email, so a person can be invited before they have an account.
func (s *SharedBudgetService) Invite(ctx context.Context, userID, id uuid.UUID, email string) (*domain.SharedMember, error) {
	address, err := checkEmail(email)
	if err != nil {
		return nil, err
	}

	if _, err := s.ownerView(ctx, id, userID); err != nil {
		return nil, err
	}
	owner, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if normalizeEmail(owner.Email) == address {
		return nil, domain.InvalidInput(domain.CodeSharedInviteSelf,
			"you are already on this budget").WithField("email")
	}

	memberID, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generate id: %w", err)
	}
	member := &domain.SharedMember{
		ID:             memberID,
		SharedBudgetID: id,
		Email:          address,
		Role:           domain.SharedRoleMember,
		Status:         domain.SharedMemberInvited,
		InvitedBy:      &userID,
	}
	if err := s.repo.CreateMember(ctx, member); err != nil {
		return nil, err
	}

	detail := domain.NewMembershipDetail(address)
	detail.Reason = "invited to a shared budget"
	recordAction(ctx, s.auditLogRepo, domain.AuditModuleShared, domain.AuditVerbCreate, detail)
	return member, nil
}

// RemoveMember: takes a member off, or withdraws an invitation; never the owner's own row.
func (s *SharedBudgetService) RemoveMember(ctx context.Context, userID, id, memberID uuid.UUID) error {
	budget, err := s.ownerView(ctx, id, userID)
	if err != nil {
		return err
	}
	member, err := s.repo.GetMember(ctx, memberID, id)
	if err != nil {
		return err
	}
	if member.Role == domain.SharedRoleOwner {
		return errSharedOwnerCannotLeave
	}
	if err := s.repo.DeleteMember(ctx, memberID, id); err != nil {
		return err
	}

	detail := domain.NewMembershipDetail(memberLabel(member))
	detail.Email = member.Email
	detail.Reason = "removed from " + budget.Name
	recordAction(ctx, s.auditLogRepo, domain.AuditModuleShared, domain.AuditVerbDelete, detail)
	return nil
}

func (s *SharedBudgetService) ListInvites(ctx context.Context, userID uuid.UUID) ([]domain.SharedInvite, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListInvites(ctx, normalizeEmail(user.Email))
}

func (s *SharedBudgetService) AcceptInvite(ctx context.Context, userID, memberID uuid.UUID) (*domain.SharedBudget, error) {
	invite, err := s.inviteFor(ctx, userID, memberID)
	if err != nil {
		return nil, err
	}
	if err := s.repo.Activate(ctx, memberID, userID); err != nil {
		return nil, err
	}

	budget, err := s.repo.GetForUser(ctx, invite.SharedBudgetID, userID)
	if err != nil {
		return nil, err
	}
	recordAction(ctx, s.auditLogRepo, domain.AuditModuleShared, domain.AuditVerbUpdate,
		sharedRecordOf(budget, "joined"))
	return budget, nil
}

func (s *SharedBudgetService) DeclineInvite(ctx context.Context, userID, memberID uuid.UUID) error {
	invite, err := s.inviteFor(ctx, userID, memberID)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteMember(ctx, memberID, invite.SharedBudgetID); err != nil {
		return err
	}

	detail := domain.NewMembershipDetail(invite.Email)
	detail.Reason = "declined a shared budget invitation"
	recordAction(ctx, s.auditLogRepo, domain.AuditModuleShared, domain.AuditVerbDelete, detail)
	return nil
}

// inviteFor: an open invitation, only when it is addressed to the caller's own email.
func (s *SharedBudgetService) inviteFor(ctx context.Context, userID, memberID uuid.UUID) (*domain.SharedMember, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.repo.GetInvite(ctx, memberID, normalizeEmail(user.Email))
}

/* ── categories ──────────────────────────────────────────────────────── */

func (s *SharedBudgetService) CreateCategory(
	ctx context.Context, userID, id uuid.UUID, input domain.SharedCategoryInput,
) (*domain.SharedCategory, error) {
	budget, err := s.ownerView(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if input.Name == nil || input.MonthlyLimit == nil {
		return nil, domain.InvalidInput(domain.CodeSharedCategoryInvalidData,
			"name and monthly_limit are required")
	}

	categoryID, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generate id: %w", err)
	}
	category := &domain.SharedCategory{ID: categoryID, SharedBudgetID: id}
	if err := applyCategoryInput(category, input); err != nil {
		return nil, err
	}
	if err := s.repo.CreateCategory(ctx, category); err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleShared, domain.AuditVerbCreate,
		sharedCategoryRecordOf(budget, category))
	return category, nil
}

func (s *SharedBudgetService) UpdateCategory(
	ctx context.Context, userID, id, categoryID uuid.UUID, input domain.SharedCategoryInput,
) (*domain.SharedCategory, error) {
	budget, err := s.ownerView(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	category, err := s.repo.GetCategory(ctx, categoryID, id)
	if err != nil {
		return nil, err
	}
	previous := category.MonthlyLimit
	if err := applyCategoryInput(category, input); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateCategory(ctx, category); err != nil {
		return nil, err
	}

	var detail domain.AuditDetail = sharedCategoryRecordOf(budget, category)
	if previous != category.MonthlyLimit {
		detail = domain.NewLimitChangeDetail(budget.Name+" · "+category.Name,
			domain.Money{Amount: previous, Currency: budget.Currency},
			domain.Money{Amount: category.MonthlyLimit, Currency: budget.Currency})
	}
	recordAction(ctx, s.auditLogRepo, domain.AuditModuleShared, domain.AuditVerbUpdate, detail)
	return category, nil
}

// DeleteCategory: refused while this month's spending is filed under it, since
// the category meters would then stop adding up to the month's total.
func (s *SharedBudgetService) DeleteCategory(ctx context.Context, userID, id, categoryID uuid.UUID, today time.Time) error {
	budget, err := s.ownerView(ctx, id, userID)
	if err != nil {
		return err
	}
	category, err := s.repo.GetCategory(ctx, categoryID, id)
	if err != nil {
		return err
	}

	from, until := sharedMonth(today)
	count, err := s.repo.CountCategoryEntries(ctx, categoryID, from, until)
	if err != nil {
		return err
	}
	if count > 0 {
		return domain.Conflict(domain.CodeSharedCategoryInUse,
			fmt.Sprintf("%s has %d %s this month; remove %s first or wait for next month",
				category.Name, count, plural(count, "expense", "expenses"), plural(count, "it", "them")))
	}
	if err := s.repo.DeleteCategory(ctx, categoryID, id); err != nil {
		return err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleShared, domain.AuditVerbDelete,
		sharedCategoryRecordOf(budget, category))
	return nil
}

/* ── entries ─────────────────────────────────────────────────────────── */

func (s *SharedBudgetService) ListEntries(ctx context.Context, userID, id uuid.UUID, today time.Time) ([]domain.SharedEntry, error) {
	budget, err := s.repo.GetForUser(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	from, until := sharedMonth(today)
	entries, err := s.repo.ListEntries(ctx, id, from, until)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		entries[i].CanDelete = canDeleteSharedEntry(budget, &entries[i], userID)
	}
	return entries, nil
}

// AddEntry: any member records money put into the pot, or spent from it under a category.
func (s *SharedBudgetService) AddEntry(
	ctx context.Context, userID, id uuid.UUID, input domain.CreateSharedEntryInput, today time.Time,
) (*domain.SharedEntry, error) {
	budget, err := s.repo.GetForUser(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if err := checkEntry(input); err != nil {
		return nil, err
	}

	on := dateOnly(today)
	if input.OccurredOn != nil {
		on = dateOnly(*input.OccurredOn)
	}
	if on.After(dateOnly(today)) {
		return nil, domain.InvalidInput(domain.CodeSharedEntryInvalidDate,
			"occurred_on cannot be in the future").WithField("occurred_on")
	}

	var categoryID *uuid.UUID
	var categoryName string
	if input.Kind == domain.SharedEntryExpense {
		category, err := s.repo.GetCategory(ctx, *input.CategoryID, id)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return nil, domain.InvalidInput(domain.CodeSharedEntryInvalidCategory,
					"category_id does not refer to a category of this budget").WithField("category_id")
			}
			return nil, err
		}
		categoryID, categoryName = input.CategoryID, category.Name
	}

	entryID, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generate id: %w", err)
	}
	entry := &domain.SharedEntry{
		ID:             entryID,
		SharedBudgetID: id,
		UserID:         &userID,
		Kind:           input.Kind,
		CategoryID:     categoryID,
		CategoryName:   categoryName,
		Amount:         input.Amount,
		OccurredOn:     on,
		Note:           strings.TrimSpace(input.Note),
	}
	if err := s.repo.CreateEntry(ctx, entry); err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleShared, domain.AuditVerbCreate,
		sharedEntryDetailOf(budget, entry))

	created, err := s.repo.GetEntry(ctx, entryID, id)
	if err != nil {
		return nil, err
	}
	created.CanDelete = true
	return created, nil
}

// DeleteEntry: whoever recorded an entry may take it back, and so may the owner.
func (s *SharedBudgetService) DeleteEntry(ctx context.Context, userID, id, entryID uuid.UUID) error {
	budget, err := s.repo.GetForUser(ctx, id, userID)
	if err != nil {
		return err
	}
	entry, err := s.repo.GetEntry(ctx, entryID, id)
	if err != nil {
		return err
	}
	if !canDeleteSharedEntry(budget, entry, userID) {
		return domain.Forbidden(domain.CodeSharedEntryNotYours,
			"only the person who recorded this entry, or the owner, can remove it")
	}
	if err := s.repo.DeleteEntry(ctx, entryID, id); err != nil {
		return err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleShared, domain.AuditVerbDelete,
		sharedEntryDetailOf(budget, entry))
	return nil
}

// canDeleteSharedEntry: the one rule for who may take an entry back.
func canDeleteSharedEntry(budget *domain.SharedBudget, entry *domain.SharedEntry, userID uuid.UUID) bool {
	if budget.IsOwner() {
		return true
	}
	return entry.UserID != nil && *entry.UserID == userID
}

/* ── helpers ─────────────────────────────────────────────────────────── */

// ownerView: the budget as its owner sees it, refused for anyone else on it.
func (s *SharedBudgetService) ownerView(ctx context.Context, id, userID uuid.UUID) (*domain.SharedBudget, error) {
	budget, err := s.repo.GetForUser(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if !budget.IsOwner() {
		return nil, errSharedOwnerOnly
	}
	return budget, nil
}

// sharedMonth: the calendar month today falls in, as [from, until).
func sharedMonth(today time.Time) (from, until time.Time) {
	from = domain.MonthStart(today)
	return from, from.AddDate(0, 1, 0)
}

func checkSharedName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", domain.InvalidInput(domain.CodeSharedBudgetInvalidData, "name is required").WithField("name")
	}
	if len([]rune(name)) > sharedNameMaxLength {
		return "", domain.InvalidInput(domain.CodeSharedBudgetInvalidData, "name is too long").WithField("name")
	}
	return name, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func checkEmail(raw string) (string, error) {
	address := normalizeEmail(raw)
	parsed, err := mail.ParseAddress(address)
	if err != nil || parsed.Address != address {
		return "", domain.InvalidInput(domain.CodeSharedInvalidEmail,
			"enter a valid email address").WithField("email")
	}
	return address, nil
}

func applyCategoryInput(category *domain.SharedCategory, input domain.SharedCategoryInput) error {
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" || len([]rune(name)) > sharedNameMaxLength {
			return domain.InvalidInput(domain.CodeSharedCategoryInvalidData,
				"name is required and at most 100 characters").WithField("name")
		}
		category.Name = name
	}
	if input.MonthlyLimit != nil {
		if *input.MonthlyLimit <= 0 {
			return domain.InvalidInput(domain.CodeSharedCategoryInvalidLimit,
				"monthly_limit must be greater than 0").WithField("monthly_limit")
		}
		category.MonthlyLimit = *input.MonthlyLimit
	}
	return nil
}

func checkEntry(input domain.CreateSharedEntryInput) error {
	if !input.Kind.Valid() {
		return domain.InvalidInput(domain.CodeSharedEntryInvalidKind,
			"kind must be contribution or expense").WithField("kind")
	}
	if input.Amount <= 0 {
		return domain.InvalidInput(domain.CodeSharedEntryInvalidAmount,
			"amount must be greater than 0").WithField("amount")
	}
	if input.Kind == domain.SharedEntryExpense && input.CategoryID == nil {
		return domain.InvalidInput(domain.CodeSharedEntryInvalidCategory,
			"an expense needs a category").WithField("category_id")
	}
	if len([]rune(input.Note)) > sharedNoteMaxLength {
		return domain.InvalidInput(domain.CodeSharedBudgetInvalidData, "note is too long").WithField("note")
	}
	return nil
}

func plural(count int64, one, many string) string {
	if count == 1 {
		return one
	}
	return many
}

func memberLabel(member *domain.SharedMember) string {
	if member.FullName != "" {
		return member.FullName
	}
	return member.Email
}

func sharedRecordOf(budget *domain.SharedBudget, note string) domain.RecordDetail {
	detail := domain.NewRecordDetail(domain.RecordTypeSharedBudget, budget.Name)
	detail.Note = note
	return detail
}

func sharedCategoryRecordOf(budget *domain.SharedBudget, category *domain.SharedCategory) domain.RecordDetail {
	detail := domain.NewRecordDetail(domain.RecordTypeSharedBudget, budget.Name)
	detail.Note = "category " + category.Name + ", limit " +
		domain.Money{Amount: category.MonthlyLimit, Currency: budget.Currency}.String()
	return detail
}

func sharedEntryDetailOf(budget *domain.SharedBudget, entry *domain.SharedEntry) domain.MoneyEntryDetail {
	label := budget.Name + " · contribution"
	if entry.Kind == domain.SharedEntryExpense {
		label = budget.Name + " · expense"
		if entry.CategoryName != "" {
			label += " · " + entry.CategoryName
		}
	}
	detail := domain.NewMoneyEntryDetail(domain.Money{Amount: entry.Amount, Currency: budget.Currency}, label)
	detail.Reason = entry.Note
	return detail
}
