// Package model: GORM persistence models, one file per entity, plus their domain mappers.
package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type UserModel struct {
	ID                  uuid.UUID `gorm:"type:uuid;primaryKey"`
	Email               string    `gorm:"size:255;not null"`
	FullName            string    `gorm:"size:100;not null"`
	PasswordHash        string    `gorm:"size:255;not null"`
	RoleID              uuid.UUID `gorm:"type:uuid;not null"`
	RoleName            string    `gorm:"->;column:role_name"`
	Status              string    `gorm:"size:20;not null;default:enabled"`
	BaseCurrency        string    `gorm:"size:3;not null;default:IDR"`
	PasswordChangedAt   time.Time `gorm:"default:now()"`
	FailedLoginAttempts int       `gorm:"not null;default:0"`
	LockedUntil         *time.Time
	CreatedAt           time.Time
	CreatedBy           *uuid.UUID `gorm:"type:uuid"`
	UpdatedAt           time.Time
	UpdatedBy           *uuid.UUID     `gorm:"type:uuid"`
	DeletedAt           gorm.DeletedAt `gorm:"index"`
	DeletedBy           *uuid.UUID     `gorm:"type:uuid"`
}

func (UserModel) TableName() string { return "users" }

func (m UserModel) ToDomain() *domain.User {
	return &domain.User{
		ID:                  m.ID,
		Email:               m.Email,
		FullName:            m.FullName,
		PasswordHash:        m.PasswordHash,
		RoleID:              m.RoleID,
		RoleName:            m.RoleName,
		Status:              domain.Status(m.Status),
		BaseCurrency:        domain.Currency(m.BaseCurrency),
		PasswordChangedAt:   m.PasswordChangedAt,
		FailedLoginAttempts: m.FailedLoginAttempts,
		LockedUntil:         m.LockedUntil,
		CreatedAt:           m.CreatedAt,
		UpdatedAt:           m.UpdatedAt,
		CreatedBy:           m.CreatedBy,
		UpdatedBy:           m.UpdatedBy,
		DeletedBy:           m.DeletedBy,
	}
}

func UserFromDomain(u *domain.User) UserModel {
	return UserModel{
		ID:                u.ID,
		Email:             u.Email,
		FullName:          u.FullName,
		PasswordHash:      u.PasswordHash,
		RoleID:            u.RoleID,
		Status:            string(u.Status),
		BaseCurrency:      string(u.BaseCurrency),
		PasswordChangedAt: u.PasswordChangedAt,
		CreatedAt:         u.CreatedAt,
		UpdatedAt:         u.UpdatedAt,
		CreatedBy:         u.CreatedBy,
		UpdatedBy:         u.UpdatedBy,
	}
}

func UsersToDomain(models []UserModel) []domain.User {
	out := make([]domain.User, 0, len(models))
	for _, m := range models {
		out = append(out, *m.ToDomain())
	}
	return out
}
