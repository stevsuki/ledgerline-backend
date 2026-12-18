package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

func TestInsightMonthsOf(t *testing.T) {
	t.Parallel()

	spend := func(m time.Month, name string, spent int64) domain.MonthCategorySpend {
		return domain.MonthCategorySpend{
			MonthStart:    day(2026, m, 1),
			CategorySpend: domain.CategorySpend{Name: name, Spent: spent},
		}
	}

	months := insightMonthsOf([]domain.TransactionTrendPoint{
		{Start: day(2026, time.July, 1), MoneyIn: 10, MoneyOut: -5},
		{Start: day(2026, time.August, 1)},
	}, []domain.MonthCategorySpend{
		spend(time.July, "Food", 3),
		spend(time.July, "Transport", 2),
	})

	require.Len(t, months, 2)
	assert.Len(t, months[0].ByCategory, 2)
	assert.Equal(t, int64(10), months[0].MoneyIn)
	assert.NotNil(t, months[1].ByCategory)
	assert.Empty(t, months[1].ByCategory)
}

func TestUpcomingBillsOf(t *testing.T) {
	t.Parallel()

	today := day(2026, time.August, 27)
	item := func(name string, due time.Time) domain.Recurring {
		return domain.Recurring{Name: name, Amount: 100, Currency: domain.DefaultBaseCurrency, NextDueDate: due}
	}
	dollars := item("dollars", day(2026, time.August, 30))
	dollars.Currency = domain.CurrencyUSD
	paused := item("paused", day(2026, time.August, 30))
	paused.IsPaused = true

	upcoming := upcomingBillsOf([]domain.Recurring{
		item("overdue", day(2026, time.August, 26)),
		item("today", today),
		item("edge", today.AddDate(0, 0, domain.InsightUpcomingDays)),
		item("later", today.AddDate(0, 0, domain.InsightUpcomingDays+1)),
		dollars,
		paused,
	}, domain.DefaultBaseCurrency, today)

	assert.Equal(t, int64(200), upcoming.Total)
	require.Len(t, upcoming.Items, 2)
	assert.Equal(t, "today", upcoming.Items[0].Name)
	assert.Equal(t, 1, upcoming.Uncounted)
}
