package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/internal/repository/postgres/model"
)

// twoFactorErrors: a missing enrolment is a plain ErrNotFound; the service decides what it means.
var twoFactorErrors = resourceErrors{}

type twoFactorRepository struct {
	db *gorm.DB
}

// NewTwoFactorRepository returns an interface, not a concrete struct.
func NewTwoFactorRepository(db *gorm.DB) domain.TwoFactorRepository {
	return &twoFactorRepository{db: db}
}

func (r *twoFactorRepository) Get(ctx context.Context, userID uuid.UUID) (*domain.TwoFactor, error) {
	var row model.TwoFactorModel
	if err := dbFrom(ctx, r.db).Where("user_id = ?", userID).Take(&row).Error; err != nil {
		return nil, twoFactorErrors.wrap("get two-factor", err)
	}
	return row.ToDomain(), nil
}

// SavePending never overwrites an enabled enrolment: that takes Delete first.
func (r *twoFactorRepository) SavePending(ctx context.Context, userID uuid.UUID, secretEncrypted string) error {
	const q = `
		INSERT INTO user_two_factor (user_id, secret_encrypted, enabled_at, last_used_step)
		VALUES (?, ?, NULL, 0)
		ON CONFLICT (user_id) DO UPDATE
		   SET secret_encrypted = EXCLUDED.secret_encrypted, last_used_step = 0, updated_at = now()
		 WHERE user_two_factor.enabled_at IS NULL`

	result := dbFrom(ctx, r.db).Exec(q, userID, secretEncrypted)
	if result.Error != nil {
		return twoFactorErrors.wrap("save pending two-factor", result.Error)
	}
	if result.RowsAffected == 0 {
		return domain.ErrTwoFactorEnabled
	}
	return nil
}

func (r *twoFactorRepository) Enable(ctx context.Context, userID uuid.UUID, step int64) error {
	result := dbFrom(ctx, r.db).Exec(`
		UPDATE user_two_factor SET enabled_at = now(), last_used_step = ?, updated_at = now()
		 WHERE user_id = ? AND enabled_at IS NULL`, step, userID)
	if result.Error != nil {
		return twoFactorErrors.wrap("enable two-factor", result.Error)
	}
	if result.RowsAffected == 0 {
		return domain.ErrTwoFactorNoSetup
	}
	return nil
}

func (r *twoFactorRepository) Delete(ctx context.Context, userID uuid.UUID) error {
	db := dbFrom(ctx, r.db)
	for _, q := range []string{
		`DELETE FROM trusted_devices WHERE user_id = ?`,
		`DELETE FROM two_factor_recovery_codes WHERE user_id = ?`,
		`DELETE FROM user_two_factor WHERE user_id = ?`,
	} {
		if err := db.Exec(q, userID).Error; err != nil {
			return twoFactorErrors.wrap("delete two-factor", err)
		}
	}
	return nil
}

// ConsumeStep is one conditional UPDATE, so two requests cannot both spend a code.
func (r *twoFactorRepository) ConsumeStep(ctx context.Context, userID uuid.UUID, step int64) (bool, error) {
	result := dbFrom(ctx, r.db).Exec(`
		UPDATE user_two_factor SET last_used_step = ?, updated_at = now()
		 WHERE user_id = ? AND last_used_step < ?`, step, userID, step)
	if result.Error != nil {
		return false, twoFactorErrors.wrap("consume two-factor step", result.Error)
	}
	return result.RowsAffected == 1, nil
}

func (r *twoFactorRepository) ReplaceRecoveryCodes(ctx context.Context, userID uuid.UUID, hashes []string) error {
	db := dbFrom(ctx, r.db)
	if err := db.Exec(`DELETE FROM two_factor_recovery_codes WHERE user_id = ?`, userID).Error; err != nil {
		return twoFactorErrors.wrap("clear recovery codes", err)
	}

	rows := make([]model.RecoveryCodeModel, 0, len(hashes))
	for _, hash := range hashes {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("generate id: %w", err)
		}
		rows = append(rows, model.RecoveryCodeModel{ID: id, UserID: userID, CodeHash: hash})
	}
	if len(rows) == 0 {
		return nil
	}
	if err := db.Create(&rows).Error; err != nil {
		return twoFactorErrors.wrap("create recovery codes", err)
	}
	return nil
}

func (r *twoFactorRepository) ConsumeRecoveryCode(ctx context.Context, userID uuid.UUID, hash string) (bool, error) {
	result := dbFrom(ctx, r.db).Exec(`
		UPDATE two_factor_recovery_codes SET used_at = now()
		 WHERE user_id = ? AND code_hash = ? AND used_at IS NULL`, userID, hash)
	if result.Error != nil {
		return false, twoFactorErrors.wrap("consume recovery code", result.Error)
	}
	return result.RowsAffected == 1, nil
}

func (r *twoFactorRepository) CountRecoveryCodes(ctx context.Context, userID uuid.UUID) (int, error) {
	var count int64
	err := dbFrom(ctx, r.db).Model(&model.RecoveryCodeModel{}).
		Where("user_id = ? AND used_at IS NULL", userID).Count(&count).Error
	if err != nil {
		return 0, twoFactorErrors.wrap("count recovery codes", err)
	}
	return int(count), nil
}

func (r *twoFactorRepository) CreateTrustedDevice(ctx context.Context, device *domain.TrustedDevice) error {
	row := model.TrustedDeviceFromDomain(device)
	if err := dbFrom(ctx, r.db).Create(&row).Error; err != nil {
		return twoFactorErrors.wrap("create trusted device", err)
	}
	return nil
}

func (r *twoFactorRepository) TouchTrustedDevice(ctx context.Context, userID uuid.UUID, tokenHash string) (bool, error) {
	result := dbFrom(ctx, r.db).Exec(`
		UPDATE trusted_devices SET last_used_at = now()
		 WHERE user_id = ? AND token_hash = ? AND expires_at > ?`, userID, tokenHash, time.Now())
	if result.Error != nil {
		return false, twoFactorErrors.wrap("touch trusted device", result.Error)
	}
	return result.RowsAffected == 1, nil
}

func (r *twoFactorRepository) CountTrustedDevices(ctx context.Context, userID uuid.UUID) (int, error) {
	var count int64
	err := dbFrom(ctx, r.db).Model(&model.TrustedDeviceModel{}).
		Where("user_id = ? AND expires_at > ?", userID, time.Now()).Count(&count).Error
	if err != nil {
		return 0, twoFactorErrors.wrap("count trusted devices", err)
	}
	return int(count), nil
}

func (r *twoFactorRepository) DeleteTrustedDevices(ctx context.Context, userID uuid.UUID) error {
	if err := dbFrom(ctx, r.db).Exec(`DELETE FROM trusted_devices WHERE user_id = ?`, userID).Error; err != nil {
		return twoFactorErrors.wrap("delete trusted devices", err)
	}
	return nil
}
