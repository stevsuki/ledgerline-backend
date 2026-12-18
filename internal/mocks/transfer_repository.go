package mocks

import (
	"context"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type TransferRepository struct {
	mock.Mock
}

var _ domain.TransferRepository = (*TransferRepository)(nil)

func (m *TransferRepository) List(
	ctx context.Context, userID uuid.UUID, filter domain.TransferFilter,
) ([]domain.Transfer, int, error) {
	args := m.Called(ctx, userID, filter)
	transfers, _ := args.Get(0).([]domain.Transfer)
	return transfers, args.Int(1), args.Error(2)
}

func (m *TransferRepository) GetByID(ctx context.Context, id, userID uuid.UUID) (*domain.Transfer, error) {
	args := m.Called(ctx, id, userID)
	transfer, _ := args.Get(0).(*domain.Transfer)
	return transfer, args.Error(1)
}

func (m *TransferRepository) Create(ctx context.Context, transfer *domain.Transfer) error {
	return m.Called(ctx, transfer).Error(0)
}

func (m *TransferRepository) Update(ctx context.Context, transfer *domain.Transfer) error {
	return m.Called(ctx, transfer).Error(0)
}

func (m *TransferRepository) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return m.Called(ctx, id, userID).Error(0)
}
