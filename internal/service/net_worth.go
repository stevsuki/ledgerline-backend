package service

import (
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

// netWorthOf walks every counted wallet back from today: a month closed on the balance
// now, less whatever moved after it. The series opens where the records do.
func netWorthOf(
	wallets []domain.Wallet, movements []domain.WalletMovement, base domain.Currency, now time.Time,
) domain.NetWorth {
	worth := domain.NetWorth{Currency: base, Points: []domain.NetWorthPoint{}}

	thisMonth := monthOf(now)
	opening := thisMonth
	counted := make(map[uuid.UUID]int64, len(wallets))
	for _, wallet := range wallets {
		if !wallet.IncludeInTotal {
			continue
		}
		if wallet.Currency != base {
			worth.UncountedWallets++
			continue
		}
		counted[wallet.ID] = wallet.CurrentBalance
		opening = earlier(opening, monthOf(wallet.CreatedAt))
	}
	if len(counted) == 0 {
		return worth
	}

	moved := make(map[time.Time]map[uuid.UUID]int64)
	for _, movement := range movements {
		if _, ok := counted[movement.WalletID]; !ok {
			continue
		}
		month := dateOnly(movement.MonthStart)
		opening = earlier(opening, month)
		// Dated ahead: already in today's balance, so it belongs to the running month.
		if month.After(thisMonth) {
			month = thisMonth
		}
		if moved[month] == nil {
			moved[month] = make(map[uuid.UUID]int64)
		}
		moved[month][movement.WalletID] += movement.Amount
	}

	if oldest := thisMonth.AddDate(0, 1-domain.NetWorthMonths, 0); opening.Before(oldest) {
		opening = oldest
	}

	for month := thisMonth; !month.Before(opening); month = month.AddDate(0, -1, 0) {
		worth.Points = append(worth.Points, pointOf(month, counted))
		for id, amount := range moved[month] {
			counted[id] -= amount
		}
	}
	slices.Reverse(worth.Points)
	return worth
}

func pointOf(month time.Time, balances map[uuid.UUID]int64) domain.NetWorthPoint {
	point := domain.NetWorthPoint{MonthStart: month}
	for _, balance := range balances {
		if balance < 0 {
			point.Debts += balance
		} else {
			point.Assets += balance
		}
	}
	point.Net = point.Assets + point.Debts
	return point
}

func monthOf(t time.Time) time.Time {
	day := homeDay(t)
	return day.AddDate(0, 0, 1-day.Day())
}

func earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}
