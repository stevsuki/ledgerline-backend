package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

const (
	// GoalPaceMonths: how many complete months the saving pace is averaged over.
	GoalPaceMonths = 3

	// SavingsStreakMonths: how many months the savings streak looks back over, the current one included.
	SavingsStreakMonths = 12

	// SavingsStreakPercent: the share of a month's income that has to stay for the month to count.
	SavingsStreakPercent = 30

	percentWhole = 100
)

// GoalStatus: where a goal stands against its target and its target date.
type GoalStatus string

const (
	GoalAchieved   GoalStatus = "achieved"
	GoalOnTrack    GoalStatus = "on_track"
	GoalBehind     GoalStatus = "behind"
	GoalOverdue    GoalStatus = "overdue"
	GoalInProgress GoalStatus = "in_progress" // saving, with no date to be early or late for
	GoalNoPace     GoalStatus = "no_pace"     // no complete month of saving to project from
)

// Goal: a target somebody is saving toward; what is saved is summed from its contributions.
type Goal struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	WalletID     uuid.UUID
	WalletName   string
	Name         string
	Icon         string
	TargetAmount int64
	Currency     Currency
	TargetDate   *time.Time
	// Saved: every contribution, withdrawals included.
	Saved int64
	// PaceSaved: what was put in over the pace window, which starts after the creation month.
	PaceSaved int64
	CreatedAt time.Time
	CreatedBy *uuid.UUID
	UpdatedAt time.Time
	UpdatedBy *uuid.UUID
	DeletedBy *uuid.UUID
}

// GoalProgress: the figures a goal card states, measured against one day.
type GoalProgress struct {
	Remaining       int64
	Percent         int
	MonthlyPace     int64
	RequiredMonthly int64
	ProjectedMonth  *time.Time
	MonthsBehind    int
	Status          GoalStatus
}

// GoalContribution: money set aside for a goal, or taken back out of it when negative.
type GoalContribution struct {
	ID            uuid.UUID
	GoalID        uuid.UUID
	UserID        uuid.UUID
	Amount        int64
	ContributedOn time.Time
	Note          string
	CreatedAt     time.Time
	CreatedBy     *uuid.UUID
}

// MonthStart: the first day of the month a day falls in, at midnight UTC.
func MonthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// monthsBetween: whole calendar months from one month to another, negative when to is earlier.
func monthsBetween(from, to time.Time) int {
	return (to.Year()-from.Year())*monthsPerYear + int(to.Month()) - int(from.Month())
}

// GoalPaceWindow: the complete months a goal's pace is read from, ending before today's month.
// The month a goal was created in is never part of it, so an opening balance is not a pace.
func GoalPaceWindow(createdAt, today time.Time) (from, until time.Time, months int) {
	until = MonthStart(today)
	from = until.AddDate(0, -GoalPaceMonths, 0)

	firstFull := MonthStart(createdAt.UTC()).AddDate(0, 1, 0)
	if firstFull.After(from) {
		from = firstFull
	}
	return from, until, max(0, monthsBetween(from, until))
}

func ceilDiv(a, b int64) int64 {
	return (a + b - 1) / b
}

// Progress: where the goal stands on today.
func (g Goal) Progress(today time.Time) GoalProgress {
	p := GoalProgress{Remaining: max(0, g.TargetAmount-g.Saved)}

	if g.TargetAmount > 0 {
		// Floored, so a goal one rupiah short never reads 100%.
		p.Percent = int(min(percentWhole, max(0, g.Saved)*percentWhole/g.TargetAmount))
	}

	_, _, paceMonths := GoalPaceWindow(g.CreatedAt, today)
	if paceMonths > 0 && g.PaceSaved > 0 {
		p.MonthlyPace = g.PaceSaved / int64(paceMonths)
	}

	if p.Remaining == 0 {
		p.Status = GoalAchieved
		return p
	}

	thisMonth := MonthStart(today)
	if p.MonthlyPace > 0 {
		projected := thisMonth.AddDate(0, int(ceilDiv(p.Remaining, p.MonthlyPace)), 0)
		p.ProjectedMonth = &projected
	}

	if g.TargetDate == nil {
		p.Status = GoalInProgress
		if p.MonthlyPace == 0 {
			p.Status = GoalNoPace
		}
		return p
	}

	if g.TargetDate.Before(dayOf(today)) {
		p.Status = GoalOverdue
		return p
	}

	// Saving months run from next month up to and including the target month,
	// the same count the projection walks forward by.
	monthsLeft := max(1, monthsBetween(thisMonth, MonthStart(*g.TargetDate)))
	p.RequiredMonthly = ceilDiv(p.Remaining, int64(monthsLeft))

	switch {
	case p.ProjectedMonth == nil:
		p.Status = GoalNoPace
	case p.ProjectedMonth.After(MonthStart(*g.TargetDate)):
		p.Status = GoalBehind
		p.MonthsBehind = monthsBetween(MonthStart(*g.TargetDate), *p.ProjectedMonth)
	default:
		p.Status = GoalOnTrack
	}
	return p
}

func dayOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// SavingsMonthState: how one month of the savings streak reads.
type SavingsMonthState string

const (
	SavingsMonthKept       SavingsMonthState = "kept"        // kept at least the streak share of its income
	SavingsMonthMissed     SavingsMonthState = "missed"      // had income and kept less
	SavingsMonthNoIncome   SavingsMonthState = "no_income"   // nothing came in, so nothing to keep a share of
	SavingsMonthInProgress SavingsMonthState = "in_progress" // the current month, not there yet
)

type SavingsMonth struct {
	Start    time.Time
	MoneyIn  int64
	MoneyOut int64
	State    SavingsMonthState
}

// SavingsStreak: the months the streak is read from and how many in a row were kept.
type SavingsStreak struct {
	Percent int
	Length  int
	Months  []SavingsMonth
}

// GoalOverview: the totals above the cards, base currency only, and the streak.
type GoalOverview struct {
	Currency       Currency
	TotalSaved     int64
	TotalTarget    int64
	ActiveCount    int
	AchievedCount  int
	UncountedGoals int
	Streak         SavingsStreak
}

type GoalRepository interface {
	// List and GetByID read Saved and PaceSaved against the month today falls in.
	List(ctx context.Context, userID uuid.UUID, today time.Time) ([]Goal, error)
	GetByID(ctx context.Context, id, userID uuid.UUID, today time.Time) (*Goal, error)
	// Lock holds the goal's row until the transaction ctx carries ends.
	Lock(ctx context.Context, id, userID uuid.UUID) error
	Create(ctx context.Context, goal *Goal) error
	Update(ctx context.Context, goal *Goal) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	ListContributions(ctx context.Context, goalID, userID uuid.UUID) ([]GoalContribution, error)
	GetContribution(ctx context.Context, id, goalID, userID uuid.UUID) (*GoalContribution, error)
	CreateContribution(ctx context.Context, contribution *GoalContribution) error
	DeleteContribution(ctx context.Context, id, goalID, userID uuid.UUID) error
}

type CreateGoalInput struct {
	WalletID     uuid.UUID
	Name         string
	Icon         string
	TargetAmount int64
	TargetDate   *time.Time
	// OpeningAmount: what is already put aside, recorded as the first contribution.
	OpeningAmount int64
}

type UpdateGoalInput struct {
	WalletID        *uuid.UUID
	Name            *string
	Icon            *string
	TargetAmount    *int64
	TargetDate      *time.Time
	ClearTargetDate bool
}

type CreateContributionInput struct {
	Amount        int64
	ContributedOn *time.Time
	Note          string
}

type GoalService interface {
	List(ctx context.Context, userID uuid.UUID, today time.Time) ([]Goal, error)
	GetByID(ctx context.Context, userID, id uuid.UUID, today time.Time) (*Goal, error)
	Create(ctx context.Context, userID uuid.UUID, input CreateGoalInput, today time.Time) (*Goal, error)
	Update(ctx context.Context, userID, id uuid.UUID, input UpdateGoalInput, today time.Time) (*Goal, error)
	Delete(ctx context.Context, userID, id uuid.UUID) error
	Overview(ctx context.Context, userID uuid.UUID, today time.Time) (GoalOverview, error)
	ListContributions(ctx context.Context, userID, goalID uuid.UUID) ([]GoalContribution, error)
	AddContribution(ctx context.Context, userID, goalID uuid.UUID, input CreateContributionInput, today time.Time) (*Goal, error)
	DeleteContribution(ctx context.Context, userID, goalID, contributionID uuid.UUID, today time.Time) (*Goal, error)
}
