package service

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

const hoursPerDay = 24

// ReminderService reads what the other services already know; it stores nothing.
type ReminderService struct {
	recurringService domain.RecurringService
	budgetService    domain.BudgetService
	goalService      domain.GoalService
	debtService      domain.DebtService
}

func NewReminderService(
	recurringService domain.RecurringService,
	budgetService domain.BudgetService,
	goalService domain.GoalService,
	debtService domain.DebtService,
) domain.ReminderService {
	return &ReminderService{
		recurringService: recurringService,
		budgetService:    budgetService,
		goalService:      goalService,
		debtService:      debtService,
	}
}

func (s *ReminderService) Reminders(ctx context.Context, userID uuid.UUID, today time.Time) (domain.Reminders, error) {
	recurring, err := s.recurringService.List(ctx, userID)
	if err != nil {
		return domain.Reminders{}, err
	}
	budgets, err := s.budgetService.Overview(ctx, userID)
	if err != nil {
		return domain.Reminders{}, err
	}
	goals, err := s.goalService.List(ctx, userID, today)
	if err != nil {
		return domain.Reminders{}, err
	}
	debts, err := s.debtService.List(ctx, userID, domain.DebtFilter{Status: domain.DebtFilterActive})
	if err != nil {
		return domain.Reminders{}, err
	}

	return domain.Reminders{
		HorizonDays:    domain.ReminderHorizonDays,
		BudgetDaysLeft: budgets.DaysLeft,
		BudgetCurrency: budgets.Currency,
		Bills:          billRemindersOf(recurring, today),
		BudgetAlerts:   budgets.NeedAttention,
		Goals:          goalRemindersOf(goals, today),
		Debts:          debtRemindersOf(debts, today),
	}, nil
}

// debtRemindersOf: unpaid debts due inside the horizon, overdue ones included, soonest first.
func debtRemindersOf(debts []domain.Debt, today time.Time) []domain.DebtReminder {
	today = dateOnly(today)
	until := today.AddDate(0, 0, domain.ReminderHorizonDays)

	reminders := make([]domain.DebtReminder, 0, len(debts))
	for _, debt := range debts {
		if debt.DueDate == nil || debt.Outstanding() == 0 {
			continue
		}
		due := dateOnly(*debt.DueDate)
		if due.After(until) {
			continue
		}
		reminders = append(reminders, domain.DebtReminder{
			DebtID:       debt.ID,
			Direction:    debt.Direction,
			Counterparty: debt.Counterparty,
			Outstanding:  debt.Outstanding(),
			Currency:     debt.Currency,
			DueDate:      due,
			DaysLeft:     int(due.Sub(today).Hours() / hoursPerDay),
		})
	}
	slices.SortStableFunc(reminders, func(a, b domain.DebtReminder) int {
		return a.DueDate.Compare(b.DueDate)
	})
	return reminders
}

// billRemindersOf: active items due inside the horizon, overdue ones included, soonest first.
func billRemindersOf(items []domain.Recurring, today time.Time) []domain.BillReminder {
	today = dateOnly(today)
	until := today.AddDate(0, 0, domain.ReminderHorizonDays)

	bills := make([]domain.BillReminder, 0, len(items))
	for _, item := range items {
		due := dateOnly(item.NextDueDate)
		if item.IsPaused || due.After(until) {
			continue
		}
		bills = append(bills, domain.BillReminder{
			RecurringID:  item.ID,
			Name:         item.Name,
			WalletName:   item.WalletName,
			CategoryName: item.CategoryName,
			Icon:         item.Icon,
			Amount:       item.Amount,
			Currency:     item.Currency,
			Frequency:    item.Frequency,
			DueDate:      due,
			DaysLeft:     int(due.Sub(today).Hours() / hoursPerDay),
			AutoRecord:   item.AutoRecord,
		})
	}
	return bills
}

// goalRemindersOf: a goal is only news once it is reached or slipping.
func goalRemindersOf(goals []domain.Goal, today time.Time) []domain.GoalReminder {
	reminders := make([]domain.GoalReminder, 0, len(goals))
	for _, goal := range goals {
		progress := goal.Progress(today)
		switch progress.Status {
		case domain.GoalAchieved, domain.GoalBehind, domain.GoalOverdue:
		default:
			continue
		}
		reminders = append(reminders, domain.GoalReminder{
			GoalID:       goal.ID,
			Name:         goal.Name,
			Icon:         goal.Icon,
			Status:       progress.Status,
			Percent:      progress.Percent,
			Saved:        goal.Saved,
			TargetAmount: goal.TargetAmount,
			Currency:     goal.Currency,
			MonthsBehind: progress.MonthsBehind,
			TargetDate:   goal.TargetDate,
		})
	}
	return reminders
}
