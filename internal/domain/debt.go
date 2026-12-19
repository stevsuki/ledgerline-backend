package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// DebtDirection: which way the money is owed.
type DebtDirection string

const (
	// DebtPayable: borrowed, so this account owes it.
	DebtPayable DebtDirection = "payable"
	// DebtReceivable: lent, so it is owed to this account.
	DebtReceivable DebtDirection = "receivable"
)

func (d DebtDirection) Valid() bool {
	return d == DebtPayable || d == DebtReceivable
}

// DebtStatus: where a debt stands on one day.
type DebtStatus string

const (
	DebtSettled DebtStatus = "settled"  // nothing left to pay
	DebtOverdue DebtStatus = "overdue"  // past its due date with something left
	DebtDueSoon DebtStatus = "due_soon" // due inside DebtDueSoonDays
	DebtOpen    DebtStatus = "open"     // something left, no date near
)

const (
	// DebtDueSoonDays: how close a due date has to be for the debt to read "due soon".
	DebtDueSoonDays = 7

	DebtCounterpartyMaxLength = 100
	DebtNoteMaxLength         = 255
)

// Debt: money owed between this account and somebody outside it.
// Paid is summed from its payments; it is never stored.
type Debt struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	Direction    DebtDirection
	Counterparty string
	WalletID     uuid.UUID
	WalletName   string
	Amount       int64
	Currency     Currency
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

// Outstanding: what is still owed, never below nothing.
func (d Debt) Outstanding() int64 {
	return max(0, d.Amount-d.Paid)
}

// Percent: the share paid, floored so one rupiah short never reads 100.
func (d Debt) Percent() int {
	if d.Amount <= 0 {
		return 0
	}
	return int(min(percentWhole, max(0, d.Paid)*percentWhole/d.Amount))
}

// DaysLeft: days from today to the due date, negative when past; nil without a date.
func (d Debt) DaysLeft(today time.Time) *int {
	if d.DueDate == nil {
		return nil
	}
	days := int(dayOf(*d.DueDate).Sub(dayOf(today)).Hours() / hoursPerDay)
	return &days
}

// Status: settled once paid off, else read from the due date.
func (d Debt) Status(today time.Time) DebtStatus {
	if d.Outstanding() == 0 {
		return DebtSettled
	}
	days := d.DaysLeft(today)
	switch {
	case days == nil:
		return DebtOpen
	case *days < 0:
		return DebtOverdue
	case *days <= DebtDueSoonDays:
		return DebtDueSoon
	default:
		return DebtOpen
	}
}

// Signed: the debt as net worth reads it, owed to others negative.
func (d Debt) Signed(amount int64) int64 {
	if d.Direction == DebtPayable {
		return -amount
	}
	return amount
}

const hoursPerDay = 24

// DebtPayment: money handed over against a debt, in either direction.
type DebtPayment struct {
	ID         uuid.UUID
	DebtID     uuid.UUID
	UserID     uuid.UUID
	WalletID   uuid.UUID
	WalletName string
	Amount     int64
	Currency   Currency
	PaidAt     time.Time
	Note       string
	CreatedAt  time.Time
	CreatedBy  *uuid.UUID
}

// DebtStatusFilter: which debts a list shows.
type DebtStatusFilter string

const (
	DebtFilterAll     DebtStatusFilter = ""
	DebtFilterActive  DebtStatusFilter = "active"
	DebtFilterSettled DebtStatusFilter = "settled"
)

type DebtFilter struct {
	Direction *DebtDirection
	Status    DebtStatusFilter
}

// DebtSide: one direction's totals in the base currency.
type DebtSide struct {
	Outstanding  int64
	ActiveCount  int
	OverdueCount int
}

// DebtOverview: the dashboard figures. Totals are base currency only; the rest is counted.
type DebtOverview struct {
	Currency       Currency
	Payable        DebtSide
	Receivable     DebtSide
	Net            int64 // receivable less payable
	SettledCount   int
	UncountedDebts int
	// Upcoming: active debts with a due date, soonest (most overdue) first.
	Upcoming []Debt
}

// DebtOverviewUpcoming: how many dated debts the overview lists.
const DebtOverviewUpcoming = 5

type DebtRepository interface {
	List(ctx context.Context, userID uuid.UUID, filter DebtFilter) ([]Debt, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*Debt, error)
	// Lock holds the debt's row until the transaction ctx carries ends.
	Lock(ctx context.Context, id, userID uuid.UUID) error
	Create(ctx context.Context, debt *Debt) error
	Update(ctx context.Context, debt *Debt) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	ListPayments(ctx context.Context, debtID, userID uuid.UUID) ([]DebtPayment, error)
	GetPayment(ctx context.Context, id, debtID, userID uuid.UUID) (*DebtPayment, error)
	CreatePayment(ctx context.Context, payment *DebtPayment) error
	DeletePayment(ctx context.Context, id, debtID, userID uuid.UUID) error
	// MonthlyMovements: each debt's signed change by month, keyed by debt id, for net worth.
	MonthlyMovements(ctx context.Context, userID uuid.UUID) ([]WalletMovement, error)
}

type CreateDebtInput struct {
	Direction    DebtDirection
	Counterparty string
	WalletID     uuid.UUID
	Amount       int64
	OccurredAt   time.Time
	DueDate      *time.Time
	Note         string
}

// UpdateDebtInput: nil leaves a field as it is. The direction never changes.
type UpdateDebtInput struct {
	Counterparty *string
	WalletID     *uuid.UUID
	Amount       *int64
	OccurredAt   *time.Time
	DueDate      *time.Time
	ClearDueDate bool
	Note         *string
}

type CreateDebtPaymentInput struct {
	Amount int64
	// WalletID: the debt's own wallet when nil.
	WalletID *uuid.UUID
	// PaidAt: now when zero.
	PaidAt time.Time
	Note   string
}

type DebtService interface {
	List(ctx context.Context, userID uuid.UUID, filter DebtFilter) ([]Debt, error)
	GetByID(ctx context.Context, userID, id uuid.UUID) (*Debt, error)
	Create(ctx context.Context, userID uuid.UUID, input CreateDebtInput) (*Debt, error)
	Update(ctx context.Context, userID, id uuid.UUID, input UpdateDebtInput) (*Debt, error)
	Delete(ctx context.Context, userID, id uuid.UUID) error
	Overview(ctx context.Context, userID uuid.UUID, today time.Time) (DebtOverview, error)
	ListPayments(ctx context.Context, userID, debtID uuid.UUID) ([]DebtPayment, error)
	AddPayment(ctx context.Context, userID, debtID uuid.UUID, input CreateDebtPaymentInput) (*Debt, error)
	DeletePayment(ctx context.Context, userID, debtID, paymentID uuid.UUID) (*Debt, error)
}
