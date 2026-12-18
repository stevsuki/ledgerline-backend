package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

const (
	// recoveryCodeCount codes are issued at a time, each usable once.
	recoveryCodeCount = 10
	// recoveryCodeLength characters, shown as two halves: ABCDE-FGHJK (~50 bits).
	recoveryCodeLength = 10
	// recoveryAlphabet leaves out 0/O and 1/I/L, which are misread when typed back.
	recoveryAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
	// trustedDeviceTokenBytes of randomness in a "remember this device" token.
	trustedDeviceTokenBytes = 32
	totpCodeLength          = 6
)

// twoFactorSetting is the setting name the audit log shows.
const twoFactorSetting = "Two-factor authentication"

type twoFactorService struct {
	repo             domain.TwoFactorRepository
	userRepo         domain.UserRepository
	hasher           domain.PasswordHasher
	totp             domain.TOTP
	box              domain.SecretBox
	tx               domain.TxManager
	auditLogRepo     domain.AuditLogRepository
	issuer           string
	trustedDeviceTTL time.Duration
	now              func() time.Time
}

func NewTwoFactorService(
	repo domain.TwoFactorRepository,
	userRepo domain.UserRepository,
	hasher domain.PasswordHasher,
	totp domain.TOTP,
	box domain.SecretBox,
	tx domain.TxManager,
	auditLogRepo domain.AuditLogRepository,
	issuer string,
	trustedDeviceTTL time.Duration,
) domain.TwoFactorService {
	return &twoFactorService{
		repo: repo, userRepo: userRepo, hasher: hasher, totp: totp, box: box, tx: tx,
		auditLogRepo: auditLogRepo, issuer: issuer, trustedDeviceTTL: trustedDeviceTTL, now: time.Now,
	}
}

/* ── settings ─────────────────────────────────────────────────────────── */

func (s *twoFactorService) Status(ctx context.Context, userID uuid.UUID) (*domain.TwoFactorStatus, error) {
	enrolment, err := s.enrolment(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !enrolment.Enabled() {
		return &domain.TwoFactorStatus{}, nil
	}

	remaining, err := s.repo.CountRecoveryCodes(ctx, userID)
	if err != nil {
		return nil, err
	}
	devices, err := s.repo.CountTrustedDevices(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &domain.TwoFactorStatus{
		Enabled:                true,
		EnabledAt:              enrolment.EnabledAt,
		RecoveryCodesRemaining: remaining,
		TrustedDevices:         devices,
	}, nil
}

func (s *twoFactorService) BeginSetup(ctx context.Context, userID uuid.UUID, password string) (*domain.TwoFactorSetup, error) {
	user, err := s.checkPassword(ctx, userID, password)
	if err != nil {
		return nil, err
	}

	enrolment, err := s.enrolment(ctx, userID)
	if err != nil {
		return nil, err
	}
	if enrolment.Enabled() {
		return nil, domain.ErrTwoFactorEnabled
	}

	secret, err := s.totp.GenerateSecret()
	if err != nil {
		return nil, fmt.Errorf("generate totp secret: %w", err)
	}
	sealed, err := s.box.Seal(secret)
	if err != nil {
		return nil, fmt.Errorf("encrypt totp secret: %w", err)
	}
	if err := s.repo.SavePending(ctx, userID, sealed); err != nil {
		return nil, err
	}

	return &domain.TwoFactorSetup{
		Secret:     secret,
		OTPAuthURI: s.totp.URI(secret, user.Email, s.issuer),
	}, nil
}

func (s *twoFactorService) Enable(ctx context.Context, userID uuid.UUID, code string) ([]string, error) {
	enrolment, err := s.enrolment(ctx, userID)
	if err != nil {
		return nil, err
	}
	if enrolment == nil {
		return nil, domain.ErrTwoFactorNoSetup
	}
	if enrolment.Enabled() {
		return nil, domain.ErrTwoFactorEnabled
	}

	step, ok, err := s.checkTOTP(enrolment, code)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domain.ErrTwoFactorInvalid
	}

	codes, hashes, err := newRecoveryCodes()
	if err != nil {
		return nil, err
	}

	err = s.tx.Do(ctx, func(ctx context.Context) error {
		if err := s.repo.Enable(ctx, userID, step); err != nil {
			return err
		}
		return s.repo.ReplaceRecoveryCodes(ctx, userID, hashes)
	})
	if err != nil {
		return nil, err
	}

	s.audit(ctx, userID, "auth.2fa.enable", true)
	return codes, nil
}

func (s *twoFactorService) Disable(ctx context.Context, userID uuid.UUID, password, code string) error {
	if _, err := s.checkPassword(ctx, userID, password); err != nil {
		return err
	}
	if _, err := s.VerifyCode(ctx, userID, code); err != nil {
		return err
	}

	if err := s.tx.Do(ctx, func(ctx context.Context) error {
		return s.repo.Delete(ctx, userID)
	}); err != nil {
		return err
	}

	s.audit(ctx, userID, "auth.2fa.disable", false)
	return nil
}

func (s *twoFactorService) RegenerateRecoveryCodes(ctx context.Context, userID uuid.UUID, password, code string) ([]string, error) {
	if _, err := s.checkPassword(ctx, userID, password); err != nil {
		return nil, err
	}
	if _, err := s.VerifyCode(ctx, userID, code); err != nil {
		return nil, err
	}

	codes, hashes, err := newRecoveryCodes()
	if err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceRecoveryCodes(ctx, userID, hashes); err != nil {
		return nil, err
	}

	s.audit(ctx, userID, "auth.2fa.recovery_codes", true)
	return codes, nil
}

func (s *twoFactorService) ForgetTrustedDevices(ctx context.Context, userID uuid.UUID) error {
	return s.repo.DeleteTrustedDevices(ctx, userID)
}

/* ── sign-in ──────────────────────────────────────────────────────────── */

func (s *twoFactorService) IsEnabled(ctx context.Context, userID uuid.UUID) (bool, error) {
	enrolment, err := s.enrolment(ctx, userID)
	if err != nil {
		return false, err
	}
	return enrolment.Enabled(), nil
}

// VerifyCode accepts either a 6-digit TOTP code or an unused recovery code.
func (s *twoFactorService) VerifyCode(ctx context.Context, userID uuid.UUID, code string) (domain.TwoFactorMethod, error) {
	enrolment, err := s.enrolment(ctx, userID)
	if err != nil {
		return "", err
	}
	if !enrolment.Enabled() {
		return "", domain.ErrTwoFactorDisabled
	}

	normalized := normalizeCode(code)
	if len(normalized) == totpCodeLength && isDigits(normalized) {
		step, ok, err := s.checkTOTP(enrolment, normalized)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", domain.ErrTwoFactorInvalid
		}
		// A code already used to sign in may not be used again.
		fresh, err := s.repo.ConsumeStep(ctx, userID, step)
		if err != nil {
			return "", err
		}
		if !fresh {
			return "", domain.ErrTwoFactorInvalid
		}
		return domain.TwoFactorMethodTOTP, nil
	}

	if len(normalized) != recoveryCodeLength {
		return "", domain.ErrTwoFactorInvalid
	}
	used, err := s.repo.ConsumeRecoveryCode(ctx, userID, hashToken(normalized))
	if err != nil {
		return "", err
	}
	if !used {
		return "", domain.ErrTwoFactorInvalid
	}
	return domain.TwoFactorMethodRecoveryCode, nil
}

func (s *twoFactorService) IsTrustedDevice(ctx context.Context, userID uuid.UUID, token string) (bool, error) {
	if token == "" {
		return false, nil
	}
	return s.repo.TouchTrustedDevice(ctx, userID, hashToken(token))
}

func (s *twoFactorService) TrustDevice(ctx context.Context, userID uuid.UUID, userAgent string) (*domain.TrustedDeviceGrant, error) {
	raw := make([]byte, trustedDeviceTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return nil, fmt.Errorf("read random: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)

	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generate id: %w", err)
	}
	expiresAt := s.now().Add(s.trustedDeviceTTL)
	if err := s.repo.CreateTrustedDevice(ctx, &domain.TrustedDevice{
		ID:        id,
		UserID:    userID,
		TokenHash: hashToken(token),
		UserAgent: userAgent,
		ExpiresAt: expiresAt,
	}); err != nil {
		return nil, err
	}
	return &domain.TrustedDeviceGrant{Token: token, ExpiresAt: expiresAt}, nil
}

/* ── helpers ──────────────────────────────────────────────────────────── */

// enrolment returns nil, not an error, for an account that never started setup.
func (s *twoFactorService) enrolment(ctx context.Context, userID uuid.UUID) (*domain.TwoFactor, error) {
	enrolment, err := s.repo.Get(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, nil //nolint:nilnil // no enrolment is a normal state
		}
		return nil, err
	}
	return enrolment, nil
}

func (s *twoFactorService) checkTOTP(enrolment *domain.TwoFactor, code string) (int64, bool, error) {
	secret, err := s.box.Open(enrolment.SecretEncrypted)
	if err != nil {
		return 0, false, fmt.Errorf("decrypt totp secret: %w", err)
	}
	step, ok := s.totp.Validate(secret, normalizeCode(code), s.now())
	return step, ok, nil
}

func (s *twoFactorService) checkPassword(ctx context.Context, userID uuid.UUID, password string) (*domain.User, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if err := s.hasher.Compare(user.PasswordHash, password); err != nil {
		return nil, domain.ErrWrongPassword
	}
	return user, nil
}

func (s *twoFactorService) audit(ctx context.Context, userID uuid.UUID, action string, enabled bool) {
	entry := &domain.AuditLog{
		UserID:   userID,
		Action:   action,
		Status:   domain.AuditStatusSuccess,
		Severity: domain.AuditSeverityWarning,
		Module:   domain.AuditModuleSettings,
	}
	if user, err := s.userRepo.GetByID(ctx, userID); err == nil {
		entry.UserFullName, entry.RoleName = user.FullName, user.RoleName
	}
	detail := domain.NewSettingChangeDetail(twoFactorSetting)
	detail.Enabled = &enabled
	entry.Details = detail
	recordAudit(ctx, s.auditLogRepo, entry)
}

// newRecoveryCodes returns the codes to show once, and the hashes to store.
func newRecoveryCodes() (codes, hashes []string, err error) {
	codes = make([]string, 0, recoveryCodeCount)
	hashes = make([]string, 0, recoveryCodeCount)
	raw := make([]byte, recoveryCodeLength)

	for range recoveryCodeCount {
		if _, err := rand.Read(raw); err != nil {
			return nil, nil, fmt.Errorf("read random: %w", err)
		}
		var b strings.Builder
		for _, v := range raw {
			b.WriteByte(recoveryAlphabet[int(v)%len(recoveryAlphabet)])
		}
		code := b.String()
		half := recoveryCodeLength / 2
		codes = append(codes, code[:half]+"-"+code[half:])
		hashes = append(hashes, hashToken(code))
	}
	return codes, hashes, nil
}

// normalizeCode drops spaces and dashes and upper-cases, so "abcde-fghjk" matches.
func normalizeCode(code string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(code)))
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// hashToken: SHA-256 is enough here; the inputs are random, not chosen by people.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
