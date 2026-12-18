package dto

import "github.com/stevensuki/ledgerline-backend/internal/domain"

type InsightMonthResponseDTO struct {
	Start      string                     `json:"start" example:"2026-08-01"`
	MoneyIn    int64                      `json:"money_in" example:"18400000"`
	MoneyOut   int64                      `json:"money_out" example:"-6958000"`
	ByCategory []CategorySpendResponseDTO `json:"by_category"`
}

type UpcomingBillResponseDTO struct {
	Name    string `json:"name" example:"Biznet Home"`
	Amount  int64  `json:"amount" example:"425000"`
	DueDate string `json:"due_date" example:"2026-09-01"`
}

type UpcomingBillsResponseDTO struct {
	Days      int                       `json:"days" example:"14"`
	Total     int64                     `json:"total" example:"5345000"`
	Items     []UpcomingBillResponseDTO `json:"items"`
	Uncounted int                       `json:"uncounted" example:"0"`
}

type InsightsResponseDTO struct {
	BaseCurrency string                    `json:"base_currency" example:"IDR"`
	Months       []InsightMonthResponseDTO `json:"months"`
	Streak       SavingsStreakResponseDTO  `json:"streak"`
	Upcoming     UpcomingBillsResponseDTO  `json:"upcoming"`
}

func newSavingsStreakResponseDTO(streak domain.SavingsStreak) SavingsStreakResponseDTO {
	months := make([]SavingsMonthResponseDTO, 0, len(streak.Months))
	for _, month := range streak.Months {
		months = append(months, SavingsMonthResponseDTO{
			Start:    month.Start.Format(dateLayout),
			MoneyIn:  month.MoneyIn,
			MoneyOut: month.MoneyOut,
			State:    string(month.State),
		})
	}
	return SavingsStreakResponseDTO{Percent: streak.Percent, Length: streak.Length, Months: months}
}

func NewInsightsResponseDTO(insights domain.Insights) InsightsResponseDTO {
	months := make([]InsightMonthResponseDTO, 0, len(insights.Months))
	for _, month := range insights.Months {
		months = append(months, InsightMonthResponseDTO{
			Start:    month.Start.Format(dateLayout),
			MoneyIn:  month.MoneyIn,
			MoneyOut: month.MoneyOut,
			ByCategory: newTransactionPeriodResponseDTO(domain.TransactionPeriodTotals{
				ByCategory: month.ByCategory,
			}).ByCategory,
		})
	}

	items := make([]UpcomingBillResponseDTO, 0, len(insights.Upcoming.Items))
	for _, item := range insights.Upcoming.Items {
		items = append(items, UpcomingBillResponseDTO{
			Name:    item.Name,
			Amount:  item.Amount,
			DueDate: item.DueDate.Format(dateLayout),
		})
	}

	return InsightsResponseDTO{
		BaseCurrency: string(insights.BaseCurrency),
		Months:       months,
		Streak:       newSavingsStreakResponseDTO(insights.Streak),
		Upcoming: UpcomingBillsResponseDTO{
			Days:      insights.Upcoming.Days,
			Total:     insights.Upcoming.Total,
			Items:     items,
			Uncounted: insights.Upcoming.Uncounted,
		},
	}
}
