package model

import (
	"time"

	"github.com/google/uuid"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type TwoFactorModel struct {
	UserID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	SecretEncrypted string    `gorm:"not null"`
	EnabledAt       *time.Time
	LastUsedStep    int64 `gorm:"not null;default:0"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (TwoFactorModel) TableName() string { return "user_two_factor" }

func (m TwoFactorModel) ToDomain() *domain.TwoFactor {
	return &domain.TwoFactor{
		UserID:          m.UserID,
		SecretEncrypted: m.SecretEncrypted,
		EnabledAt:       m.EnabledAt,
		LastUsedStep:    m.LastUsedStep,
	}
}

type RecoveryCodeModel struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	UserID    uuid.UUID `gorm:"type:uuid;not null"`
	CodeHash  string    `gorm:"size:64;not null"`
	UsedAt    *time.Time
	CreatedAt time.Time
}

func (RecoveryCodeModel) TableName() string { return "two_factor_recovery_codes" }

type TrustedDeviceModel struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey"`
	UserID     uuid.UUID `gorm:"type:uuid;not null"`
	TokenHash  string    `gorm:"size:64;not null"`
	UserAgent  string    `gorm:"not null;default:''"`
	ExpiresAt  time.Time `gorm:"not null"`
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

func (TrustedDeviceModel) TableName() string { return "trusted_devices" }

func TrustedDeviceFromDomain(d *domain.TrustedDevice) TrustedDeviceModel {
	return TrustedDeviceModel{
		ID:        d.ID,
		UserID:    d.UserID,
		TokenHash: d.TokenHash,
		UserAgent: d.UserAgent,
		ExpiresAt: d.ExpiresAt,
	}
}
