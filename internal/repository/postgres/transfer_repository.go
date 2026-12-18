package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/internal/repository/postgres/model"
)

const transferOrder = "transfers.occurred_at DESC, transfers.id DESC"

type transferRepository struct {
	db *gorm.DB
}

func NewTransferRepository(db *gorm.DB) domain.TransferRepository {
	return &transferRepository{db: db}
}

// withWallets: both names joined in; a removed wallet keeps its name on what it took part in.
func withWallets(query *gorm.DB) *gorm.DB {
	return query.
		Select("transfers.*, source.name AS from_wallet_name, target.name AS to_wallet_name").
		Joins("JOIN wallets source ON source.id = transfers.from_wallet_id").
		Joins("JOIN wallets target ON target.id = transfers.to_wallet_id")
}

func (r *transferRepository) List(
	ctx context.Context, userID uuid.UUID, filter domain.TransferFilter,
) ([]domain.Transfer, int, error) {
	query := dbFrom(ctx, r.db).Model(&model.TransferModel{}).Where("transfers.user_id = ?", userID)
	if filter.WalletID != nil {
		query = query.Where("(transfers.from_wallet_id = ? OR transfers.to_wallet_id = ?)",
			*filter.WalletID, *filter.WalletID)
	}
	if filter.OccurredFrom != nil {
		query = query.Where("transfers.occurred_at >= ?", *filter.OccurredFrom)
	}
	if filter.OccurredTo != nil {
		query = query.Where("transfers.occurred_at <= ?", *filter.OccurredTo)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, transferErrors.wrap("count transfers", err)
	}
	if total == 0 {
		return []domain.Transfer{}, 0, nil
	}

	var rows []model.TransferModel
	err := withWallets(query).Order(transferOrder).Limit(filter.Limit).Offset(filter.Offset).Find(&rows).Error
	if err != nil {
		return nil, 0, transferErrors.wrap("list transfers", err)
	}
	return model.TransfersToDomain(rows), int(total), nil
}

// GetByID always includes user_id so other users cannot reach this data.
func (r *transferRepository) GetByID(ctx context.Context, id, userID uuid.UUID) (*domain.Transfer, error) {
	var row model.TransferModel
	err := withWallets(dbFrom(ctx, r.db).Model(&model.TransferModel{})).
		Where("transfers.id = ? AND transfers.user_id = ?", id, userID).
		Take(&row).Error
	if err != nil {
		return nil, transferErrors.wrap("get transfer", err)
	}
	return row.ToDomain(), nil
}

func (r *transferRepository) Create(ctx context.Context, transfer *domain.Transfer) error {
	actor := domain.ActorFrom(ctx)
	transfer.CreatedBy, transfer.UpdatedBy = actor, actor

	row := model.TransferFromDomain(transfer)
	if err := dbFrom(ctx, r.db).Create(&row).Error; err != nil {
		return transferErrors.wrap("create transfer", err)
	}
	transfer.CreatedAt, transfer.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

func (r *transferRepository) Update(ctx context.Context, transfer *domain.Transfer) error {
	transfer.UpdatedBy = domain.ActorFrom(ctx)
	transfer.UpdatedAt = time.Now()

	result := dbFrom(ctx, r.db).Model(&model.TransferModel{}).
		Where("id = ? AND user_id = ?", transfer.ID, transfer.UserID).
		Updates(map[string]any{
			"from_wallet_id": transfer.FromWalletID,
			"to_wallet_id":   transfer.ToWalletID,
			"amount_out":     transfer.AmountOut,
			"currency_out":   string(transfer.CurrencyOut),
			"amount_in":      transfer.AmountIn,
			"currency_in":    string(transfer.CurrencyIn),
			"note":           transfer.Note,
			"occurred_at":    transfer.OccurredAt,
			"updated_at":     transfer.UpdatedAt,
			"updated_by":     transfer.UpdatedBy,
		})
	if result.Error != nil {
		return transferErrors.wrap("update transfer", result.Error)
	}
	if result.RowsAffected == 0 {
		return transferErrors.wrap("update transfer", gorm.ErrRecordNotFound)
	}
	return nil
}

// Delete: soft delete stamped with who did it, in one statement.
func (r *transferRepository) Delete(ctx context.Context, id, userID uuid.UUID) error {
	result := dbFrom(ctx, r.db).
		Model(&model.TransferModel{}).
		Where("id = ? AND user_id = ?", id, userID).
		UpdateColumns(map[string]any{
			"deleted_at": time.Now(),
			"deleted_by": domain.ActorFrom(ctx),
		})
	if result.Error != nil {
		return transferErrors.wrap("delete transfer", result.Error)
	}
	if result.RowsAffected == 0 {
		return transferErrors.wrap("delete transfer", gorm.ErrRecordNotFound)
	}
	return nil
}
