package domain

import (
	"context"
	"net"
	"time"

	"github.com/google/uuid"
)

type RequestMeta struct {
	IPAddress string
	UserAgent string
}

// NewRequestMeta normalizes the address to IPv4 where one exists.
func NewRequestMeta(ipAddress, userAgent string) RequestMeta {
	return RequestMeta{IPAddress: toIPv4(ipAddress), UserAgent: userAgent}
}

// toIPv4 prefers the IPv4 form, keeping a real IPv6 address as it is.
func toIPv4(address string) string {
	ip := net.ParseIP(address)
	if ip == nil {
		return address
	}
	if v4 := ip.To4(); v4 != nil {
		return v4.String()
	}
	if ip.IsLoopback() {
		return "127.0.0.1"
	}
	return ip.String()
}

type TokenPair struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int64 // seconds
}

type TokenClaims struct {
	UserID   uuid.UUID
	FullName string
	Email    string
	RoleID   uuid.UUID
	RoleName string
	IssuedAt time.Time // set on parse; ignored when generating
}

// ResetToken: short-lived grant handed out once an OTP checks out.
type ResetToken struct {
	Token     string
	ExpiresIn int64 // seconds
}

// TokenManager: port for token issuing & verification.
type TokenManager interface {
	GenerateAccessToken(claims TokenClaims) (token string, expiresIn int64, err error)
	GenerateRefreshToken(claims TokenClaims) (string, error)
	Verify(token string) (*TokenClaims, error)
	VerifyRefreshToken(token string) (*TokenClaims, error)
	GenerateResetToken(claims TokenClaims) (token string, expiresIn int64, err error)
	VerifyResetToken(token string) (*TokenClaims, error)
	// The challenge between a correct password and a correct second factor.
	GenerateTwoFactorToken(claims TokenClaims) (token string, expiresIn int64, err error)
	VerifyTwoFactorToken(token string) (*TokenClaims, error)
}

// PasswordHasher: port for password hashing.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) error
}

type RegisterInput struct {
	Email        string
	FullName     string
	Password     string
	BaseCurrency Currency // blank means DefaultBaseCurrency
}

// UpdateProfileInput: what an account may change about itself; its email and role are not here.
type UpdateProfileInput struct {
	FullName     *string
	BaseCurrency *Currency
}

type ChangePasswordInput struct {
	CurrentPassword string
	NewPassword     string
}

type LoginInput struct {
	Email    string
	Password string
	// TrustedDeviceToken: from an earlier "remember this device"; lets 2FA be skipped.
	TrustedDeviceToken string
}

// TwoFactorChallenge: the password was right; a second factor is still owed.
type TwoFactorChallenge struct {
	Token     string
	ExpiresIn int64 // seconds
}

// LoginResult carries either Tokens or a Challenge, never both.
type LoginResult struct {
	Tokens        *TokenPair
	Challenge     *TwoFactorChallenge
	TrustedDevice *TrustedDeviceGrant // set when the user asked to remember this device
}

type VerifyTwoFactorInput struct {
	ChallengeToken string
	Code           string // a TOTP code or a recovery code
	RememberDevice bool
}

type ForgotPasswordInput struct {
	Email string
}

type VerifyOTPResetPasswordInput struct {
	Email string
	OTP   string
}

type ResetPasswordInput struct {
	ResetToken         string
	NewPassword        string
	ConfirmNewPassword string
}

// Profile: what /auth/me answers -- who you are plus the sidebar you may see.
type Profile struct {
	User  User
	Menus []Menu
}

type AuthService interface {
	Register(ctx context.Context, input RegisterInput) (*User, error)
	Login(ctx context.Context, input LoginInput, meta RequestMeta) (*LoginResult, error)
	VerifyTwoFactor(ctx context.Context, input VerifyTwoFactorInput, meta RequestMeta) (*LoginResult, error)
	Refresh(ctx context.Context, refreshToken string) (*TokenPair, error)
	Me(ctx context.Context, userID uuid.UUID) (*Profile, error)
	UpdateProfile(ctx context.Context, userID uuid.UUID, input UpdateProfileInput) (*User, error)
	// ChangePassword ends every other session and returns a fresh pair for this one.
	ChangePassword(ctx context.Context, userID uuid.UUID, input ChangePasswordInput) (*TokenPair, error)
	ForgotPassword(ctx context.Context, input ForgotPasswordInput) error
	VerifyOTPResetPassword(ctx context.Context, input VerifyOTPResetPasswordInput) (*ResetToken, error)
	ResetPassword(ctx context.Context, input ResetPasswordInput) error
}
