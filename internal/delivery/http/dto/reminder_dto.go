package dto

import (
	"github.com/google/uuid"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type BillReminderResponseDTO struct {
	RecurringID  uuid.UUID `json:"recurring_id" example:"b0000000-0000-0000-0000-000000000002"`
	Name         string    `json:"name" example:"Biznet Home"`
	WalletName   string    `json:"wallet_name" example:"BCA Payroll"`
	CategoryName string    `json:"category_name" example:"Utilities"`
	Icon         string    `json:"icon" example:"wifi"`
	Amount       int64     `json:"amount" example:"425000"`
	Currency     string    `json:"currency" example:"IDR" enum:"IDR,USD,SGD"`
	Frequency    string    `json:"frequency" example:"monthly" enum:"weekly,monthly,quarterly,annual"`
	DueDate      string    `json:"due_date" example:"2026-09-01"`
	DaysLeft     int       `json:"days_left" example:"5"`
	AutoRecord   bool      `json:"auto_record" example:"true"`
}

type BudgetAlertResponseDTO struct {
	BudgetID              uuid.UUID `json:"budget_id" example:"b0000000-0000-0000-0000-000000000002"`
	CategoryID            uuid.UUID `json:"category_id" example:"b0000000-0000-0000-0000-000000000002"`
	CategoryName          string    `json:"category_name" example:"Subscription"`
	Icon                  string    `json:"icon" example:"monitor"`
	Color                 string    `json:"color" example:"c4"`
	MonthlyLimit          int64     `json:"monthly_limit" example:"1000000"`
	CarriedOver           int64     `json:"carried_over" example:"0"`
	Spent                 int64     `json:"spent" example:"1180000"`
	Remaining             int64     `json:"remaining" example:"-180000"`
	UsedPercent           int       `json:"used_percent" example:"118"`
	AlertThresholdPercent int       `json:"alert_threshold_percent" example:"80"`
	IsFixed               bool      `json:"is_fixed" example:"false"`
	IsOver                bool      `json:"is_over" example:"true"`
}

type GoalReminderResponseDTO struct {
	GoalID       uuid.UUID `json:"goal_id" example:"b0000000-0000-0000-0000-000000000002"`
	Name         string    `json:"name" example:"New laptop"`
	Icon         string    `json:"icon" example:"monitor"`
	Status       string    `json:"status" example:"behind" enum:"achieved,behind,overdue"`
	Percent      int       `json:"percent" example:"39"`
	Saved        int64     `json:"saved" example:"12400000"`
	TargetAmount int64     `json:"target_amount" example:"32000000"`
	Currency     string    `json:"currency" example:"IDR" enum:"IDR,USD,SGD"`
	MonthsBehind int       `json:"months_behind" example:"2"`
	TargetDate   *string   `json:"target_date" example:"2027-03-01"`
}

type DebtReminderResponseDTO struct {
	DebtID       uuid.UUID `json:"debt_id" example:"b0000000-0000-0000-0000-000000000002"`
	Direction    string    `json:"direction" example:"payable" enum:"payable,receivable"`
	Counterparty string    `json:"counterparty" example:"Budi"`
	Outstanding  int64     `json:"outstanding" example:"1500000"`
	Currency     string    `json:"currency" example:"IDR" enum:"IDR,USD,SGD"`
	DueDate      string    `json:"due_date" example:"2027-01-31"`
	DaysLeft     int       `json:"days_left" example:"3"`
}

type RemindersResponseDTO struct {
	HorizonDays    int                       `json:"horizon_days" example:"30"`
	BudgetDaysLeft int                       `json:"budget_days_left" example:"4"`
	BudgetCurrency string                    `json:"budget_currency" example:"IDR"`
	Bills          []BillReminderResponseDTO `json:"bills"`
	BudgetAlerts   []BudgetAlertResponseDTO  `json:"budget_alerts"`
	Goals          []GoalReminderResponseDTO `json:"goals"`
	Debts          []DebtReminderResponseDTO `json:"debts"`
}

func NewRemindersResponseDTO(r domain.Reminders) RemindersResponseDTO {
	bills := make([]BillReminderResponseDTO, 0, len(r.Bills))
	for _, bill := range r.Bills {
		bills = append(bills, BillReminderResponseDTO{
			RecurringID:  bill.RecurringID,
			Name:         bill.Name,
			WalletName:   bill.WalletName,
			CategoryName: bill.CategoryName,
			Icon:         bill.Icon,
			Amount:       bill.Amount,
			Currency:     string(bill.Currency),
			Frequency:    string(bill.Frequency),
			DueDate:      bill.DueDate.Format(dateLayout),
			DaysLeft:     bill.DaysLeft,
			AutoRecord:   bill.AutoRecord,
		})
	}

	alerts := make([]BudgetAlertResponseDTO, 0, len(r.BudgetAlerts))
	for _, alert := range r.BudgetAlerts {
		alerts = append(alerts, BudgetAlertResponseDTO{
			BudgetID:              alert.BudgetID,
			CategoryID:            alert.CategoryID,
			CategoryName:          alert.CategoryName,
			Icon:                  alert.Icon,
			Color:                 alert.Color,
			MonthlyLimit:          alert.MonthlyLimit,
			CarriedOver:           alert.CarriedOver,
			Spent:                 alert.Spent,
			Remaining:             alert.Remaining,
			UsedPercent:           alert.UsedPercent,
			AlertThresholdPercent: alert.AlertThresholdPercent,
			IsFixed:               alert.IsFixed,
			IsOver:                alert.IsOver,
		})
	}

	goals := make([]GoalReminderResponseDTO, 0, len(r.Goals))
	for _, goal := range r.Goals {
		goals = append(goals, GoalReminderResponseDTO{
			GoalID:       goal.GoalID,
			Name:         goal.Name,
			Icon:         goal.Icon,
			Status:       string(goal.Status),
			Percent:      goal.Percent,
			Saved:        goal.Saved,
			TargetAmount: goal.TargetAmount,
			Currency:     string(goal.Currency),
			MonthsBehind: goal.MonthsBehind,
			TargetDate:   formatOptionalDate(goal.TargetDate),
		})
	}

	debts := make([]DebtReminderResponseDTO, 0, len(r.Debts))
	for _, debt := range r.Debts {
		debts = append(debts, DebtReminderResponseDTO{
			DebtID:       debt.DebtID,
			Direction:    string(debt.Direction),
			Counterparty: debt.Counterparty,
			Outstanding:  debt.Outstanding,
			Currency:     string(debt.Currency),
			DueDate:      debt.DueDate.Format(dateLayout),
			DaysLeft:     debt.DaysLeft,
		})
	}

	return RemindersResponseDTO{
		HorizonDays:    r.HorizonDays,
		BudgetDaysLeft: r.BudgetDaysLeft,
		BudgetCurrency: string(r.BudgetCurrency),
		Bills:          bills,
		BudgetAlerts:   alerts,
		Goals:          goals,
		Debts:          debts,
	}
}
