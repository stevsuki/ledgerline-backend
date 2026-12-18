package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type InsightService struct {
	transactionRepo domain.TransactionRepository
	recurringRepo   domain.RecurringRepository
	currencies      domain.BaseCurrencyReader
}

func NewInsightService(
	transactionRepo domain.TransactionRepository,
	recurringRepo domain.RecurringRepository,
	currencies domain.BaseCurrencyReader,
) domain.InsightService {
	return &InsightService{transactionRepo: transactionRepo, recurringRepo: recurringRepo, currencies: currencies}
}

// Insights: six months by category, the twelve-month streak, and what the schedule takes soon.
func (s *InsightService) Insights(ctx context.Context, userID uuid.UUID, today time.Time) (domain.Insights, error) {
	streakMonths := streakBuckets(today)
	streakWindow := domain.TimeRange{
		From: streakMonths[0],
		To:   streakMonths[len(streakMonths)-1].AddDate(0, 1, 0),
	}
	points, err := s.transactionRepo.Trend(ctx, userID, streakWindow, domain.TrendBucketMonth)
	if err != nil {
		return domain.Insights{}, err
	}
	totals := fillTrend(streakMonths, domain.TrendBucketMonth, points)

	compared := totals[len(totals)-domain.InsightMonths:]
	categoryWindow := domain.TimeRange{From: compared[0].Start, To: streakWindow.To}
	spend, err := s.transactionRepo.MonthlyCategorySpend(ctx, userID, categoryWindow)
	if err != nil {
		return domain.Insights{}, err
	}

	recurring, err := s.recurringRepo.List(ctx, userID)
	if err != nil {
		return domain.Insights{}, err
	}

	base, err := s.currencies.BaseCurrency(ctx, userID)
	if err != nil {
		return domain.Insights{}, err
	}

	return domain.Insights{
		BaseCurrency: base,
		Months:       insightMonthsOf(compared, spend),
		Streak:       savingsStreakOf(totals),
		Upcoming:     upcomingBillsOf(recurring, base, today),
	}, nil
}

// insightMonthsOf: each month's totals beside the categories spent in it, matched by month.
func insightMonthsOf(totals []domain.TransactionTrendPoint, spend []domain.MonthCategorySpend) []domain.InsightMonth {
	months := make([]domain.InsightMonth, 0, len(totals))
	for _, total := range totals {
		end := total.Start.AddDate(0, 1, 0)
		month := domain.InsightMonth{
			Start:      total.Start,
			MoneyIn:    total.MoneyIn,
			MoneyOut:   total.MoneyOut,
			ByCategory: []domain.CategorySpend{},
		}
		for _, row := range spend {
			if !row.MonthStart.Before(total.Start) && row.MonthStart.Before(end) {
				month.ByCategory = append(month.ByCategory, row.CategorySpend)
			}
		}
		months = append(months, month)
	}
	return months
}

// upcomingBillsOf: active items due from today through the window, overdue ones left to reminders.
func upcomingBillsOf(items []domain.Recurring, base domain.Currency, today time.Time) domain.UpcomingBills {
	today = dateOnly(today)
	until := today.AddDate(0, 0, domain.InsightUpcomingDays)
	upcoming := domain.UpcomingBills{Days: domain.InsightUpcomingDays, Items: []domain.UpcomingBill{}}

	for _, item := range items {
		due := dateOnly(item.NextDueDate)
		if item.IsPaused || due.Before(today) || due.After(until) {
			continue
		}
		if item.Currency != base {
			upcoming.Uncounted++
			continue
		}
		upcoming.Total += item.Amount
		upcoming.Items = append(upcoming.Items, domain.UpcomingBill{
			Name: item.Name, Amount: item.Amount, DueDate: due,
		})
	}
	return upcoming
}
