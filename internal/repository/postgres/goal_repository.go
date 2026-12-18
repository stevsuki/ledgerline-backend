package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/internal/repository/postgres/model"
)

// defaultGoalOrder: oldest first, so adding a goal never reshuffles the cards above it.
const defaultGoalOrder = "goals.created_at ASC, goals.id ASC"

// goalSumsJoin: every contribution, and the ones inside the pace window. The window starts
// after the month the goal was made in, which GoalPaceWindow states in Go.
const goalSumsJoin = `LEFT JOIN LATERAL (
	SELECT
		COALESCE(SUM(goal_contributions.amount), 0)::bigint AS saved,
		COALESCE(SUM(goal_contributions.amount) FILTER (
			WHERE goal_contributions.contributed_on >= GREATEST(
				?::date,
				(date_trunc('month', goals.created_at AT TIME ZONE 'UTC') + INTERVAL '1 month')::date)
			AND goal_contributions.contributed_on < ?::date
		), 0)::bigint AS pace_saved
	FROM goal_contributions
	WHERE goal_contributions.goal_id = goals.id
) sums ON TRUE`

type goalRepository struct {
	db *gorm.DB
}

func NewGoalRepository(db *gorm.DB) domain.GoalRepository {
	return &goalRepository{db: db}
}

func (r *goalRepository) readQuery(ctx context.Context, today time.Time) *gorm.DB {
	until := domain.MonthStart(today)
	from := until.AddDate(0, -domain.GoalPaceMonths, 0)

	return dbFrom(ctx, r.db).
		Model(&model.GoalModel{}).
		Select(
			"goals.id",
			"goals.user_id",
			"goals.wallet_id",
			"wallets.name AS wallet_name",
			"goals.name",
			"goals.icon",
			"goals.target_amount",
			"goals.currency",
			"goals.target_date",
			"sums.saved",
			"sums.pace_saved",
			"goals.created_at",
			"goals.created_by",
			"goals.updated_at",
			"goals.updated_by",
			"goals.deleted_by",
		).
		Joins("LEFT JOIN wallets ON wallets.id = goals.wallet_id").
		Joins(goalSumsJoin, from, until)
}

func (r *goalRepository) List(ctx context.Context, userID uuid.UUID, today time.Time) ([]domain.Goal, error) {
	var rows []model.GoalRow
	err := r.readQuery(ctx, today).
		Where("goals.user_id = ?", userID).
		Order(defaultGoalOrder).
		Scan(&rows).Error
	if err != nil {
		return nil, goalErrors.wrap("list goals", err)
	}
	return model.GoalRowsToDomain(rows), nil
}

func (r *goalRepository) GetByID(ctx context.Context, id, userID uuid.UUID, today time.Time) (*domain.Goal, error) {
	var row model.GoalRow
	result := r.readQuery(ctx, today).
		Where("goals.id = ? AND goals.user_id = ?", id, userID).
		Scan(&row)
	if result.Error != nil {
		return nil, goalErrors.wrap("get goal", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, goalErrors.wrap("get goal", gorm.ErrRecordNotFound)
	}
	return row.ToDomain(), nil
}

func (r *goalRepository) Lock(ctx context.Context, id, userID uuid.UUID) error {
	var row model.GoalModel
	err := dbFrom(ctx, r.db).
		Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).
		Select("id").
		Where("id = ? AND user_id = ?", id, userID).
		First(&row).Error
	return goalErrors.wrap("lock goal", err)
}

func (r *goalRepository) Create(ctx context.Context, goal *domain.Goal) error {
	actor := domain.ActorFrom(ctx)
	goal.CreatedBy, goal.UpdatedBy = actor, actor

	row := model.GoalFromDomain(goal)
	if err := dbFrom(ctx, r.db).Create(&row).Error; err != nil {
		return goalErrors.wrap("create goal", err)
	}

	goal.CreatedAt = row.CreatedAt
	goal.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *goalRepository) Update(ctx context.Context, goal *domain.Goal) error {
	goal.UpdatedBy = domain.ActorFrom(ctx)

	result := dbFrom(ctx, r.db).Model(&model.GoalModel{}).
		Where("id = ? AND user_id = ?", goal.ID, goal.UserID).
		Updates(map[string]any{
			"wallet_id":     goal.WalletID,
			"name":          goal.Name,
			"icon":          goal.Icon,
			"target_amount": goal.TargetAmount,
			"currency":      string(goal.Currency),
			"target_date":   goal.TargetDate,
			"updated_by":    goal.UpdatedBy,
		})
	if result.Error != nil {
		return goalErrors.wrap("update goal", result.Error)
	}
	if result.RowsAffected == 0 {
		return goalErrors.wrap("update goal", gorm.ErrRecordNotFound)
	}
	return nil
}

func (r *goalRepository) Delete(ctx context.Context, id, userID uuid.UUID) error {
	result := dbFrom(ctx, r.db).
		Model(&model.GoalModel{}).
		Where("id = ? AND user_id = ?", id, userID).
		UpdateColumns(map[string]any{
			"deleted_at": time.Now(),
			"deleted_by": domain.ActorFrom(ctx),
		})
	if result.Error != nil {
		return goalErrors.wrap("delete goal", result.Error)
	}
	if result.RowsAffected == 0 {
		return goalErrors.wrap("delete goal", gorm.ErrRecordNotFound)
	}
	return nil
}

func (r *goalRepository) ListContributions(ctx context.Context, goalID, userID uuid.UUID) ([]domain.GoalContribution, error) {
	var rows []model.GoalContributionModel
	err := dbFrom(ctx, r.db).
		Where("goal_id = ? AND user_id = ?", goalID, userID).
		Order("contributed_on DESC, created_at DESC").
		Find(&rows).Error
	if err != nil {
		return nil, goalContributionErrors.wrap("list contributions", err)
	}

	out := make([]domain.GoalContribution, 0, len(rows))
	for i := range rows {
		out = append(out, *rows[i].ToDomain())
	}
	return out, nil
}

func (r *goalRepository) GetContribution(ctx context.Context, id, goalID, userID uuid.UUID) (*domain.GoalContribution, error) {
	var row model.GoalContributionModel
	err := dbFrom(ctx, r.db).
		Where("id = ? AND goal_id = ? AND user_id = ?", id, goalID, userID).
		First(&row).Error
	if err != nil {
		return nil, goalContributionErrors.wrap("get contribution", err)
	}
	return row.ToDomain(), nil
}

func (r *goalRepository) CreateContribution(ctx context.Context, contribution *domain.GoalContribution) error {
	contribution.CreatedBy = domain.ActorFrom(ctx)

	row := model.GoalContributionFromDomain(contribution)
	if err := dbFrom(ctx, r.db).Create(&row).Error; err != nil {
		return goalContributionErrors.wrap("create contribution", err)
	}
	contribution.CreatedAt = row.CreatedAt
	return nil
}

func (r *goalRepository) DeleteContribution(ctx context.Context, id, goalID, userID uuid.UUID) error {
	result := dbFrom(ctx, r.db).
		Where("id = ? AND goal_id = ? AND user_id = ?", id, goalID, userID).
		Delete(&model.GoalContributionModel{})
	if result.Error != nil {
		return goalContributionErrors.wrap("delete contribution", result.Error)
	}
	if result.RowsAffected == 0 {
		return goalContributionErrors.wrap("delete contribution", gorm.ErrRecordNotFound)
	}
	return nil
}
