package postgres

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/internal/repository/postgres/model"
)

// viewerJoin: a budget is only ever read through the reader's own active membership,
// so a budget somebody is not on reads exactly like one that does not exist.
const viewerJoin = `JOIN shared_budget_members viewer
	ON viewer.shared_budget_id = shared_budgets.id
	AND viewer.user_id = ?
	AND viewer.status = 'active'`

const activeMembersCount = `(SELECT COUNT(*) FROM shared_budget_members active
	WHERE active.shared_budget_id = shared_budgets.id AND active.status = 'active') AS active_members`

// categorySpentJoin: expenses filed under each category inside [from, until).
const categorySpentJoin = `LEFT JOIN LATERAL (
	SELECT COALESCE(SUM(shared_budget_entries.amount), 0)::bigint AS spent
	FROM shared_budget_entries
	WHERE shared_budget_entries.category_id = shared_budget_categories.id
		AND shared_budget_entries.kind = 'expense'
		AND shared_budget_entries.occurred_on >= ?::date
		AND shared_budget_entries.occurred_on < ?::date
) sums ON TRUE`

type sharedBudgetRepository struct {
	db *gorm.DB
}

func NewSharedBudgetRepository(db *gorm.DB) domain.SharedBudgetRepository {
	return &sharedBudgetRepository{db: db}
}

func (r *sharedBudgetRepository) viewerQuery(ctx context.Context, userID uuid.UUID) *gorm.DB {
	return dbFrom(ctx, r.db).
		Model(&model.SharedBudgetModel{}).
		Select(
			"shared_budgets.id",
			"shared_budgets.owner_id",
			"shared_budgets.name",
			"shared_budgets.currency",
			"viewer.role AS viewer_role",
			"viewer.id AS viewer_member_id",
			activeMembersCount,
			"shared_budgets.created_at",
			"shared_budgets.created_by",
			"shared_budgets.updated_at",
			"shared_budgets.updated_by",
		).
		Joins(viewerJoin, userID)
}

func (r *sharedBudgetRepository) ListForUser(ctx context.Context, userID uuid.UUID) ([]domain.SharedBudget, error) {
	var rows []model.SharedBudgetRow
	err := r.viewerQuery(ctx, userID).
		Order("shared_budgets.created_at ASC, shared_budgets.id ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, sharedBudgetErrors.wrap("list shared budgets", err)
	}

	out := make([]domain.SharedBudget, 0, len(rows))
	for i := range rows {
		out = append(out, *rows[i].ToDomain())
	}
	return out, nil
}

func (r *sharedBudgetRepository) GetForUser(ctx context.Context, id, userID uuid.UUID) (*domain.SharedBudget, error) {
	var row model.SharedBudgetRow
	result := r.viewerQuery(ctx, userID).
		Where("shared_budgets.id = ?", id).
		Scan(&row)
	if result.Error != nil {
		return nil, sharedBudgetErrors.wrap("get shared budget", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, sharedBudgetErrors.wrap("get shared budget", gorm.ErrRecordNotFound)
	}
	return row.ToDomain(), nil
}

func (r *sharedBudgetRepository) Create(ctx context.Context, budget *domain.SharedBudget) error {
	actor := domain.ActorFrom(ctx)
	budget.CreatedBy, budget.UpdatedBy = actor, actor

	row := model.SharedBudgetFromDomain(budget)
	if err := dbFrom(ctx, r.db).Create(&row).Error; err != nil {
		return sharedBudgetErrors.wrap("create shared budget", err)
	}
	budget.CreatedAt = row.CreatedAt
	budget.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *sharedBudgetRepository) Update(ctx context.Context, budget *domain.SharedBudget) error {
	budget.UpdatedBy = domain.ActorFrom(ctx)

	result := dbFrom(ctx, r.db).Model(&model.SharedBudgetModel{}).
		Where("id = ?", budget.ID).
		Updates(map[string]any{
			"name":       budget.Name,
			"updated_by": budget.UpdatedBy,
		})
	if result.Error != nil {
		return sharedBudgetErrors.wrap("update shared budget", result.Error)
	}
	if result.RowsAffected == 0 {
		return sharedBudgetErrors.wrap("update shared budget", gorm.ErrRecordNotFound)
	}
	return nil
}

func (r *sharedBudgetRepository) Delete(ctx context.Context, id uuid.UUID) error {
	result := dbFrom(ctx, r.db).
		Model(&model.SharedBudgetModel{}).
		Where("id = ?", id).
		UpdateColumns(map[string]any{
			"deleted_at": time.Now(),
			"deleted_by": domain.ActorFrom(ctx),
		})
	if result.Error != nil {
		return sharedBudgetErrors.wrap("delete shared budget", result.Error)
	}
	if result.RowsAffected == 0 {
		return sharedBudgetErrors.wrap("delete shared budget", gorm.ErrRecordNotFound)
	}
	return nil
}

/* ── members ─────────────────────────────────────────────────────────── */

func (r *sharedBudgetRepository) memberQuery(ctx context.Context) *gorm.DB {
	return dbFrom(ctx, r.db).
		Model(&model.SharedMemberModel{}).
		Select(
			"shared_budget_members.id",
			"shared_budget_members.shared_budget_id",
			"shared_budget_members.user_id",
			"shared_budget_members.email",
			"COALESCE(users.full_name, '') AS full_name",
			"shared_budget_members.role",
			"shared_budget_members.status",
			"shared_budget_members.invited_by",
			"shared_budget_members.joined_at",
			"shared_budget_members.created_at",
		).
		Joins("LEFT JOIN users ON users.id = shared_budget_members.user_id")
}

// ListMembers: the owner first, then members by when they joined, then open invitations.
func (r *sharedBudgetRepository) ListMembers(ctx context.Context, budgetID uuid.UUID) ([]domain.SharedMember, error) {
	var rows []model.SharedMemberRow
	err := r.memberQuery(ctx).
		Where("shared_budget_members.shared_budget_id = ?", budgetID).
		Order(`CASE shared_budget_members.role WHEN 'owner' THEN 0 ELSE 1 END,
			CASE shared_budget_members.status WHEN 'active' THEN 0 ELSE 1 END,
			COALESCE(shared_budget_members.joined_at, shared_budget_members.created_at) ASC,
			shared_budget_members.id ASC`).
		Scan(&rows).Error
	if err != nil {
		return nil, sharedMemberErrors.wrap("list members", err)
	}

	out := make([]domain.SharedMember, 0, len(rows))
	for i := range rows {
		out = append(out, *rows[i].ToDomain())
	}
	return out, nil
}

func (r *sharedBudgetRepository) GetMember(ctx context.Context, id, budgetID uuid.UUID) (*domain.SharedMember, error) {
	var row model.SharedMemberRow
	result := r.memberQuery(ctx).
		Where("shared_budget_members.id = ? AND shared_budget_members.shared_budget_id = ?", id, budgetID).
		Scan(&row)
	if result.Error != nil {
		return nil, sharedMemberErrors.wrap("get member", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, sharedMemberErrors.wrap("get member", gorm.ErrRecordNotFound)
	}
	return row.ToDomain(), nil
}

func (r *sharedBudgetRepository) CreateMember(ctx context.Context, member *domain.SharedMember) error {
	row := model.SharedMemberFromDomain(member)
	if err := dbFrom(ctx, r.db).Create(&row).Error; err != nil {
		return sharedMemberErrors.wrap("create member", err)
	}
	member.CreatedAt = row.CreatedAt
	return nil
}

func (r *sharedBudgetRepository) DeleteMember(ctx context.Context, id, budgetID uuid.UUID) error {
	result := dbFrom(ctx, r.db).
		Where("id = ? AND shared_budget_id = ?", id, budgetID).
		Delete(&model.SharedMemberModel{})
	if result.Error != nil {
		return sharedMemberErrors.wrap("delete member", result.Error)
	}
	if result.RowsAffected == 0 {
		return sharedMemberErrors.wrap("delete member", gorm.ErrRecordNotFound)
	}
	return nil
}

func (r *sharedBudgetRepository) inviteQuery(ctx context.Context, email string) *gorm.DB {
	return dbFrom(ctx, r.db).
		Table("shared_budget_members").
		Joins("JOIN shared_budgets ON shared_budgets.id = shared_budget_members.shared_budget_id AND shared_budgets.deleted_at IS NULL").
		Where("shared_budget_members.status = ? AND LOWER(shared_budget_members.email) = ?",
			string(domain.SharedMemberInvited), strings.ToLower(email))
}

func (r *sharedBudgetRepository) ListInvites(ctx context.Context, email string) ([]domain.SharedInvite, error) {
	var rows []model.SharedInviteRow
	err := r.inviteQuery(ctx, email).
		Select(
			"shared_budget_members.id AS member_id",
			"shared_budgets.id AS shared_budget_id",
			"shared_budgets.name AS budget_name",
			"shared_budgets.currency",
			"COALESCE(owner.full_name, '') AS owner_name",
			"shared_budget_members.created_at AS invited_at",
		).
		Joins("LEFT JOIN users owner ON owner.id = shared_budgets.owner_id").
		Order("shared_budget_members.created_at DESC").
		Scan(&rows).Error
	if err != nil {
		return nil, sharedInviteErrors.wrap("list invites", err)
	}

	out := make([]domain.SharedInvite, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].ToDomain())
	}
	return out, nil
}

func (r *sharedBudgetRepository) GetInvite(ctx context.Context, memberID uuid.UUID, email string) (*domain.SharedMember, error) {
	var row model.SharedMemberModel
	result := r.inviteQuery(ctx, email).
		Select("shared_budget_members.*").
		Where("shared_budget_members.id = ?", memberID).
		Scan(&row)
	if result.Error != nil {
		return nil, sharedInviteErrors.wrap("get invite", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, sharedInviteErrors.wrap("get invite", gorm.ErrRecordNotFound)
	}
	return &domain.SharedMember{
		ID:             row.ID,
		SharedBudgetID: row.SharedBudgetID,
		Email:          row.Email,
		Role:           domain.SharedRole(row.Role),
		Status:         domain.SharedMemberStatus(row.Status),
		InvitedBy:      row.InvitedBy,
		CreatedAt:      row.CreatedAt,
	}, nil
}

func (r *sharedBudgetRepository) Activate(ctx context.Context, memberID, userID uuid.UUID) error {
	result := dbFrom(ctx, r.db).
		Model(&model.SharedMemberModel{}).
		Where("id = ? AND status = ?", memberID, string(domain.SharedMemberInvited)).
		Updates(map[string]any{
			"user_id":   userID,
			"status":    string(domain.SharedMemberActive),
			"joined_at": time.Now(),
		})
	if result.Error != nil {
		return sharedInviteErrors.wrap("accept invite", result.Error)
	}
	if result.RowsAffected == 0 {
		return sharedInviteErrors.wrap("accept invite", gorm.ErrRecordNotFound)
	}
	return nil
}

/* ── categories ──────────────────────────────────────────────────────── */

// ListCategories: a removed category is still listed for a month it was spent under,
// so the meters of a past month add up to that month's total.
func (r *sharedBudgetRepository) ListCategories(
	ctx context.Context, budgetID uuid.UUID, from, until time.Time,
) ([]domain.SharedCategory, error) {
	var rows []model.SharedCategoryRow
	err := dbFrom(ctx, r.db).
		Unscoped().
		Model(&model.SharedCategoryModel{}).
		Select(
			"shared_budget_categories.id",
			"shared_budget_categories.shared_budget_id",
			"shared_budget_categories.name",
			"shared_budget_categories.monthly_limit",
			"sums.spent",
			"shared_budget_categories.created_at",
		).
		Joins(categorySpentJoin, from, until).
		Where("shared_budget_categories.shared_budget_id = ?", budgetID).
		Where("shared_budget_categories.deleted_at IS NULL OR sums.spent > 0").
		Order("shared_budget_categories.created_at ASC, shared_budget_categories.id ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, sharedCategoryErrors.wrap("list shared categories", err)
	}

	out := make([]domain.SharedCategory, 0, len(rows))
	for i := range rows {
		out = append(out, *rows[i].ToDomain())
	}
	return out, nil
}

func (r *sharedBudgetRepository) GetCategory(ctx context.Context, id, budgetID uuid.UUID) (*domain.SharedCategory, error) {
	var row model.SharedCategoryModel
	err := dbFrom(ctx, r.db).
		Where("id = ? AND shared_budget_id = ?", id, budgetID).
		First(&row).Error
	if err != nil {
		return nil, sharedCategoryErrors.wrap("get shared category", err)
	}
	return &domain.SharedCategory{
		ID:             row.ID,
		SharedBudgetID: row.SharedBudgetID,
		Name:           row.Name,
		MonthlyLimit:   row.MonthlyLimit,
		CreatedAt:      row.CreatedAt,
	}, nil
}

func (r *sharedBudgetRepository) CreateCategory(ctx context.Context, category *domain.SharedCategory) error {
	actor := domain.ActorFrom(ctx)
	row := model.SharedCategoryFromDomain(category)
	row.CreatedBy, row.UpdatedBy = actor, actor

	if err := dbFrom(ctx, r.db).Create(&row).Error; err != nil {
		return sharedCategoryErrors.wrap("create shared category", err)
	}
	category.CreatedAt = row.CreatedAt
	return nil
}

func (r *sharedBudgetRepository) UpdateCategory(ctx context.Context, category *domain.SharedCategory) error {
	result := dbFrom(ctx, r.db).Model(&model.SharedCategoryModel{}).
		Where("id = ? AND shared_budget_id = ?", category.ID, category.SharedBudgetID).
		Updates(map[string]any{
			"name":          category.Name,
			"monthly_limit": category.MonthlyLimit,
			"updated_by":    domain.ActorFrom(ctx),
		})
	if result.Error != nil {
		return sharedCategoryErrors.wrap("update shared category", result.Error)
	}
	if result.RowsAffected == 0 {
		return sharedCategoryErrors.wrap("update shared category", gorm.ErrRecordNotFound)
	}
	return nil
}

func (r *sharedBudgetRepository) DeleteCategory(ctx context.Context, id, budgetID uuid.UUID) error {
	result := dbFrom(ctx, r.db).
		Model(&model.SharedCategoryModel{}).
		Where("id = ? AND shared_budget_id = ?", id, budgetID).
		UpdateColumns(map[string]any{
			"deleted_at": time.Now(),
			"deleted_by": domain.ActorFrom(ctx),
		})
	if result.Error != nil {
		return sharedCategoryErrors.wrap("delete shared category", result.Error)
	}
	if result.RowsAffected == 0 {
		return sharedCategoryErrors.wrap("delete shared category", gorm.ErrRecordNotFound)
	}
	return nil
}

func (r *sharedBudgetRepository) CountCategoryEntries(
	ctx context.Context, categoryID uuid.UUID, from, until time.Time,
) (int64, error) {
	var count int64
	err := dbFrom(ctx, r.db).
		Model(&model.SharedEntryModel{}).
		Where("category_id = ? AND occurred_on >= ?::date AND occurred_on < ?::date", categoryID, from, until).
		Count(&count).Error
	if err != nil {
		return 0, sharedEntryErrors.wrap("count category entries", err)
	}
	return count, nil
}

/* ── entries ─────────────────────────────────────────────────────────── */

func (r *sharedBudgetRepository) MonthSums(
	ctx context.Context, budgetID uuid.UUID, from, until time.Time,
) (domain.SharedMonthSums, error) {
	var rows []model.SharedUserSumRow
	err := dbFrom(ctx, r.db).
		Model(&model.SharedEntryModel{}).
		Select(
			"user_id",
			"COALESCE(SUM(amount) FILTER (WHERE kind = 'expense'), 0)::bigint AS spent",
			"COALESCE(SUM(amount) FILTER (WHERE kind = 'contribution'), 0)::bigint AS contributed",
		).
		Where("shared_budget_id = ? AND occurred_on >= ?::date AND occurred_on < ?::date", budgetID, from, until).
		Group("user_id").
		Scan(&rows).Error
	if err != nil {
		return domain.SharedMonthSums{}, sharedEntryErrors.wrap("sum entries", err)
	}

	sums := domain.SharedMonthSums{ByUser: make(map[uuid.UUID]domain.SharedUserSums, len(rows))}
	for _, row := range rows {
		sums.Spent += row.Spent
		sums.Contributed += row.Contributed
		if row.UserID != nil {
			sums.ByUser[*row.UserID] = domain.SharedUserSums{Spent: row.Spent, Contributed: row.Contributed}
		}
	}
	return sums, nil
}

func (r *sharedBudgetRepository) entryQuery(ctx context.Context) *gorm.DB {
	return dbFrom(ctx, r.db).
		Model(&model.SharedEntryModel{}).
		Select(
			"shared_budget_entries.id",
			"shared_budget_entries.shared_budget_id",
			"shared_budget_entries.user_id",
			"COALESCE(users.full_name, '') AS member_name",
			"shared_budget_entries.kind",
			"shared_budget_entries.category_id",
			"COALESCE(shared_budget_categories.name, '') AS category_name",
			"shared_budget_entries.amount",
			"shared_budget_entries.occurred_on",
			"shared_budget_entries.note",
			"shared_budget_entries.created_at",
			"shared_budget_entries.created_by",
		).
		Joins("LEFT JOIN users ON users.id = shared_budget_entries.user_id").
		// A removed category still names the entries filed under it.
		Joins("LEFT JOIN shared_budget_categories ON shared_budget_categories.id = shared_budget_entries.category_id")
}

func (r *sharedBudgetRepository) ListEntries(
	ctx context.Context, budgetID uuid.UUID, from, until time.Time,
) ([]domain.SharedEntry, error) {
	var rows []model.SharedEntryRow
	err := r.entryQuery(ctx).
		Where(`shared_budget_entries.shared_budget_id = ?
			AND shared_budget_entries.occurred_on >= ?::date
			AND shared_budget_entries.occurred_on < ?::date`, budgetID, from, until).
		Order("shared_budget_entries.occurred_on DESC, shared_budget_entries.created_at DESC").
		Scan(&rows).Error
	if err != nil {
		return nil, sharedEntryErrors.wrap("list entries", err)
	}

	out := make([]domain.SharedEntry, 0, len(rows))
	for i := range rows {
		out = append(out, *rows[i].ToDomain())
	}
	return out, nil
}

func (r *sharedBudgetRepository) GetEntry(ctx context.Context, id, budgetID uuid.UUID) (*domain.SharedEntry, error) {
	var row model.SharedEntryRow
	result := r.entryQuery(ctx).
		Where("shared_budget_entries.id = ? AND shared_budget_entries.shared_budget_id = ?", id, budgetID).
		Scan(&row)
	if result.Error != nil {
		return nil, sharedEntryErrors.wrap("get entry", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, sharedEntryErrors.wrap("get entry", gorm.ErrRecordNotFound)
	}
	return row.ToDomain(), nil
}

func (r *sharedBudgetRepository) CreateEntry(ctx context.Context, entry *domain.SharedEntry) error {
	entry.CreatedBy = domain.ActorFrom(ctx)

	row := model.SharedEntryFromDomain(entry)
	if err := dbFrom(ctx, r.db).Create(&row).Error; err != nil {
		return sharedEntryErrors.wrap("create entry", err)
	}
	entry.CreatedAt = row.CreatedAt
	return nil
}

func (r *sharedBudgetRepository) DeleteEntry(ctx context.Context, id, budgetID uuid.UUID) error {
	result := dbFrom(ctx, r.db).
		Where("id = ? AND shared_budget_id = ?", id, budgetID).
		Delete(&model.SharedEntryModel{})
	if result.Error != nil {
		return sharedEntryErrors.wrap("delete entry", result.Error)
	}
	if result.RowsAffected == 0 {
		return sharedEntryErrors.wrap("delete entry", gorm.ErrRecordNotFound)
	}
	return nil
}
