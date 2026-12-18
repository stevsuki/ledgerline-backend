package mocks

import (
	"context"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type WalletRepository struct {
	mock.Mock
}

var _ domain.WalletRepository = (*WalletRepository)(nil)

func (m *WalletRepository) List(ctx context.Context, userID uuid.UUID) ([]domain.Wallet, error) {
	args := m.Called(ctx, userID)
	wallets, _ := args.Get(0).([]domain.Wallet)
	return wallets, args.Error(1)
}

func (m *WalletRepository) GetByID(ctx context.Context, id, userID uuid.UUID) (*domain.Wallet, error) {
	args := m.Called(ctx, id, userID)
	wallet, _ := args.Get(0).(*domain.Wallet)
	return wallet, args.Error(1)
}

func (m *WalletRepository) Create(ctx context.Context, wallet *domain.Wallet) error {
	return m.Called(ctx, wallet).Error(0)
}

func (m *WalletRepository) Update(ctx context.Context, wallet *domain.Wallet) error {
	return m.Called(ctx, wallet).Error(0)
}

func (m *WalletRepository) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return m.Called(ctx, id, userID).Error(0)
}

func (m *WalletRepository) Overview(ctx context.Context, userID uuid.UUID) (domain.WalletOverview, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).(domain.WalletOverview), args.Error(1)
}

func (m *WalletRepository) MonthlyMovements(ctx context.Context, userID uuid.UUID) ([]domain.WalletMovement, error) {
	args := m.Called(ctx, userID)
	movements, _ := args.Get(0).([]domain.WalletMovement)
	return movements, args.Error(1)
}

func (m *WalletRepository) Options(ctx context.Context, userID uuid.UUID) ([]domain.WalletOption, error) {
	args := m.Called(ctx, userID)
	options, _ := args.Get(0).([]domain.WalletOption)
	return options, args.Error(1)
}
