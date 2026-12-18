package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type TransferModel struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey"`
	UserID       uuid.UUID `gorm:"type:uuid;not null;index"`
	FromWalletID uuid.UUID `gorm:"type:uuid;not null;index"`
	ToWalletID   uuid.UUID `gorm:"type:uuid;not null;index"`

	FromWalletName string `gorm:"->"`
	ToWalletName   string `gorm:"->"`

	AmountOut   int64     `gorm:"not null"`
	CurrencyOut string    `gorm:"size:3;not null"`
	AmountIn    int64     `gorm:"not null"`
	CurrencyIn  string    `gorm:"size:3;not null"`
	Note        string    `gorm:"size:255;not null"`
	OccurredAt  time.Time `gorm:"not null"`
	CreatedAt   time.Time
	CreatedBy   *uuid.UUID `gorm:"type:uuid"`
	UpdatedAt   time.Time
	UpdatedBy   *uuid.UUID     `gorm:"type:uuid"`
	DeletedAt   gorm.DeletedAt `gorm:"index"`
	DeletedBy   *uuid.UUID     `gorm:"type:uuid"`
}

func (TransferModel) TableName() string { return "transfers" }

func (m TransferModel) ToDomain() *domain.Transfer {
	return &domain.Transfer{
		ID:             m.ID,
		UserID:         m.UserID,
		FromWalletID:   m.FromWalletID,
		ToWalletID:     m.ToWalletID,
		FromWalletName: m.FromWalletName,
		ToWalletName:   m.ToWalletName,
		AmountOut:      m.AmountOut,
		CurrencyOut:    domain.Currency(m.CurrencyOut),
		AmountIn:       m.AmountIn,
		CurrencyIn:     domain.Currency(m.CurrencyIn),
		Note:           m.Note,
		OccurredAt:     m.OccurredAt,
		CreatedAt:      m.CreatedAt,
		CreatedBy:      m.CreatedBy,
		UpdatedAt:      m.UpdatedAt,
		UpdatedBy:      m.UpdatedBy,
		DeletedBy:      m.DeletedBy,
	}
}

func TransferFromDomain(t *domain.Transfer) TransferModel {
	return TransferModel{
		ID:           t.ID,
		UserID:       t.UserID,
		FromWalletID: t.FromWalletID,
		ToWalletID:   t.ToWalletID,
		AmountOut:    t.AmountOut,
		CurrencyOut:  string(t.CurrencyOut),
		AmountIn:     t.AmountIn,
		CurrencyIn:   string(t.CurrencyIn),
		Note:         t.Note,
		OccurredAt:   t.OccurredAt,
		CreatedAt:    t.CreatedAt,
		CreatedBy:    t.CreatedBy,
		UpdatedAt:    t.UpdatedAt,
		UpdatedBy:    t.UpdatedBy,
	}
}

func TransfersToDomain(rows []TransferModel) []domain.Transfer {
	out := make([]domain.Transfer, 0, len(rows))
	for _, row := range rows {
		out = append(out, *row.ToDomain())
	}
	return out
}
