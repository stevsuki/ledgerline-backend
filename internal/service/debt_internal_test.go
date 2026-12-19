package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

func TestDebtOverviewOf(t *testing.T) {
	t.Parallel()

	today := day(2026, time.December, 18)
	due := func(y int, m time.Month, d int) *time.Time { t := day(y, m, d); return &t }
	debt := func(direction domain.DebtDirection, amount, paid int64, currency domain.Currency, dueDate *time.Time) domain.Debt {
		return domain.Debt{ID: uuid.New(), Direction: direction, Amount: amount, Paid: paid, Currency: currency, DueDate: dueDate}
	}

	late := debt(domain.DebtPayable, 1_000_000, 200_000, domain.CurrencyIDR, due(2026, time.December, 10))
	soon := debt(domain.DebtReceivable, 500_000, 0, domain.CurrencyIDR, due(2026, time.December, 20))
	undated := debt(domain.DebtPayable, 300_000, 0, domain.CurrencyIDR, nil)
	dollars := debt(domain.DebtReceivable, 100, 0, domain.CurrencyUSD, due(2027, time.January, 5))
	settled := debt(domain.DebtPayable, 50, 50, domain.CurrencyIDR, due(2026, time.November, 1))

	overview := debtOverviewOf([]domain.Debt{soon, undated, settled, dollars, late}, domain.CurrencyIDR, today)

	assert.Equal(t, domain.DebtSide{Outstanding: 1_100_000, ActiveCount: 2, OverdueCount: 1}, overview.Payable)
	assert.Equal(t, domain.DebtSide{Outstanding: 500_000, ActiveCount: 1}, overview.Receivable)
	assert.Equal(t, int64(-600_000), overview.Net)
	assert.Equal(t, 1, overview.SettledCount)
	assert.Equal(t, 1, overview.UncountedDebts)

	ids := make([]uuid.UUID, 0, len(overview.Upcoming))
	for _, d := range overview.Upcoming {
		ids = append(ids, d.ID)
	}
	assert.Equal(t, []uuid.UUID{late.ID, soon.ID, dollars.ID}, ids, "dated and unpaid, most overdue first")
}

func TestNetWorthOf_withDebts(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 18, 5, 0, 0, 0, time.UTC)
	bank := domain.Wallet{ID: uuid.New(), CurrentBalance: 10_000_000, Currency: domain.CurrencyIDR, IncludeInTotal: true, CreatedAt: now}

	// Borrowed 4m in October into the bank, paid 1m back in December.
	loan := domain.Debt{
		ID: uuid.New(), Direction: domain.DebtPayable, Amount: 4_000_000, Paid: 1_000_000,
		Currency: domain.CurrencyIDR, OccurredAt: day(2026, time.October, 5),
	}
	// Lent 2m in November, nothing back yet.
	lent := domain.Debt{
		ID: uuid.New(), Direction: domain.DebtReceivable, Amount: 2_000_000,
		Currency: domain.CurrencyIDR, OccurredAt: day(2026, time.November, 3),
	}
	foreign := domain.Debt{ID: uuid.New(), Direction: domain.DebtPayable, Amount: 9, Currency: domain.CurrencyUSD}

	wallets := append([]domain.Wallet{bank}, debtsForNetWorth([]domain.Debt{loan, lent, foreign}, domain.CurrencyIDR)...)
	movements := []domain.WalletMovement{
		// The wallet side, as debt_wallet_movements reads it.
		{WalletID: bank.ID, MonthStart: day(2026, time.October, 1), Amount: 4_000_000},
		{WalletID: bank.ID, MonthStart: day(2026, time.November, 1), Amount: -2_000_000},
		{WalletID: bank.ID, MonthStart: day(2026, time.December, 1), Amount: -1_000_000},
		// The debts themselves, as the debt repository reads them.
		{WalletID: loan.ID, MonthStart: day(2026, time.October, 1), Amount: -4_000_000},
		{WalletID: loan.ID, MonthStart: day(2026, time.December, 1), Amount: 1_000_000},
		{WalletID: lent.ID, MonthStart: day(2026, time.November, 1), Amount: 2_000_000},
	}

	worth := netWorthOf(wallets, movements, domain.CurrencyIDR, now)

	assert.Zero(t, worth.UncountedWallets, "a foreign debt is left out, not counted as a wallet")
	assert.Equal(t, []domain.NetWorthPoint{
		{MonthStart: day(2026, time.October, 1), Assets: 13_000_000, Debts: -4_000_000, Net: 9_000_000},
		{MonthStart: day(2026, time.November, 1), Assets: 13_000_000, Debts: -4_000_000, Net: 9_000_000},
		{MonthStart: day(2026, time.December, 1), Assets: 12_000_000, Debts: -3_000_000, Net: 9_000_000},
	}, worth.Points, "borrowing, lending and repaying leave net worth where it was")
}

func TestDebtRemindersOf(t *testing.T) {
	t.Parallel()

	today := day(2026, time.December, 18)
	due := func(y int, m time.Month, d int) *time.Time { t := day(y, m, d); return &t }
	far := domain.Debt{ID: uuid.New(), Amount: 1, DueDate: due(2027, time.February, 1)}
	near := domain.Debt{ID: uuid.New(), Amount: 5, Paid: 2, Counterparty: "Budi", DueDate: due(2026, time.December, 25)}
	late := domain.Debt{ID: uuid.New(), Amount: 1, DueDate: due(2026, time.December, 1)}
	undated := domain.Debt{ID: uuid.New(), Amount: 1}

	reminders := debtRemindersOf([]domain.Debt{far, near, undated, late}, today)

	assert.Len(t, reminders, 2)
	assert.Equal(t, late.ID, reminders[0].DebtID)
	assert.Equal(t, -17, reminders[0].DaysLeft)
	assert.Equal(t, near.ID, reminders[1].DebtID)
	assert.Equal(t, int64(3), reminders[1].Outstanding)
	assert.Equal(t, 7, reminders[1].DaysLeft)
}
