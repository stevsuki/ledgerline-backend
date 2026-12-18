package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Transfer: money moved between two of an account's own wallets, so neither income nor expense.
type Transfer struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	FromWalletID   uuid.UUID
	ToWalletID     uuid.UUID
	FromWalletName string
	ToWalletName   string
	// Both positive. They differ only when the two wallets hold different currencies.
	AmountOut   int64
	CurrencyOut Currency
	AmountIn    int64
	CurrencyIn  Currency
	Note        string
	OccurredAt  time.Time
	CreatedAt   time.Time
	CreatedBy   *uuid.UUID
	UpdatedAt   time.Time
	UpdatedBy   *uuid.UUID
	DeletedBy   *uuid.UUID
}

// TransferNoteMaxLength matches the column.
const TransferNoteMaxLength = 255

type TransferFilter struct {
	// WalletID: either side of the transfer.
	WalletID     *uuid.UUID
	OccurredFrom *time.Time
	OccurredTo   *time.Time
	Limit        int
	Offset       int
}

type TransferRepository interface {
	List(ctx context.Context, userID uuid.UUID, filter TransferFilter) ([]Transfer, int, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*Transfer, error)
	Create(ctx context.Context, transfer *Transfer) error
	Update(ctx context.Context, transfer *Transfer) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
}

// SaveTransferInput: the whole record, for create and update alike; its currencies are the wallets'.
type SaveTransferInput struct {
	FromWalletID uuid.UUID
	ToWalletID   uuid.UUID
	AmountOut    int64
	// AmountIn: what arrived. Required across currencies, AmountOut when left nil within one.
	AmountIn   *int64
	Note       string
	OccurredAt time.Time
}

type TransferService interface {
	List(ctx context.Context, userID uuid.UUID, filter TransferFilter) ([]Transfer, int, error)
	GetByID(ctx context.Context, userID, id uuid.UUID) (*Transfer, error)
	Create(ctx context.Context, userID uuid.UUID, input SaveTransferInput) (*Transfer, error)
	Update(ctx context.Context, userID, id uuid.UUID, input SaveTransferInput) (*Transfer, error)
	Delete(ctx context.Context, userID, id uuid.UUID) error
}
