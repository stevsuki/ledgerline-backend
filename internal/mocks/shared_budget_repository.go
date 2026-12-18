package mocks

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type SharedBudgetRepository struct {
	mock.Mock
}

var _ domain.SharedBudgetRepository = (*SharedBudgetRepository)(nil)

func (m *SharedBudgetRepository) ListForUser(ctx context.Context, userID uuid.UUID) ([]domain.SharedBudget, error) {
	args := m.Called(ctx, userID)
	budgets, _ := args.Get(0).([]domain.SharedBudget)
	return budgets, args.Error(1)
}

func (m *SharedBudgetRepository) GetForUser(ctx context.Context, id, userID uuid.UUID) (*domain.SharedBudget, error) {
	args := m.Called(ctx, id, userID)
	budget, _ := args.Get(0).(*domain.SharedBudget)
	if budget != nil {
		// A copy, so a service filling it in never changes what the next call returns.
		clone := *budget
		budget = &clone
	}
	return budget, args.Error(1)
}

func (m *SharedBudgetRepository) Create(ctx context.Context, budget *domain.SharedBudget) error {
	return m.Called(ctx, budget).Error(0)
}

func (m *SharedBudgetRepository) Update(ctx context.Context, budget *domain.SharedBudget) error {
	return m.Called(ctx, budget).Error(0)
}

func (m *SharedBudgetRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return m.Called(ctx, id).Error(0)
}

func (m *SharedBudgetRepository) ListMembers(ctx context.Context, budgetID uuid.UUID) ([]domain.SharedMember, error) {
	args := m.Called(ctx, budgetID)
	members, _ := args.Get(0).([]domain.SharedMember)
	return append([]domain.SharedMember(nil), members...), args.Error(1)
}

func (m *SharedBudgetRepository) GetMember(ctx context.Context, id, budgetID uuid.UUID) (*domain.SharedMember, error) {
	args := m.Called(ctx, id, budgetID)
	member, _ := args.Get(0).(*domain.SharedMember)
	return member, args.Error(1)
}

func (m *SharedBudgetRepository) CreateMember(ctx context.Context, member *domain.SharedMember) error {
	return m.Called(ctx, member).Error(0)
}

func (m *SharedBudgetRepository) DeleteMember(ctx context.Context, id, budgetID uuid.UUID) error {
	return m.Called(ctx, id, budgetID).Error(0)
}

func (m *SharedBudgetRepository) ListInvites(ctx context.Context, email string) ([]domain.SharedInvite, error) {
	args := m.Called(ctx, email)
	invites, _ := args.Get(0).([]domain.SharedInvite)
	return invites, args.Error(1)
}

func (m *SharedBudgetRepository) GetInvite(ctx context.Context, memberID uuid.UUID, email string) (*domain.SharedMember, error) {
	args := m.Called(ctx, memberID, email)
	member, _ := args.Get(0).(*domain.SharedMember)
	return member, args.Error(1)
}

func (m *SharedBudgetRepository) Activate(ctx context.Context, memberID, userID uuid.UUID) error {
	return m.Called(ctx, memberID, userID).Error(0)
}

func (m *SharedBudgetRepository) ListCategories(
	ctx context.Context, budgetID uuid.UUID, from, until time.Time,
) ([]domain.SharedCategory, error) {
	args := m.Called(ctx, budgetID, from, until)
	categories, _ := args.Get(0).([]domain.SharedCategory)
	return categories, args.Error(1)
}

func (m *SharedBudgetRepository) GetCategory(ctx context.Context, id, budgetID uuid.UUID) (*domain.SharedCategory, error) {
	args := m.Called(ctx, id, budgetID)
	category, _ := args.Get(0).(*domain.SharedCategory)
	return category, args.Error(1)
}

func (m *SharedBudgetRepository) CreateCategory(ctx context.Context, category *domain.SharedCategory) error {
	return m.Called(ctx, category).Error(0)
}

func (m *SharedBudgetRepository) UpdateCategory(ctx context.Context, category *domain.SharedCategory) error {
	return m.Called(ctx, category).Error(0)
}

func (m *SharedBudgetRepository) DeleteCategory(ctx context.Context, id, budgetID uuid.UUID) error {
	return m.Called(ctx, id, budgetID).Error(0)
}

func (m *SharedBudgetRepository) CountCategoryEntries(
	ctx context.Context, categoryID uuid.UUID, from, until time.Time,
) (int64, error) {
	args := m.Called(ctx, categoryID, from, until)
	count, _ := args.Get(0).(int64)
	return count, args.Error(1)
}

func (m *SharedBudgetRepository) MonthSums(
	ctx context.Context, budgetID uuid.UUID, from, until time.Time,
) (domain.SharedMonthSums, error) {
	args := m.Called(ctx, budgetID, from, until)
	sums, _ := args.Get(0).(domain.SharedMonthSums)
	return sums, args.Error(1)
}

func (m *SharedBudgetRepository) ListEntries(
	ctx context.Context, budgetID uuid.UUID, from, until time.Time,
) ([]domain.SharedEntry, error) {
	args := m.Called(ctx, budgetID, from, until)
	entries, _ := args.Get(0).([]domain.SharedEntry)
	return append([]domain.SharedEntry(nil), entries...), args.Error(1)
}

func (m *SharedBudgetRepository) GetEntry(ctx context.Context, id, budgetID uuid.UUID) (*domain.SharedEntry, error) {
	args := m.Called(ctx, id, budgetID)
	entry, _ := args.Get(0).(*domain.SharedEntry)
	return entry, args.Error(1)
}

func (m *SharedBudgetRepository) CreateEntry(ctx context.Context, entry *domain.SharedEntry) error {
	return m.Called(ctx, entry).Error(0)
}

func (m *SharedBudgetRepository) DeleteEntry(ctx context.Context, id, budgetID uuid.UUID) error {
	return m.Called(ctx, id, budgetID).Error(0)
}
