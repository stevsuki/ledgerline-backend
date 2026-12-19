package mocks

import (
	"context"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type DebtRepository struct {
	mock.Mock
}

var _ domain.DebtRepository = (*DebtRepository)(nil)

func (m *DebtRepository) List(ctx context.Context, userID uuid.UUID, filter domain.DebtFilter) ([]domain.Debt, error) {
	args := m.Called(ctx, userID, filter)
	debts, _ := args.Get(0).([]domain.Debt)
	return debts, args.Error(1)
}

func (m *DebtRepository) GetByID(ctx context.Context, id, userID uuid.UUID) (*domain.Debt, error) {
	args := m.Called(ctx, id, userID)
	// A func lets a test read back what an earlier call saved.
	if read, ok := args.Get(0).(func(id uuid.UUID) *domain.Debt); ok {
		return read(id), args.Error(1)
	}
	debt, _ := args.Get(0).(*domain.Debt)
	return debt, args.Error(1)
}

func (m *DebtRepository) Lock(ctx context.Context, id, userID uuid.UUID) error {
	return m.Called(ctx, id, userID).Error(0)
}

func (m *DebtRepository) Create(ctx context.Context, debt *domain.Debt) error {
	return m.Called(ctx, debt).Error(0)
}

func (m *DebtRepository) Update(ctx context.Context, debt *domain.Debt) error {
	return m.Called(ctx, debt).Error(0)
}

func (m *DebtRepository) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return m.Called(ctx, id, userID).Error(0)
}

func (m *DebtRepository) ListPayments(ctx context.Context, debtID, userID uuid.UUID) ([]domain.DebtPayment, error) {
	args := m.Called(ctx, debtID, userID)
	payments, _ := args.Get(0).([]domain.DebtPayment)
	return payments, args.Error(1)
}

func (m *DebtRepository) GetPayment(ctx context.Context, id, debtID, userID uuid.UUID) (*domain.DebtPayment, error) {
	args := m.Called(ctx, id, debtID, userID)
	payment, _ := args.Get(0).(*domain.DebtPayment)
	return payment, args.Error(1)
}

func (m *DebtRepository) CreatePayment(ctx context.Context, payment *domain.DebtPayment) error {
	return m.Called(ctx, payment).Error(0)
}

func (m *DebtRepository) DeletePayment(ctx context.Context, id, debtID, userID uuid.UUID) error {
	return m.Called(ctx, id, debtID, userID).Error(0)
}

func (m *DebtRepository) MonthlyMovements(ctx context.Context, userID uuid.UUID) ([]domain.WalletMovement, error) {
	args := m.Called(ctx, userID)
	movements, _ := args.Get(0).([]domain.WalletMovement)
	return movements, args.Error(1)
}
