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

// debtOrder: what still needs paying first, the nearest due date leading; settled ones last.
const debtOrder = "(sums.paid >= debts.amount) ASC, debts.due_date ASC NULLS LAST, debts.occurred_at DESC, debts.id DESC"

const debtSumsJoin = `LEFT JOIN LATERAL (
	SELECT
		COALESCE(SUM(debt_payments.amount), 0)::bigint AS paid,
		COUNT(*)::int AS payment_count,
		MAX(debt_payments.paid_at) AS last_paid_at
	FROM debt_payments
	WHERE debt_payments.debt_id = debts.id
) sums ON TRUE`

// debtMonthlyMovements: each debt as net worth reads it (owed to others negative), by month.
const debtMonthlyMovements = `
SELECT m.debt_id AS wallet_id, date_trunc('month', m.occurred_at AT TIME ZONE @zone)::date AS month_start, SUM(m.amount)::bigint AS amount
FROM (
	SELECT id AS debt_id, occurred_at,
	       CASE direction WHEN 'payable' THEN -amount ELSE amount END AS amount
	FROM debts WHERE user_id = @user AND deleted_at IS NULL
	UNION ALL
	SELECT p.debt_id, p.paid_at,
	       CASE d.direction WHEN 'payable' THEN p.amount ELSE -p.amount END
	FROM debt_payments p
	JOIN debts d ON d.id = p.debt_id
	WHERE d.user_id = @user AND d.deleted_at IS NULL
) m
GROUP BY m.debt_id, month_start`

type debtRepository struct {
	db *gorm.DB
}

func NewDebtRepository(db *gorm.DB) domain.DebtRepository {
	return &debtRepository{db: db}
}

func (r *debtRepository) readQuery(ctx context.Context) *gorm.DB {
	return dbFrom(ctx, r.db).
		Model(&model.DebtModel{}).
		Select(
			"debts.id",
			"debts.user_id",
			"debts.direction",
			"debts.counterparty",
			"debts.wallet_id",
			"wallets.name AS wallet_name",
			"debts.amount",
			"debts.currency",
			"debts.occurred_at",
			"debts.due_date",
			"debts.note",
			"sums.paid",
			"sums.payment_count",
			"sums.last_paid_at",
			"debts.created_at",
			"debts.created_by",
			"debts.updated_at",
			"debts.updated_by",
			"debts.deleted_by",
		).
		Joins("LEFT JOIN wallets ON wallets.id = debts.wallet_id").
		Joins(debtSumsJoin)
}

func (r *debtRepository) List(ctx context.Context, userID uuid.UUID, filter domain.DebtFilter) ([]domain.Debt, error) {
	query := r.readQuery(ctx).Where("debts.user_id = ?", userID)
	if filter.Direction != nil {
		query = query.Where("debts.direction = ?", string(*filter.Direction))
	}
	switch filter.Status {
	case domain.DebtFilterActive:
		query = query.Where("sums.paid < debts.amount")
	case domain.DebtFilterSettled:
		query = query.Where("sums.paid >= debts.amount")
	}

	var rows []model.DebtRow
	if err := query.Order(debtOrder).Scan(&rows).Error; err != nil {
		return nil, debtErrors.wrap("list debts", err)
	}
	return model.DebtRowsToDomain(rows), nil
}

// GetByID always includes user_id so other users cannot reach this data.
func (r *debtRepository) GetByID(ctx context.Context, id, userID uuid.UUID) (*domain.Debt, error) {
	var row model.DebtRow
	result := r.readQuery(ctx).
		Where("debts.id = ? AND debts.user_id = ?", id, userID).
		Scan(&row)
	if result.Error != nil {
		return nil, debtErrors.wrap("get debt", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, debtErrors.wrap("get debt", gorm.ErrRecordNotFound)
	}
	return row.ToDomain(), nil
}

func (r *debtRepository) Lock(ctx context.Context, id, userID uuid.UUID) error {
	var row model.DebtModel
	err := dbFrom(ctx, r.db).
		Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).
		Select("id").
		Where("id = ? AND user_id = ?", id, userID).
		First(&row).Error
	return debtErrors.wrap("lock debt", err)
}

func (r *debtRepository) Create(ctx context.Context, debt *domain.Debt) error {
	actor := domain.ActorFrom(ctx)
	debt.CreatedBy, debt.UpdatedBy = actor, actor

	row := model.DebtFromDomain(debt)
	if err := dbFrom(ctx, r.db).Create(&row).Error; err != nil {
		return debtErrors.wrap("create debt", err)
	}
	debt.CreatedAt, debt.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

func (r *debtRepository) Update(ctx context.Context, debt *domain.Debt) error {
	debt.UpdatedBy = domain.ActorFrom(ctx)

	result := dbFrom(ctx, r.db).Model(&model.DebtModel{}).
		Where("id = ? AND user_id = ?", debt.ID, debt.UserID).
		Updates(map[string]any{
			"counterparty": debt.Counterparty,
			"wallet_id":    debt.WalletID,
			"amount":       debt.Amount,
			"currency":     string(debt.Currency),
			"occurred_at":  debt.OccurredAt,
			"due_date":     debt.DueDate,
			"note":         debt.Note,
			"updated_by":   debt.UpdatedBy,
		})
	if result.Error != nil {
		return debtErrors.wrap("update debt", result.Error)
	}
	if result.RowsAffected == 0 {
		return debtErrors.wrap("update debt", gorm.ErrRecordNotFound)
	}
	return nil
}

// Delete: soft delete stamped with who did it; its payments stop counting with it.
func (r *debtRepository) Delete(ctx context.Context, id, userID uuid.UUID) error {
	result := dbFrom(ctx, r.db).
		Model(&model.DebtModel{}).
		Where("id = ? AND user_id = ?", id, userID).
		UpdateColumns(map[string]any{
			"deleted_at": time.Now(),
			"deleted_by": domain.ActorFrom(ctx),
		})
	if result.Error != nil {
		return debtErrors.wrap("delete debt", result.Error)
	}
	if result.RowsAffected == 0 {
		return debtErrors.wrap("delete debt", gorm.ErrRecordNotFound)
	}
	return nil
}

func paymentsWithWallet(query *gorm.DB) *gorm.DB {
	return query.
		Select("debt_payments.*, wallets.name AS wallet_name").
		Joins("LEFT JOIN wallets ON wallets.id = debt_payments.wallet_id")
}

func (r *debtRepository) ListPayments(ctx context.Context, debtID, userID uuid.UUID) ([]domain.DebtPayment, error) {
	var rows []model.DebtPaymentModel
	err := paymentsWithWallet(dbFrom(ctx, r.db).Model(&model.DebtPaymentModel{})).
		Where("debt_payments.debt_id = ? AND debt_payments.user_id = ?", debtID, userID).
		Order("debt_payments.paid_at DESC, debt_payments.created_at DESC").
		Find(&rows).Error
	if err != nil {
		return nil, debtPaymentErrors.wrap("list debt payments", err)
	}

	out := make([]domain.DebtPayment, 0, len(rows))
	for i := range rows {
		out = append(out, *rows[i].ToDomain())
	}
	return out, nil
}

func (r *debtRepository) GetPayment(ctx context.Context, id, debtID, userID uuid.UUID) (*domain.DebtPayment, error) {
	var row model.DebtPaymentModel
	err := paymentsWithWallet(dbFrom(ctx, r.db).Model(&model.DebtPaymentModel{})).
		Where("debt_payments.id = ? AND debt_payments.debt_id = ? AND debt_payments.user_id = ?", id, debtID, userID).
		Take(&row).Error
	if err != nil {
		return nil, debtPaymentErrors.wrap("get debt payment", err)
	}
	return row.ToDomain(), nil
}

func (r *debtRepository) CreatePayment(ctx context.Context, payment *domain.DebtPayment) error {
	payment.CreatedBy = domain.ActorFrom(ctx)

	row := model.DebtPaymentFromDomain(payment)
	if err := dbFrom(ctx, r.db).Create(&row).Error; err != nil {
		return debtPaymentErrors.wrap("create debt payment", err)
	}
	payment.CreatedAt = row.CreatedAt
	return nil
}

func (r *debtRepository) DeletePayment(ctx context.Context, id, debtID, userID uuid.UUID) error {
	result := dbFrom(ctx, r.db).
		Where("id = ? AND debt_id = ? AND user_id = ?", id, debtID, userID).
		Delete(&model.DebtPaymentModel{})
	if result.Error != nil {
		return debtPaymentErrors.wrap("delete debt payment", result.Error)
	}
	if result.RowsAffected == 0 {
		return debtPaymentErrors.wrap("delete debt payment", gorm.ErrRecordNotFound)
	}
	return nil
}

func (r *debtRepository) MonthlyMovements(ctx context.Context, userID uuid.UUID) ([]domain.WalletMovement, error) {
	var rows []domain.WalletMovement
	err := dbFrom(ctx, r.db).
		Raw(debtMonthlyMovements, map[string]any{"user": userID, "zone": homeZone}).
		Scan(&rows).Error
	if err != nil {
		return nil, debtErrors.wrap("monthly debt movements", err)
	}
	return rows, nil
}
