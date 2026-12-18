package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

func TestBillRemindersOf(t *testing.T) {
	t.Parallel()

	today := day(2026, time.August, 27)
	item := func(name string, due time.Time, paused bool) domain.Recurring {
		return domain.Recurring{Name: name, Amount: 1, Currency: domain.DefaultBaseCurrency, NextDueDate: due, IsPaused: paused}
	}

	bills := billRemindersOf([]domain.Recurring{
		item("overdue", day(2026, time.August, 20), false),
		item("today", today, false),
		item("edge", today.AddDate(0, 0, domain.ReminderHorizonDays), false),
		item("too far", today.AddDate(0, 0, domain.ReminderHorizonDays+1), false),
		item("paused", day(2026, time.August, 28), true),
	}, today.Add(15*time.Hour))

	require.Len(t, bills, 3)
	assert.Equal(t, "overdue", bills[0].Name)
	assert.Equal(t, -7, bills[0].DaysLeft)
	assert.Equal(t, 0, bills[1].DaysLeft)
	assert.Equal(t, domain.ReminderHorizonDays, bills[2].DaysLeft)
}

func TestGoalRemindersOf(t *testing.T) {
	t.Parallel()

	today := day(2026, time.August, 27)
	longAgo := day(2025, time.January, 1)
	past := day(2026, time.July, 1)

	reminders := goalRemindersOf([]domain.Goal{
		{Name: "reached", TargetAmount: 100, Saved: 100, CreatedAt: longAgo},
		{Name: "overdue", TargetAmount: 100, Saved: 10, CreatedAt: longAgo, TargetDate: &past},
		{Name: "quiet", TargetAmount: 100, Saved: 10, CreatedAt: longAgo},
	}, today)

	require.Len(t, reminders, 2)
	assert.Equal(t, domain.GoalAchieved, reminders[0].Status)
	assert.Equal(t, domain.GoalOverdue, reminders[1].Status)
}
