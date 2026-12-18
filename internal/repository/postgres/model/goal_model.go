package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type GoalModel struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey"`
	UserID       uuid.UUID  `gorm:"type:uuid;not null;index"`
	WalletID     uuid.UUID  `gorm:"type:uuid;not null;index"`
	Name         string     `gorm:"size:100;not null"`
	Icon         string     `gorm:"size:50;not null;default:''"`
	TargetAmount int64      `gorm:"not null"`
	Currency     string     `gorm:"size:3;not null"`
	TargetDate   *time.Time `gorm:"type:date"`
	CreatedAt    time.Time
	CreatedBy    *uuid.UUID `gorm:"type:uuid"`
	UpdatedAt    time.Time
	UpdatedBy    *uuid.UUID     `gorm:"type:uuid"`
	DeletedAt    gorm.DeletedAt `gorm:"index"`
	DeletedBy    *uuid.UUID     `gorm:"type:uuid"`
}

func (GoalModel) TableName() string { return "goals" }

// GoalRow: a goal read back with its wallet's name and its contributions summed.
type GoalRow struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	WalletID     uuid.UUID
	WalletName   string
	Name         string
	Icon         string
	TargetAmount int64
	Currency     string
	TargetDate   *time.Time
	Saved        int64
	PaceSaved    int64
	CreatedAt    time.Time
	CreatedBy    *uuid.UUID
	UpdatedAt    time.Time
	UpdatedBy    *uuid.UUID
	DeletedBy    *uuid.UUID
}

func (r *GoalRow) ToDomain() *domain.Goal {
	return &domain.Goal{
		ID:           r.ID,
		UserID:       r.UserID,
		WalletID:     r.WalletID,
		WalletName:   r.WalletName,
		Name:         r.Name,
		Icon:         r.Icon,
		TargetAmount: r.TargetAmount,
		Currency:     domain.Currency(r.Currency),
		TargetDate:   r.TargetDate,
		Saved:        r.Saved,
		PaceSaved:    r.PaceSaved,
		CreatedAt:    r.CreatedAt,
		CreatedBy:    r.CreatedBy,
		UpdatedAt:    r.UpdatedAt,
		UpdatedBy:    r.UpdatedBy,
		DeletedBy:    r.DeletedBy,
	}
}

func GoalRowsToDomain(rows []GoalRow) []domain.Goal {
	out := make([]domain.Goal, 0, len(rows))
	for _, row := range rows {
		out = append(out, *row.ToDomain())
	}
	return out
}

func GoalFromDomain(goal *domain.Goal) GoalModel {
	return GoalModel{
		ID:           goal.ID,
		UserID:       goal.UserID,
		WalletID:     goal.WalletID,
		Name:         goal.Name,
		Icon:         goal.Icon,
		TargetAmount: goal.TargetAmount,
		Currency:     string(goal.Currency),
		TargetDate:   goal.TargetDate,
		CreatedAt:    goal.CreatedAt,
		CreatedBy:    goal.CreatedBy,
		UpdatedAt:    goal.UpdatedAt,
		UpdatedBy:    goal.UpdatedBy,
	}
}

type GoalContributionModel struct {
	ID            uuid.UUID `gorm:"type:uuid;primaryKey"`
	GoalID        uuid.UUID `gorm:"type:uuid;not null;index"`
	UserID        uuid.UUID `gorm:"type:uuid;not null;index"`
	Amount        int64     `gorm:"not null"`
	ContributedOn time.Time `gorm:"type:date;not null"`
	Note          string    `gorm:"size:255;not null;default:''"`
	CreatedAt     time.Time
	CreatedBy     *uuid.UUID `gorm:"type:uuid"`
}

func (GoalContributionModel) TableName() string { return "goal_contributions" }

func (m *GoalContributionModel) ToDomain() *domain.GoalContribution {
	return &domain.GoalContribution{
		ID:            m.ID,
		GoalID:        m.GoalID,
		UserID:        m.UserID,
		Amount:        m.Amount,
		ContributedOn: m.ContributedOn,
		Note:          m.Note,
		CreatedAt:     m.CreatedAt,
		CreatedBy:     m.CreatedBy,
	}
}

func GoalContributionFromDomain(c *domain.GoalContribution) GoalContributionModel {
	return GoalContributionModel{
		ID:            c.ID,
		GoalID:        c.GoalID,
		UserID:        c.UserID,
		Amount:        c.Amount,
		ContributedOn: c.ContributedOn,
		Note:          c.Note,
		CreatedAt:     c.CreatedAt,
		CreatedBy:     c.CreatedBy,
	}
}
