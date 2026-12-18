package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type ListTransfersQuery struct {
	Page     int        `form:"page" binding:"omitempty,min=1" example:"1"`
	PerPage  int        `form:"per_page" binding:"omitempty,min=1,max=100" example:"10"`
	WalletID *uuid.UUID `form:"wallet,parser=encoding.TextUnmarshaler" binding:"omitempty"`
}

// SaveTransferRequestDTO: create and update take the whole record, since each field leans on the others.
type SaveTransferRequestDTO struct {
	FromWalletID uuid.UUID `json:"from_wallet_id" binding:"required"`
	ToWalletID   uuid.UUID `json:"to_wallet_id" binding:"required"`
	AmountOut    int64     `json:"amount_out" binding:"required" example:"500000"`
	// AmountIn: only needed when the two wallets hold different currencies.
	AmountIn   *int64    `json:"amount_in" binding:"omitempty" example:"500000"`
	Note       string    `json:"note" example:"Top up"`
	OccurredAt time.Time `json:"occurred_at" binding:"required" example:"2026-09-10T09:00:00+07:00"`
}

func (r SaveTransferRequestDTO) ToInput() domain.SaveTransferInput {
	return domain.SaveTransferInput{
		FromWalletID: r.FromWalletID,
		ToWalletID:   r.ToWalletID,
		AmountOut:    r.AmountOut,
		AmountIn:     r.AmountIn,
		Note:         r.Note,
		OccurredAt:   r.OccurredAt,
	}
}

type TransferResponseDTO struct {
	ID             uuid.UUID `json:"id"`
	FromWalletID   uuid.UUID `json:"from_wallet_id"`
	ToWalletID     uuid.UUID `json:"to_wallet_id"`
	FromWalletName string    `json:"from_wallet_name" example:"BCA"`
	ToWalletName   string    `json:"to_wallet_name" example:"GoPay"`
	AmountOut      int64     `json:"amount_out" example:"500000"`
	CurrencyOut    string    `json:"currency_out" example:"IDR"`
	AmountIn       int64     `json:"amount_in" example:"500000"`
	CurrencyIn     string    `json:"currency_in" example:"IDR"`
	Note           string    `json:"note" example:"Top up"`
	OccurredAt     time.Time `json:"occurred_at" example:"2026-09-10T09:00:00+07:00"`
}

func NewTransferResponseDTO(t *domain.Transfer) TransferResponseDTO {
	return TransferResponseDTO{
		ID:             t.ID,
		FromWalletID:   t.FromWalletID,
		ToWalletID:     t.ToWalletID,
		FromWalletName: t.FromWalletName,
		ToWalletName:   t.ToWalletName,
		AmountOut:      t.AmountOut,
		CurrencyOut:    string(t.CurrencyOut),
		AmountIn:       t.AmountIn,
		CurrencyIn:     string(t.CurrencyIn),
		Note:           t.Note,
		OccurredAt:     t.OccurredAt,
	}
}

func NewTransferResponseDTOs(transfers []domain.Transfer) []TransferResponseDTO {
	out := make([]TransferResponseDTO, 0, len(transfers))
	for i := range transfers {
		out = append(out, NewTransferResponseDTO(&transfers[i]))
	}
	return out
}
