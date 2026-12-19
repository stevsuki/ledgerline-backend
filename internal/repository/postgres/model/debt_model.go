package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type DebtModel struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey"`
	UserID       uuid.UUID  `gorm:"type:uuid;not null;index"`
	Direction    string     `gorm:"size:10;not null"`
	Counterparty string     `gorm:"size:100;not null"`
	WalletID     uuid.UUID  `gorm:"type:uuid;not null;index"`
	Amount       int64      `gorm:"not null"`
	Currency     string     `gorm:"size:3;not null"`
	OccurredAt   time.Time  `gorm:"not null"`
	DueDate      *time.Time `gorm:"type:date"`
	Note         string     `gorm:"size:255;not null"`
	CreatedAt    time.Time
	CreatedBy    *uuid.UUID `gorm:"type:uuid"`
	UpdatedAt    time.Time
	UpdatedBy    *uuid.UUID     `gorm:"type:uuid"`
	DeletedAt    gorm.DeletedAt `gorm:"index"`
	DeletedBy    *uuid.UUID     `gorm:"type:uuid"`
}

func (DebtModel) TableName() string { return "debts" }

func DebtFromDomain(d *domain.Debt) DebtModel {
	return DebtModel{
		ID:           d.ID,
		UserID:       d.UserID,
		Direction:    string(d.Direction),
		Counterparty: d.Counterparty,
		WalletID:     d.WalletID,
		Amount:       d.Amount,
		Currency:     string(d.Currency),
		OccurredAt:   d.OccurredAt,
		DueDate:      d.DueDate,
		Note:         d.Note,
		CreatedAt:    d.CreatedAt,
		CreatedBy:    d.CreatedBy,
		UpdatedAt:    d.UpdatedAt,
		UpdatedBy:    d.UpdatedBy,
	}
}

// DebtRow: a debt read back with its wallet's name and its payments summed.
type DebtRow struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	Direction    string
	Counterparty string
	WalletID     uuid.UUID
	WalletName   string
	Amount       int64
	Currency     string
	OccurredAt   time.Time
	DueDate      *time.Time
	Note         string
	Paid         int64
	PaymentCount int
	LastPaidAt   *time.Time
	CreatedAt    time.Time
	CreatedBy    *uuid.UUID
	UpdatedAt    time.Time
	UpdatedBy    *uuid.UUID
	DeletedBy    *uuid.UUID
}

func (r *DebtRow) ToDomain() *domain.Debt {
	return &domain.Debt{
		ID:           r.ID,
		UserID:       r.UserID,
		Direction:    domain.DebtDirection(r.Direction),
		Counterparty: r.Counterparty,
		WalletID:     r.WalletID,
		WalletName:   r.WalletName,
		Amount:       r.Amount,
		Currency:     domain.Currency(r.Currency),
		OccurredAt:   r.OccurredAt,
		DueDate:      r.DueDate,
		Note:         r.Note,
		Paid:         r.Paid,
		PaymentCount: r.PaymentCount,
		LastPaidAt:   r.LastPaidAt,
		CreatedAt:    r.CreatedAt,
		CreatedBy:    r.CreatedBy,
		UpdatedAt:    r.UpdatedAt,
		UpdatedBy:    r.UpdatedBy,
		DeletedBy:    r.DeletedBy,
	}
}

func DebtRowsToDomain(rows []DebtRow) []domain.Debt {
	out := make([]domain.Debt, 0, len(rows))
	for i := range rows {
		out = append(out, *rows[i].ToDomain())
	}
	return out
}

type DebtPaymentModel struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey"`
	DebtID     uuid.UUID `gorm:"type:uuid;not null;index"`
	UserID     uuid.UUID `gorm:"type:uuid;not null;index"`
	WalletID   uuid.UUID `gorm:"type:uuid;not null;index"`
	WalletName string    `gorm:"->"`
	Amount     int64     `gorm:"not null"`
	Currency   string    `gorm:"size:3;not null"`
	PaidAt     time.Time `gorm:"not null"`
	Note       string    `gorm:"size:255;not null"`
	CreatedAt  time.Time
	CreatedBy  *uuid.UUID `gorm:"type:uuid"`
}

func (DebtPaymentModel) TableName() string { return "debt_payments" }

func (m *DebtPaymentModel) ToDomain() *domain.DebtPayment {
	return &domain.DebtPayment{
		ID:         m.ID,
		DebtID:     m.DebtID,
		UserID:     m.UserID,
		WalletID:   m.WalletID,
		WalletName: m.WalletName,
		Amount:     m.Amount,
		Currency:   domain.Currency(m.Currency),
		PaidAt:     m.PaidAt,
		Note:       m.Note,
		CreatedAt:  m.CreatedAt,
		CreatedBy:  m.CreatedBy,
	}
}

func DebtPaymentFromDomain(p *domain.DebtPayment) DebtPaymentModel {
	return DebtPaymentModel{
		ID:        p.ID,
		DebtID:    p.DebtID,
		UserID:    p.UserID,
		WalletID:  p.WalletID,
		Amount:    p.Amount,
		Currency:  string(p.Currency),
		PaidAt:    p.PaidAt,
		Note:      p.Note,
		CreatedAt: p.CreatedAt,
		CreatedBy: p.CreatedBy,
	}
}
