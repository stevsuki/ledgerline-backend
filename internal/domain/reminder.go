package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// ReminderHorizonDays: how far ahead a scheduled payment is worth mentioning.
const ReminderHorizonDays = 30

// BillReminder: a scheduled payment due inside the horizon, or already past due.
type BillReminder struct {
	RecurringID  uuid.UUID
	Name         string
	WalletName   string
	CategoryName string
	Icon         string
	Amount       int64
	Currency     Currency
	Frequency    RecurringFrequency
	DueDate      time.Time
	DaysLeft     int // negative when overdue
	AutoRecord   bool
}

// GoalReminder: a goal that has been reached, or has fallen behind its date.
type GoalReminder struct {
	GoalID       uuid.UUID
	Name         string
	Icon         string
	Status       GoalStatus
	Percent      int
	Saved        int64
	TargetAmount int64
	Currency     Currency
	MonthsBehind int
	TargetDate   *time.Time
}

// DebtReminder: an unpaid debt due inside the horizon, or already past due.
type DebtReminder struct {
	DebtID       uuid.UUID
	Direction    DebtDirection
	Counterparty string
	Outstanding  int64
	Currency     Currency
	DueDate      time.Time
	DaysLeft     int // negative when overdue
}

// Reminders: everything worth telling the account about today. Nothing is stored:
// each list is read from the schedule, the budgets and the goals as they stand.
type Reminders struct {
	HorizonDays    int
	BudgetDaysLeft int
	BudgetCurrency Currency
	Bills          []BillReminder
	BudgetAlerts   []BudgetAttention
	Goals          []GoalReminder
	Debts          []DebtReminder
}

type ReminderService interface {
	Reminders(ctx context.Context, userID uuid.UUID, today time.Time) (Reminders, error)
}
