package mocks

import (
	"context"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type TwoFactorService struct {
	mock.Mock
}

var _ domain.TwoFactorService = (*TwoFactorService)(nil)

func (m *TwoFactorService) Status(ctx context.Context, userID uuid.UUID) (*domain.TwoFactorStatus, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.TwoFactorStatus), args.Error(1)
}

func (m *TwoFactorService) BeginSetup(ctx context.Context, userID uuid.UUID, password string) (*domain.TwoFactorSetup, error) {
	args := m.Called(ctx, userID, password)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.TwoFactorSetup), args.Error(1)
}

func (m *TwoFactorService) Enable(ctx context.Context, userID uuid.UUID, code string) ([]string, error) {
	args := m.Called(ctx, userID, code)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func (m *TwoFactorService) Disable(ctx context.Context, userID uuid.UUID, password, code string) error {
	return m.Called(ctx, userID, password, code).Error(0)
}

func (m *TwoFactorService) RegenerateRecoveryCodes(ctx context.Context, userID uuid.UUID, password, code string) ([]string, error) {
	args := m.Called(ctx, userID, password, code)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func (m *TwoFactorService) ForgetTrustedDevices(ctx context.Context, userID uuid.UUID) error {
	return m.Called(ctx, userID).Error(0)
}

func (m *TwoFactorService) IsEnabled(ctx context.Context, userID uuid.UUID) (bool, error) {
	args := m.Called(ctx, userID)
	return args.Bool(0), args.Error(1)
}

func (m *TwoFactorService) VerifyCode(ctx context.Context, userID uuid.UUID, code string) (domain.TwoFactorMethod, error) {
	args := m.Called(ctx, userID, code)
	return args.Get(0).(domain.TwoFactorMethod), args.Error(1)
}

func (m *TwoFactorService) IsTrustedDevice(ctx context.Context, userID uuid.UUID, token string) (bool, error) {
	args := m.Called(ctx, userID, token)
	return args.Bool(0), args.Error(1)
}

func (m *TwoFactorService) TrustDevice(ctx context.Context, userID uuid.UUID, userAgent string) (*domain.TrustedDeviceGrant, error) {
	args := m.Called(ctx, userID, userAgent)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.TrustedDeviceGrant), args.Error(1)
}
