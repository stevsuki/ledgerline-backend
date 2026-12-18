package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

const (
	// InsightMonths: how many months the comparison covers, the current one included.
	InsightMonths = TrendMonths

	// InsightUpcomingDays: how far ahead the cash-flow insight looks at the schedule.
	InsightUpcomingDays = 14
)

// MonthCategorySpend: one category's expense inside one month, stated positive.
type MonthCategorySpend struct {
	MonthStart time.Time
	CategorySpend
}

// InsightMonth: one month of the comparison, base currency only; MoneyOut stays negative.
type InsightMonth struct {
	Start      time.Time
	MoneyIn    int64
	MoneyOut   int64
	ByCategory []CategorySpend
}

// UpcomingBill: a scheduled payment inside the cash-flow window.
type UpcomingBill struct {
	Name    string
	Amount  int64
	DueDate time.Time
}

// UpcomingBills: the base-currency schedule inside the window, and how much was left out.
type UpcomingBills struct {
	Days      int
	Total     int64
	Items     []UpcomingBill
	Uncounted int
}

// Insights: the figures the insights screen phrases; nothing here is worded.
type Insights struct {
	BaseCurrency Currency
	Months       []InsightMonth
	Streak       SavingsStreak
	Upcoming     UpcomingBills
}

type InsightService interface {
	Insights(ctx context.Context, userID uuid.UUID, today time.Time) (Insights, error)
}
