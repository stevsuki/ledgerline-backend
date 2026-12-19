package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type ListDebtsQuery struct {
	Direction string `form:"direction" binding:"omitempty,oneof=payable receivable" example:"payable"`
	Status    string `form:"status" binding:"omitempty,oneof=active settled" example:"active"`
	Date      string `form:"date" binding:"omitempty,datetime=2006-01-02" example:"2026-12-18"`
}

func (q ListDebtsQuery) Filter() domain.DebtFilter {
	filter := domain.DebtFilter{Status: domain.DebtStatusFilter(q.Status)}
	if q.Direction != "" {
		direction := domain.DebtDirection(q.Direction)
		filter.Direction = &direction
	}
	return filter
}

type CreateDebtRequestDTO struct {
	Direction    string    `json:"direction" binding:"required,oneof=payable receivable" example:"payable"`
	Counterparty string    `json:"counterparty" binding:"required,max=100" example:"Budi"`
	WalletID     uuid.UUID `json:"wallet_id" binding:"required" example:"b0000000-0000-0000-0000-000000000002"`
	Amount       int64     `json:"amount" binding:"required" example:"2000000"`
	// OccurredAt: now when left out.
	OccurredAt *time.Time `json:"occurred_at" example:"2026-12-01T10:00:00+07:00"`
	DueDate    *string    `json:"due_date" binding:"omitempty,datetime=2006-01-02" example:"2027-01-31"`
	Note       string     `json:"note" binding:"omitempty,max=255" example:"For the motorbike repair"`
}

func (r CreateDebtRequestDTO) ToInput() domain.CreateDebtInput {
	input := domain.CreateDebtInput{
		Direction:    domain.DebtDirection(r.Direction),
		Counterparty: r.Counterparty,
		WalletID:     r.WalletID,
		Amount:       r.Amount,
		DueDate:      optionalDate(r.DueDate),
		Note:         r.Note,
	}
	if r.OccurredAt != nil {
		input.OccurredAt = *r.OccurredAt
	}
	return input
}

type UpdateDebtRequestDTO struct {
	Counterparty *string    `json:"counterparty" binding:"omitempty,max=100" example:"Budi"`
	WalletID     *uuid.UUID `json:"wallet_id" binding:"omitempty" example:"b0000000-0000-0000-0000-000000000002"`
	Amount       *int64     `json:"amount" binding:"omitempty" example:"2000000"`
	OccurredAt   *time.Time `json:"occurred_at" example:"2026-12-01T10:00:00+07:00"`
	DueDate      *string    `json:"due_date" binding:"omitempty,datetime=2006-01-02" example:"2027-01-31"`
	// ClearDueDate: drops the date; an absent due_date means "unchanged".
	ClearDueDate bool    `json:"clear_due_date" example:"false"`
	Note         *string `json:"note" binding:"omitempty,max=255" example:"For the motorbike repair"`
}

func (r UpdateDebtRequestDTO) ToInput() domain.UpdateDebtInput {
	return domain.UpdateDebtInput{
		Counterparty: r.Counterparty,
		WalletID:     r.WalletID,
		Amount:       r.Amount,
		OccurredAt:   r.OccurredAt,
		DueDate:      optionalDate(r.DueDate),
		ClearDueDate: r.ClearDueDate,
		Note:         r.Note,
	}
}

type CreateDebtPaymentRequestDTO struct {
	Amount int64 `json:"amount" binding:"required" example:"500000"`
	// WalletID: the debt's own wallet when left out.
	WalletID *uuid.UUID `json:"wallet_id" binding:"omitempty" example:"b0000000-0000-0000-0000-000000000002"`
	// PaidAt: now when left out.
	PaidAt *time.Time `json:"paid_at" example:"2026-12-18T09:00:00+07:00"`
	Note   string     `json:"note" binding:"omitempty,max=255" example:"First instalment"`
}

func (r CreateDebtPaymentRequestDTO) ToInput() domain.CreateDebtPaymentInput {
	input := domain.CreateDebtPaymentInput{Amount: r.Amount, WalletID: r.WalletID, Note: r.Note}
	if r.PaidAt != nil {
		input.PaidAt = *r.PaidAt
	}
	return input
}

type DebtResponseDTO struct {
	ID           uuid.UUID  `json:"id" example:"b0000000-0000-0000-0000-000000000002"`
	Direction    string     `json:"direction" example:"payable" enum:"payable,receivable"`
	Counterparty string     `json:"counterparty" example:"Budi"`
	WalletID     uuid.UUID  `json:"wallet_id" example:"b0000000-0000-0000-0000-000000000002"`
	WalletName   string     `json:"wallet_name" example:"BCA"`
	Currency     string     `json:"currency" example:"IDR" enum:"IDR,USD,SGD"`
	Amount       int64      `json:"amount" example:"2000000"`
	Paid         int64      `json:"paid" example:"500000"`
	Outstanding  int64      `json:"outstanding" example:"1500000"`
	Percent      int        `json:"percent" example:"25"`
	OccurredAt   time.Time  `json:"occurred_at" example:"2026-12-01T10:00:00+07:00"`
	DueDate      *string    `json:"due_date" example:"2027-01-31"`
	DaysLeft     *int       `json:"days_left" example:"44"`
	Status       string     `json:"status" example:"open" enum:"settled,overdue,due_soon,open"`
	Note         string     `json:"note" example:"For the motorbike repair"`
	PaymentCount int        `json:"payment_count" example:"1"`
	LastPaidAt   *time.Time `json:"last_paid_at" example:"2026-12-18T09:00:00+07:00"`
	CreatedAt    time.Time  `json:"created_at" example:"2026-12-01T10:00:00+07:00"`
}

func NewDebtResponseDTO(d *domain.Debt, today time.Time) DebtResponseDTO {
	return DebtResponseDTO{
		ID:           d.ID,
		Direction:    string(d.Direction),
		Counterparty: d.Counterparty,
		WalletID:     d.WalletID,
		WalletName:   d.WalletName,
		Currency:     string(d.Currency),
		Amount:       d.Amount,
		Paid:         d.Paid,
		Outstanding:  d.Outstanding(),
		Percent:      d.Percent(),
		OccurredAt:   d.OccurredAt,
		DueDate:      formatOptionalDate(d.DueDate),
		DaysLeft:     d.DaysLeft(today),
		Status:       string(d.Status(today)),
		Note:         d.Note,
		PaymentCount: d.PaymentCount,
		LastPaidAt:   d.LastPaidAt,
		CreatedAt:    d.CreatedAt,
	}
}

func NewDebtResponseDTOs(debts []domain.Debt, today time.Time) []DebtResponseDTO {
	out := make([]DebtResponseDTO, 0, len(debts))
	for i := range debts {
		out = append(out, NewDebtResponseDTO(&debts[i], today))
	}
	return out
}

type DebtPaymentResponseDTO struct {
	ID         uuid.UUID `json:"id" example:"b0000000-0000-0000-0000-000000000002"`
	WalletID   uuid.UUID `json:"wallet_id" example:"b0000000-0000-0000-0000-000000000002"`
	WalletName string    `json:"wallet_name" example:"Cash"`
	Amount     int64     `json:"amount" example:"500000"`
	Currency   string    `json:"currency" example:"IDR" enum:"IDR,USD,SGD"`
	PaidAt     time.Time `json:"paid_at" example:"2026-12-18T09:00:00+07:00"`
	Note       string    `json:"note" example:"First instalment"`
}

func NewDebtPaymentResponseDTOs(payments []domain.DebtPayment) []DebtPaymentResponseDTO {
	out := make([]DebtPaymentResponseDTO, 0, len(payments))
	for _, p := range payments {
		out = append(out, DebtPaymentResponseDTO{
			ID:         p.ID,
			WalletID:   p.WalletID,
			WalletName: p.WalletName,
			Amount:     p.Amount,
			Currency:   string(p.Currency),
			PaidAt:     p.PaidAt,
			Note:       p.Note,
		})
	}
	return out
}

type DebtSideResponseDTO struct {
	Outstanding  int64 `json:"outstanding" example:"1500000"`
	ActiveCount  int   `json:"active_count" example:"2"`
	OverdueCount int   `json:"overdue_count" example:"0"`
}

type DebtOverviewResponseDTO struct {
	Currency       string              `json:"currency" example:"IDR"`
	Payable        DebtSideResponseDTO `json:"payable"`
	Receivable     DebtSideResponseDTO `json:"receivable"`
	Net            int64               `json:"net" example:"-500000"`
	SettledCount   int                 `json:"settled_count" example:"3"`
	UncountedDebts int                 `json:"uncounted_debts" example:"0"`
	Upcoming       []DebtResponseDTO   `json:"upcoming"`
}

func NewDebtOverviewResponseDTO(o domain.DebtOverview, today time.Time) DebtOverviewResponseDTO {
	side := func(s domain.DebtSide) DebtSideResponseDTO {
		return DebtSideResponseDTO{Outstanding: s.Outstanding, ActiveCount: s.ActiveCount, OverdueCount: s.OverdueCount}
	}
	return DebtOverviewResponseDTO{
		Currency:       string(o.Currency),
		Payable:        side(o.Payable),
		Receivable:     side(o.Receivable),
		Net:            o.Net,
		SettledCount:   o.SettledCount,
		UncountedDebts: o.UncountedDebts,
		Upcoming:       NewDebtResponseDTOs(o.Upcoming, today),
	}
}
