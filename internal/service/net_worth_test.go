package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

func TestNetWorthOf(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 18, 5, 0, 0, 0, time.UTC)
	wallet := func(balance int64, currency domain.Currency, created time.Time) domain.Wallet {
		return domain.Wallet{
			ID: uuid.New(), CurrentBalance: balance, Currency: currency, IncludeInTotal: true, CreatedAt: created,
		}
	}

	t.Run("each month closes on today less what moved after it", func(t *testing.T) {
		t.Parallel()
		bank := wallet(10_000_000, domain.CurrencyIDR, now)
		card := wallet(-2_000_000, domain.CurrencyIDR, now)
		dollars := wallet(50_000, domain.CurrencyUSD, now)
		hidden := wallet(99_000_000, domain.CurrencyIDR, now)
		hidden.IncludeInTotal = false

		worth := netWorthOf([]domain.Wallet{bank, card, dollars, hidden}, []domain.WalletMovement{
			{WalletID: bank.ID, MonthStart: day(2026, time.October, 1), Amount: 1_000_000},
			{WalletID: bank.ID, MonthStart: day(2026, time.December, 1), Amount: 4_000_000},
			{WalletID: card.ID, MonthStart: day(2026, time.November, 1), Amount: -2_000_000},
			{WalletID: bank.ID, MonthStart: day(2027, time.January, 1), Amount: 500_000},
			{WalletID: hidden.ID, MonthStart: day(2026, time.January, 1), Amount: 7},
		}, domain.CurrencyIDR, now)

		assert.Equal(t, 1, worth.UncountedWallets)
		assert.Equal(t, []domain.NetWorthPoint{
			{MonthStart: day(2026, time.October, 1), Assets: 5_500_000, Net: 5_500_000},
			{MonthStart: day(2026, time.November, 1), Assets: 5_500_000, Debts: -2_000_000, Net: 3_500_000},
			{MonthStart: day(2026, time.December, 1), Assets: 10_000_000, Debts: -2_000_000, Net: 8_000_000},
		}, worth.Points)
	})

	t.Run("the series is capped, however old the records", func(t *testing.T) {
		t.Parallel()
		worth := netWorthOf([]domain.Wallet{wallet(1, domain.CurrencyIDR, day(2020, time.March, 9))}, nil, domain.CurrencyIDR, now)
		assert.Len(t, worth.Points, domain.NetWorthMonths)
		assert.Equal(t, day(2026, time.January, 1), worth.Points[0].MonthStart)
	})

	t.Run("nothing to count is an empty series, not a zero", func(t *testing.T) {
		t.Parallel()
		worth := netWorthOf([]domain.Wallet{wallet(1, domain.CurrencyUSD, now)}, nil, domain.CurrencyIDR, now)
		assert.Empty(t, worth.Points)
		assert.Equal(t, 1, worth.UncountedWallets)
	})
}
