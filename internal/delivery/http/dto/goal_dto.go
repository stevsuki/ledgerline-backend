package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

// TodayQuery: the caller's own day, for every reading measured against one.
type TodayQuery struct {
	Date string `form:"date" binding:"omitempty,datetime=2006-01-02" example:"2026-08-27"`
}

// Today: the caller's own day when it states one, else the server's.
func (q TodayQuery) Today(now time.Time) time.Time {
	if q.Date == "" {
		return now
	}
	return parseDate(q.Date)
}

func optionalDate(value *string) *time.Time {
	if value == nil || *value == "" {
		return nil
	}
	date := parseDate(*value)
	return &date
}

type CreateGoalRequestDTO struct {
	WalletID      uuid.UUID `json:"wallet_id" binding:"required" example:"b0000000-0000-0000-0000-000000000002"`
	Name          string    `json:"name" binding:"required,max=100" example:"House down payment"`
	Icon          string    `json:"icon" binding:"omitempty,max=50" example:"home"`
	TargetAmount  int64     `json:"target_amount" binding:"required" example:"400000000"`
	TargetDate    *string   `json:"target_date" binding:"omitempty,datetime=2006-01-02" example:"2028-12-01"`
	OpeningAmount int64     `json:"opening_amount" example:"0"`
}

func (c CreateGoalRequestDTO) ToInput() domain.CreateGoalInput {
	return domain.CreateGoalInput{
		WalletID:      c.WalletID,
		Name:          c.Name,
		Icon:          c.Icon,
		TargetAmount:  c.TargetAmount,
		TargetDate:    optionalDate(c.TargetDate),
		OpeningAmount: c.OpeningAmount,
	}
}

type UpdateGoalRequestDTO struct {
	WalletID     *uuid.UUID `json:"wallet_id" binding:"omitempty" example:"b0000000-0000-0000-0000-000000000002"`
	Name         *string    `json:"name" binding:"omitempty,max=100" example:"House down payment"`
	Icon         *string    `json:"icon" binding:"omitempty,max=50" example:"home"`
	TargetAmount *int64     `json:"target_amount" binding:"omitempty" example:"400000000"`
	TargetDate   *string    `json:"target_date" binding:"omitempty,datetime=2006-01-02" example:"2028-12-01"`
	// ClearTargetDate: drops the date; an absent target_date means "unchanged".
	ClearTargetDate bool `json:"clear_target_date" example:"false"`
}

func (c UpdateGoalRequestDTO) ToInput() domain.UpdateGoalInput {
	return domain.UpdateGoalInput{
		WalletID:        c.WalletID,
		Name:            c.Name,
		Icon:            c.Icon,
		TargetAmount:    c.TargetAmount,
		TargetDate:      optionalDate(c.TargetDate),
		ClearTargetDate: c.ClearTargetDate,
	}
}

type CreateContributionRequestDTO struct {
	// Amount: positive puts money aside, negative takes it back out.
	Amount        int64   `json:"amount" binding:"required" example:"1000000"`
	ContributedOn *string `json:"contributed_on" binding:"omitempty,datetime=2006-01-02" example:"2026-08-25"`
	Note          string  `json:"note" binding:"omitempty,max=255" example:"August payday"`
}

func (c CreateContributionRequestDTO) ToInput() domain.CreateContributionInput {
	return domain.CreateContributionInput{
		Amount:        c.Amount,
		ContributedOn: optionalDate(c.ContributedOn),
		Note:          c.Note,
	}
}

type GoalResponseDTO struct {
	ID              uuid.UUID `json:"id" example:"b0000000-0000-0000-0000-000000000002"`
	WalletID        uuid.UUID `json:"wallet_id" example:"b0000000-0000-0000-0000-000000000002"`
	WalletName      string    `json:"wallet_name" example:"Jenius savings"`
	Name            string    `json:"name" example:"House down payment"`
	Icon            string    `json:"icon" example:"home"`
	Currency        string    `json:"currency" example:"IDR" enum:"IDR,USD,SGD"`
	TargetAmount    int64     `json:"target_amount" example:"400000000"`
	TargetDate      *string   `json:"target_date" example:"2028-12-01"`
	Saved           int64     `json:"saved" example:"152000000"`
	Remaining       int64     `json:"remaining" example:"248000000"`
	Percent         int       `json:"percent" example:"38"`
	MonthlyPace     int64     `json:"monthly_pace" example:"6500000"`
	RequiredMonthly int64     `json:"required_monthly" example:"8857143"`
	ProjectedMonth  *string   `json:"projected_month" example:"2029-11-01"`
	MonthsBehind    int       `json:"months_behind" example:"11"`
	Status          string    `json:"status" example:"behind" enum:"achieved,on_track,behind,overdue,in_progress,no_pace"`
	CreatedAt       string    `json:"created_at" example:"2026-01-15"`
}

func formatOptionalDate(t *time.Time) *string {
	if t == nil {
		return nil
	}
	value := t.Format(dateLayout)
	return &value
}

func NewGoalResponseDTO(g *domain.Goal, today time.Time) GoalResponseDTO {
	progress := g.Progress(today)
	return GoalResponseDTO{
		ID:              g.ID,
		WalletID:        g.WalletID,
		WalletName:      g.WalletName,
		Name:            g.Name,
		Icon:            g.Icon,
		Currency:        string(g.Currency),
		TargetAmount:    g.TargetAmount,
		TargetDate:      formatOptionalDate(g.TargetDate),
		Saved:           g.Saved,
		Remaining:       progress.Remaining,
		Percent:         progress.Percent,
		MonthlyPace:     progress.MonthlyPace,
		RequiredMonthly: progress.RequiredMonthly,
		ProjectedMonth:  formatOptionalDate(progress.ProjectedMonth),
		MonthsBehind:    progress.MonthsBehind,
		Status:          string(progress.Status),
		CreatedAt:       g.CreatedAt.Format(dateLayout),
	}
}

func NewGoalResponseDTOs(goals []domain.Goal, today time.Time) []GoalResponseDTO {
	response := make([]GoalResponseDTO, 0, len(goals))
	for i := range goals {
		response = append(response, NewGoalResponseDTO(&goals[i], today))
	}
	return response
}

type GoalContributionResponseDTO struct {
	ID            uuid.UUID `json:"id" example:"b0000000-0000-0000-0000-000000000002"`
	Amount        int64     `json:"amount" example:"1000000"`
	ContributedOn string    `json:"contributed_on" example:"2026-08-25"`
	Note          string    `json:"note" example:"August payday"`
}

func NewGoalContributionResponseDTOs(items []domain.GoalContribution) []GoalContributionResponseDTO {
	response := make([]GoalContributionResponseDTO, 0, len(items))
	for _, item := range items {
		response = append(response, GoalContributionResponseDTO{
			ID:            item.ID,
			Amount:        item.Amount,
			ContributedOn: item.ContributedOn.Format(dateLayout),
			Note:          item.Note,
		})
	}
	return response
}

type SavingsMonthResponseDTO struct {
	Start    string `json:"start" example:"2026-08-01"`
	MoneyIn  int64  `json:"money_in" example:"18500000"`
	MoneyOut int64  `json:"money_out" example:"-11200000"`
	State    string `json:"state" example:"kept" enum:"kept,missed,no_income,in_progress"`
}

type SavingsStreakResponseDTO struct {
	Percent int                       `json:"percent" example:"30"`
	Length  int                       `json:"length" example:"7"`
	Months  []SavingsMonthResponseDTO `json:"months"`
}

type GoalOverviewResponseDTO struct {
	Currency       string                   `json:"currency" example:"IDR"`
	TotalSaved     int64                    `json:"total_saved" example:"206400000"`
	TotalTarget    int64                    `json:"total_target" example:"486000000"`
	ActiveCount    int                      `json:"active_count" example:"3"`
	AchievedCount  int                      `json:"achieved_count" example:"0"`
	UncountedGoals int                      `json:"uncounted_goals" example:"0"`
	Streak         SavingsStreakResponseDTO `json:"streak"`
}

func NewGoalOverviewResponseDTO(o domain.GoalOverview) GoalOverviewResponseDTO {
	return GoalOverviewResponseDTO{
		Currency:       string(o.Currency),
		TotalSaved:     o.TotalSaved,
		TotalTarget:    o.TotalTarget,
		ActiveCount:    o.ActiveCount,
		AchievedCount:  o.AchievedCount,
		UncountedGoals: o.UncountedGoals,
		Streak:         newSavingsStreakResponseDTO(o.Streak),
	}
}
