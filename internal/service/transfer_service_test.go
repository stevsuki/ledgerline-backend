package service_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/internal/mocks"
	"github.com/stevensuki/ledgerline-backend/internal/service"
)

func TestTransferService_Create(t *testing.T) {
	t.Parallel()

	userID := uuid.New()
	bca := &domain.Wallet{ID: uuid.New(), Name: "BCA", Currency: domain.CurrencyIDR}
	gopay := &domain.Wallet{ID: uuid.New(), Name: "GoPay", Currency: domain.CurrencyIDR}
	paypal := &domain.Wallet{ID: uuid.New(), Name: "Paypal", Currency: domain.CurrencyUSD}
	stranger := uuid.New()
	at := time.Date(2026, time.September, 10, 9, 0, 0, 0, time.UTC)
	amount := func(n int64) *int64 { return &n }

	cases := []struct {
		name         string
		input        domain.SaveTransferInput
		wantCode     string
		wantField    string
		wantIn       int64
		wantCurrency domain.Currency
	}{
		{
			name:   "within one currency what leaves is what arrives",
			input:  domain.SaveTransferInput{FromWalletID: bca.ID, ToWalletID: gopay.ID, AmountOut: 500_000, OccurredAt: at},
			wantIn: 500_000, wantCurrency: domain.CurrencyIDR,
		},
		{
			name: "across currencies each side keeps its own figure",
			input: domain.SaveTransferInput{
				FromWalletID: bca.ID, ToWalletID: paypal.ID, AmountOut: 1_600_000, AmountIn: amount(10_000), OccurredAt: at,
			},
			wantIn: 10_000, wantCurrency: domain.CurrencyUSD,
		},
		{
			name:     "across currencies the arriving figure cannot be guessed",
			input:    domain.SaveTransferInput{FromWalletID: bca.ID, ToWalletID: paypal.ID, AmountOut: 1_600_000, OccurredAt: at},
			wantCode: domain.CodeTransferInvalidAmount, wantField: "amount_in",
		},
		{
			name: "within one currency the two sides may not disagree",
			input: domain.SaveTransferInput{
				FromWalletID: bca.ID, ToWalletID: gopay.ID, AmountOut: 500_000, AmountIn: amount(493_500), OccurredAt: at,
			},
			wantCode: domain.CodeTransferInvalidAmount, wantField: "amount_in",
		},
		{
			name:     "a wallet cannot pay itself",
			input:    domain.SaveTransferInput{FromWalletID: bca.ID, ToWalletID: bca.ID, AmountOut: 1, OccurredAt: at},
			wantCode: domain.CodeTransferSameWallet, wantField: "to_wallet_id",
		},
		{
			name:     "somebody else's wallet is refused by field",
			input:    domain.SaveTransferInput{FromWalletID: bca.ID, ToWalletID: stranger, AmountOut: 1, OccurredAt: at},
			wantCode: domain.CodeTransferInvalidWallet, wantField: "to_wallet_id",
		},
		{
			name:     "a negative amount is not a way to reverse it",
			input:    domain.SaveTransferInput{FromWalletID: bca.ID, ToWalletID: gopay.ID, AmountOut: -5, OccurredAt: at},
			wantCode: domain.CodeTransferInvalidAmount, wantField: "amount_out",
		},
		{
			name: "a note longer than its column",
			input: domain.SaveTransferInput{
				FromWalletID: bca.ID, ToWalletID: gopay.ID, AmountOut: 1, OccurredAt: at,
				Note: strings.Repeat("a", domain.TransferNoteMaxLength+1),
			},
			wantCode: domain.CodeTransferInvalidData, wantField: "note",
		},
		{
			name:     "a date is required",
			input:    domain.SaveTransferInput{FromWalletID: bca.ID, ToWalletID: gopay.ID, AmountOut: 1},
			wantCode: domain.CodeTransferInvalidData, wantField: "occurred_at",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			wallets := new(mocks.WalletRepository)
			for _, wallet := range []*domain.Wallet{bca, gopay, paypal} {
				wallets.On("GetByID", mock.Anything, wallet.ID, userID).Return(wallet, nil)
			}
			wallets.On("GetByID", mock.Anything, stranger, userID).
				Return(nil, domain.NotFound(domain.CodeWalletNotFound, "wallet not found"))
			transfers := new(mocks.TransferRepository)
			transfers.On("Create", mock.Anything, mock.Anything).Return(nil)

			got, err := service.NewTransferService(transfers, wallets, new(mocks.AuditLogRepository)).
				Create(context.Background(), userID, tc.input)

			if tc.wantCode != "" {
				failure, ok := domain.AsError(err)
				require.True(t, ok, "want a domain error, got %v", err)
				assert.Equal(t, tc.wantCode, failure.Code)
				assert.Equal(t, tc.wantField, failure.Field)
				transfers.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.input.AmountOut, got.AmountOut)
			assert.Equal(t, domain.CurrencyIDR, got.CurrencyOut)
			assert.Equal(t, tc.wantIn, got.AmountIn)
			assert.Equal(t, tc.wantCurrency, got.CurrencyIn)
		})
	}
}
