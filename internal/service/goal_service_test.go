package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

func TestGoalPaceWindow(t *testing.T) {
	t.Parallel()

	today := day(2026, time.August, 27)
	cases := []struct {
		name       string
		createdAt  time.Time
		wantFrom   time.Time
		wantMonths int
	}{
		{"made this month has no complete month", day(2026, time.August, 2), day(2026, time.September, 1), 0},
		{"made last month has none either", day(2026, time.July, 31), day(2026, time.August, 1), 0},
		{"one complete month", day(2026, time.June, 10), day(2026, time.July, 1), 1},
		{"capped at the pace window", day(2025, time.January, 5), day(2026, time.May, 1), domain.GoalPaceMonths},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			from, until, months := domain.GoalPaceWindow(tc.createdAt, today)
			assert.Equal(t, tc.wantFrom, from)
			assert.Equal(t, day(2026, time.August, 1), until)
			assert.Equal(t, tc.wantMonths, months)
		})
	}
}

func TestGoalProgress(t *testing.T) {
	t.Parallel()

	today := day(2026, time.August, 27)
	longAgo := day(2025, time.January, 1)
	target := func(d time.Time) *time.Time { return &d }
	month := func(y int, m time.Month) *time.Time { d := day(y, m, 1); return &d }

	cases := []struct {
		name string
		goal domain.Goal
		want domain.GoalProgress
	}{
		{
			name: "achieved caps at 100",
			goal: domain.Goal{TargetAmount: 1_000, Saved: 1_200, CreatedAt: longAgo},
			want: domain.GoalProgress{Remaining: 0, Percent: 100, Status: domain.GoalAchieved},
		},
		{
			name: "one short never reads 100",
			goal: domain.Goal{TargetAmount: 1_000, Saved: 999, CreatedAt: day(2026, time.August, 1)},
			want: domain.GoalProgress{Remaining: 1, Percent: 99, Status: domain.GoalNoPace},
		},
		{
			name: "behind its date",
			goal: domain.Goal{
				TargetAmount: 10_000, Saved: 4_000, PaceSaved: 3_000, CreatedAt: longAgo,
				TargetDate: target(day(2026, time.December, 15)),
			},
			want: domain.GoalProgress{
				Remaining: 6_000, Percent: 40, MonthlyPace: 1_000, RequiredMonthly: 1_500,
				ProjectedMonth: month(2027, time.February), MonthsBehind: 2, Status: domain.GoalBehind,
			},
		},
		{
			name: "pace reaches the target month",
			goal: domain.Goal{
				TargetAmount: 10_000, Saved: 4_000, PaceSaved: 6_000, CreatedAt: longAgo,
				TargetDate: target(day(2026, time.November, 30)),
			},
			want: domain.GoalProgress{
				Remaining: 6_000, Percent: 40, MonthlyPace: 2_000, RequiredMonthly: 2_000,
				ProjectedMonth: month(2026, time.November), Status: domain.GoalOnTrack,
			},
		},
		{
			name: "no date, saving",
			goal: domain.Goal{TargetAmount: 10_000, Saved: 5_000, PaceSaved: 1_500, CreatedAt: longAgo},
			want: domain.GoalProgress{
				Remaining: 5_000, Percent: 50, MonthlyPace: 500,
				ProjectedMonth: month(2027, time.June), Status: domain.GoalInProgress,
			},
		},
		{
			name: "withdrawals are not a pace",
			goal: domain.Goal{
				TargetAmount: 10_000, Saved: 5_000, PaceSaved: -300, CreatedAt: longAgo,
				TargetDate: target(day(2027, time.January, 1)),
			},
			want: domain.GoalProgress{
				Remaining: 5_000, Percent: 50, RequiredMonthly: 1_000, Status: domain.GoalNoPace,
			},
		},
		{
			name: "past its date",
			goal: domain.Goal{
				TargetAmount: 10_000, Saved: 5_000, CreatedAt: longAgo,
				TargetDate: target(day(2026, time.August, 26)),
			},
			want: domain.GoalProgress{Remaining: 5_000, Percent: 50, Status: domain.GoalOverdue},
		},
		{
			name: "due this month still needs the whole remainder this month",
			goal: domain.Goal{
				TargetAmount: 10_000, Saved: 9_000, CreatedAt: longAgo,
				TargetDate: target(day(2026, time.August, 31)),
			},
			want: domain.GoalProgress{
				Remaining: 1_000, Percent: 90, RequiredMonthly: 1_000, Status: domain.GoalNoPace,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, tc.goal.Progress(today))
		})
	}
}

func TestSavingsStreakOf(t *testing.T) {
	t.Parallel()

	point := func(m time.Month, in, out int64) domain.TransactionTrendPoint {
		return domain.TransactionTrendPoint{Start: day(2026, m, 1), MoneyIn: in, MoneyOut: out}
	}

	cases := []struct {
		name       string
		points     []domain.TransactionTrendPoint
		wantLength int
		wantStates []domain.SavingsMonthState
	}{
		{
			name: "an unfinished month does not break the run",
			points: []domain.TransactionTrendPoint{
				point(time.May, 1_000, -900),
				point(time.June, 1_000, -700),
				point(time.July, 1_000, -500),
				point(time.August, 0, -300),
			},
			wantLength: 2,
			wantStates: []domain.SavingsMonthState{
				domain.SavingsMonthMissed, domain.SavingsMonthKept,
				domain.SavingsMonthKept, domain.SavingsMonthInProgress,
			},
		},
		{
			name: "the current month joins once it qualifies",
			points: []domain.TransactionTrendPoint{
				point(time.July, 1_000, -100),
				point(time.August, 1_000, -100),
			},
			wantLength: 2,
			wantStates: []domain.SavingsMonthState{domain.SavingsMonthKept, domain.SavingsMonthKept},
		},
		{
			name: "a month with no income ends the run",
			points: []domain.TransactionTrendPoint{
				point(time.June, 1_000, -100),
				point(time.July, 0, 0),
				point(time.August, 1_000, -100),
			},
			wantLength: 1,
			wantStates: []domain.SavingsMonthState{
				domain.SavingsMonthKept, domain.SavingsMonthNoIncome, domain.SavingsMonthKept,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			streak := savingsStreakOf(tc.points)
			assert.Equal(t, domain.SavingsStreakPercent, streak.Percent)
			assert.Equal(t, tc.wantLength, streak.Length)
			require.Len(t, streak.Months, len(tc.wantStates))
			for i, want := range tc.wantStates {
				assert.Equal(t, want, streak.Months[i].State, "month %d", i)
			}
		})
	}
}

func TestGoalOverviewOf(t *testing.T) {
	t.Parallel()

	overview := goalOverviewOf([]domain.Goal{
		{TargetAmount: 1_000, Saved: 400, Currency: domain.CurrencyIDR},
		{TargetAmount: 500, Saved: 500, Currency: domain.CurrencyIDR},
		{TargetAmount: 9_000, Saved: 100, Currency: domain.CurrencyUSD},
	}, domain.DefaultBaseCurrency)

	assert.Equal(t, int64(900), overview.TotalSaved)
	assert.Equal(t, int64(1_500), overview.TotalTarget)
	assert.Equal(t, 2, overview.ActiveCount)
	assert.Equal(t, 1, overview.AchievedCount)
	assert.Equal(t, 1, overview.UncountedGoals)
}
