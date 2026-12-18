package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type WalletType string

const (
	WalletTypeBank    WalletType = "bank"
	WalletTypeEwallet WalletType = "ewallet"
	WalletTypeCard    WalletType = "card"
	WalletTypeCash    WalletType = "cash"
)

func (t WalletType) Valid() bool {
	switch t {
	case WalletTypeBank, WalletTypeEwallet, WalletTypeCard, WalletTypeCash:
		return true
	}
	return false
}

// Day of month a card statement falls due; the table checks the same range.
const (
	MinDueDay = 1
	MaxDueDay = 31
)

type Wallet struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	Name             string
	Type             WalletType
	Icon             string
	Currency         Currency
	Reference        string
	Balance          int64
	CurrentBalance   int64
	BalanceUpdatedAt time.Time
	BalanceUpdatedBy *uuid.UUID
	IncludeInTotal   bool
	CreditLimit      *int64
	DueDay           *int
	CreatedAt        time.Time
	UpdatedAt        time.Time
	CreatedBy        *uuid.UUID
	UpdatedBy        *uuid.UUID
	DeletedBy        *uuid.UUID
}

// CurrencyAmount: one currency's total, for the currencies the headline cannot state.
type CurrencyAmount struct {
	Currency Currency
	Amount   int64
}

// WalletOverview: the balance summary, base currency only.
type WalletOverview struct {
	BaseCurrency     Currency
	TotalHeld        int64
	CountedWallets   int
	OwedOnCards      int64
	Overdrawn        int64
	OverdrawnWallets int
	HeldByCurrency   []CurrencyAmount
}

// NetWorthMonths: how far back the series reaches, the running month included.
const NetWorthMonths = 12

// WalletMovement: what one wallet gained or lost in a calendar month, in its own currency.
type WalletMovement struct {
	WalletID   uuid.UUID
	MonthStart time.Time
	Amount     int64
}

// NetWorthPoint: where a month closed. Debts is zero or negative; Net is the two together.
type NetWorthPoint struct {
	MonthStart time.Time
	Assets     int64
	Debts      int64
	Net        int64
}

// NetWorth: the month-end series in the base currency. It is worked back from the
// balances as they stand, because a restated balance does not keep the one it replaced.
type NetWorth struct {
	Currency         Currency
	Points           []NetWorthPoint
	UncountedWallets int
}

type WalletRepository interface {
	List(ctx context.Context, userID uuid.UUID) ([]Wallet, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*Wallet, error)
	Create(ctx context.Context, wallet *Wallet) error
	Update(ctx context.Context, wallet *Wallet) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	Overview(ctx context.Context, userID uuid.UUID) (WalletOverview, error)
	Options(ctx context.Context, userID uuid.UUID) ([]WalletOption, error)
	MonthlyMovements(ctx context.Context, userID uuid.UUID) ([]WalletMovement, error)
}

// WalletOption: id and name only, for the wallet filter dropdown.
type WalletOption struct {
	ID       uuid.UUID
	Name     string
	Currency Currency
}

type CreateWalletInput struct {
	Name           string
	Type           WalletType
	Icon           string
	Currency       Currency
	Reference      string
	Balance        int64
	IncludeInTotal bool
	CreditLimit    *int64
	DueDay         *int
}

type UpdateWalletInput struct {
	Name           *string
	Type           *WalletType
	Icon           *string
	Currency       *Currency
	Reference      *string
	Balance        *int64
	IncludeInTotal *bool
	CreditLimit    *int64
	DueDay         *int
}

type WalletService interface {
	List(ctx context.Context, userID uuid.UUID) ([]Wallet, error)
	GetByID(ctx context.Context, userID, id uuid.UUID) (*Wallet, error)
	Create(ctx context.Context, userID uuid.UUID, input CreateWalletInput) (*Wallet, error)
	Update(ctx context.Context, userID, id uuid.UUID, input UpdateWalletInput) (*Wallet, error)
	Delete(ctx context.Context, userID, id uuid.UUID) error
	Overview(ctx context.Context, userID uuid.UUID) (WalletOverview, error)
	NetWorth(ctx context.Context, userID uuid.UUID, now time.Time) (NetWorth, error)
	Options(ctx context.Context, userID uuid.UUID) ([]WalletOption, error)
}
