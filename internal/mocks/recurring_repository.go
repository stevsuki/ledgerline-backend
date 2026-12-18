package mocks

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type RecurringRepository struct {
	mock.Mock
}

var _ domain.RecurringRepository = (*RecurringRepository)(nil)

func (m *RecurringRepository) List(ctx context.Context, userID uuid.UUID) ([]domain.Recurring, error) {
	args := m.Called(ctx, userID)
	items, _ := args.Get(0).([]domain.Recurring)
	return items, args.Error(1)
}

// GetByID hands out a copy, as a database would: a caller's edits stay its own.
func (m *RecurringRepository) GetByID(ctx context.Context, id, userID uuid.UUID) (*domain.Recurring, error) {
	args := m.Called(ctx, id, userID)
	item, ok := args.Get(0).(*domain.Recurring)
	if !ok || item == nil {
		return nil, args.Error(1)
	}
	read := *item
	return &read, args.Error(1)
}

func (m *RecurringRepository) Create(ctx context.Context, recurring *domain.Recurring) error {
	return m.Called(ctx, recurring).Error(0)
}

func (m *RecurringRepository) Update(ctx context.Context, recurring *domain.Recurring) error {
	return m.Called(ctx, recurring).Error(0)
}

func (m *RecurringRepository) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return m.Called(ctx, id, userID).Error(0)
}

func (m *RecurringRepository) Lock(ctx context.Context, id, userID uuid.UUID) error {
	return m.Called(ctx, id, userID).Error(0)
}

func (m *RecurringRepository) ListAutoDue(ctx context.Context, today time.Time) ([]domain.RecurringRef, error) {
	args := m.Called(ctx, today)
	refs, _ := args.Get(0).([]domain.RecurringRef)
	return refs, args.Error(1)
}
