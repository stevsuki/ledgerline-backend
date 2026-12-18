package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// TwoFactor: an account's TOTP enrolment. EnabledAt nil means setup is still pending.
type TwoFactor struct {
	UserID          uuid.UUID
	SecretEncrypted string
	EnabledAt       *time.Time
	LastUsedStep    int64
}

func (t *TwoFactor) Enabled() bool { return t != nil && t.EnabledAt != nil }

// TrustedDevice: a browser allowed to skip the second step until ExpiresAt.
type TrustedDevice struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	UserAgent string
	ExpiresAt time.Time
}

// TwoFactorMethod: which second factor a sign-in was completed with.
type TwoFactorMethod string

const (
	TwoFactorMethodTOTP         TwoFactorMethod = "totp"
	TwoFactorMethodRecoveryCode TwoFactorMethod = "recovery_code"
)

// TwoFactorStatus: what the settings screen shows.
type TwoFactorStatus struct {
	Enabled                bool
	EnabledAt              *time.Time
	RecoveryCodesRemaining int
	TrustedDevices         int
}

// TwoFactorSetup: the secret to scan, handed out once at the start of setup.
type TwoFactorSetup struct {
	Secret     string
	OTPAuthURI string
}

// TrustedDeviceGrant: the token the browser keeps to skip the second step.
type TrustedDeviceGrant struct {
	Token     string
	ExpiresAt time.Time
}

// TOTP: port for time-based one-time passwords (RFC 6238).
type TOTP interface {
	GenerateSecret() (string, error)
	URI(secret, account, issuer string) string
	// Validate returns the time step the code belongs to, for replay protection.
	Validate(secret, code string, at time.Time) (step int64, ok bool)
}

// SecretBox: port for reversible encryption of values stored at rest.
type SecretBox interface {
	Seal(plain string) (string, error)
	Open(sealed string) (string, error)
}

// TwoFactorRepository: port to storage for enrolments, recovery codes and trusted devices.
type TwoFactorRepository interface {
	// Get returns ErrNotFound when the account has never started setup.
	Get(ctx context.Context, userID uuid.UUID) (*TwoFactor, error)
	// SavePending stores a new secret not yet enabled, replacing any pending one.
	SavePending(ctx context.Context, userID uuid.UUID, secretEncrypted string) error
	Enable(ctx context.Context, userID uuid.UUID, step int64) error
	// Delete removes the enrolment, its recovery codes and trusted devices.
	Delete(ctx context.Context, userID uuid.UUID) error
	// ConsumeStep records step as used; false if it (or a later one) already was.
	ConsumeStep(ctx context.Context, userID uuid.UUID, step int64) (bool, error)

	ReplaceRecoveryCodes(ctx context.Context, userID uuid.UUID, hashes []string) error
	// ConsumeRecoveryCode marks an unused code as used; false if there was none.
	ConsumeRecoveryCode(ctx context.Context, userID uuid.UUID, hash string) (bool, error)
	CountRecoveryCodes(ctx context.Context, userID uuid.UUID) (int, error)

	CreateTrustedDevice(ctx context.Context, device *TrustedDevice) error
	// TouchTrustedDevice reports whether an unexpired device matches, and stamps its use.
	TouchTrustedDevice(ctx context.Context, userID uuid.UUID, tokenHash string) (bool, error)
	CountTrustedDevices(ctx context.Context, userID uuid.UUID) (int, error)
	DeleteTrustedDevices(ctx context.Context, userID uuid.UUID) error
}

// TwoFactorService: the second factor, both for the settings screen and for sign-in.
type TwoFactorService interface {
	Status(ctx context.Context, userID uuid.UUID) (*TwoFactorStatus, error)
	BeginSetup(ctx context.Context, userID uuid.UUID, password string) (*TwoFactorSetup, error)
	// Enable proves the pending secret and returns the recovery codes, shown once.
	Enable(ctx context.Context, userID uuid.UUID, code string) ([]string, error)
	Disable(ctx context.Context, userID uuid.UUID, password, code string) error
	RegenerateRecoveryCodes(ctx context.Context, userID uuid.UUID, password, code string) ([]string, error)
	ForgetTrustedDevices(ctx context.Context, userID uuid.UUID) error

	// Used by sign-in.
	IsEnabled(ctx context.Context, userID uuid.UUID) (bool, error)
	VerifyCode(ctx context.Context, userID uuid.UUID, code string) (TwoFactorMethod, error)
	IsTrustedDevice(ctx context.Context, userID uuid.UUID, token string) (bool, error)
	TrustDevice(ctx context.Context, userID uuid.UUID, userAgent string) (*TrustedDeviceGrant, error)
}
