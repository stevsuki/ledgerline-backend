package mocks

import (
	"context"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type TwoFactorRepository struct {
	mock.Mock
}

var _ domain.TwoFactorRepository = (*TwoFactorRepository)(nil)

func (m *TwoFactorRepository) Get(ctx context.Context, userID uuid.UUID) (*domain.TwoFactor, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.TwoFactor), args.Error(1)
}

func (m *TwoFactorRepository) SavePending(ctx context.Context, userID uuid.UUID, secretEncrypted string) error {
	return m.Called(ctx, userID, secretEncrypted).Error(0)
}

func (m *TwoFactorRepository) Enable(ctx context.Context, userID uuid.UUID, step int64) error {
	return m.Called(ctx, userID, step).Error(0)
}

func (m *TwoFactorRepository) Delete(ctx context.Context, userID uuid.UUID) error {
	return m.Called(ctx, userID).Error(0)
}

func (m *TwoFactorRepository) ConsumeStep(ctx context.Context, userID uuid.UUID, step int64) (bool, error) {
	args := m.Called(ctx, userID, step)
	return args.Bool(0), args.Error(1)
}

func (m *TwoFactorRepository) ReplaceRecoveryCodes(ctx context.Context, userID uuid.UUID, hashes []string) error {
	return m.Called(ctx, userID, hashes).Error(0)
}

func (m *TwoFactorRepository) ConsumeRecoveryCode(ctx context.Context, userID uuid.UUID, hash string) (bool, error) {
	args := m.Called(ctx, userID, hash)
	return args.Bool(0), args.Error(1)
}

func (m *TwoFactorRepository) CountRecoveryCodes(ctx context.Context, userID uuid.UUID) (int, error) {
	args := m.Called(ctx, userID)
	return args.Int(0), args.Error(1)
}

func (m *TwoFactorRepository) CreateTrustedDevice(ctx context.Context, device *domain.TrustedDevice) error {
	return m.Called(ctx, device).Error(0)
}

func (m *TwoFactorRepository) TouchTrustedDevice(ctx context.Context, userID uuid.UUID, tokenHash string) (bool, error) {
	args := m.Called(ctx, userID, tokenHash)
	return args.Bool(0), args.Error(1)
}

func (m *TwoFactorRepository) CountTrustedDevices(ctx context.Context, userID uuid.UUID) (int, error) {
	args := m.Called(ctx, userID)
	return args.Int(0), args.Error(1)
}

func (m *TwoFactorRepository) DeleteTrustedDevices(ctx context.Context, userID uuid.UUID) error {
	return m.Called(ctx, userID).Error(0)
}
