package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/internal/mocks"
	"github.com/stevensuki/ledgerline-backend/internal/service"
)

func TestAuthService_Login(t *testing.T) {
	t.Parallel()

	user := &domain.User{
		ID:           uuid.New(),
		Email:        "budi@example.com",
		PasswordHash: "hashed",
		RoleID:       domain.RoleIDUser,
	}

	t.Run("logs in successfully", func(t *testing.T) {
		t.Parallel()

		repo := new(mocks.UserRepository)
		hasher := new(mocks.PasswordHasher)
		token := new(mocks.TokenManager)

		repo.On("GetByEmail", mock.Anything, user.Email).Return(user, nil)
		hasher.On("Compare", "hashed", "Rahasia123!").Return(nil)
		token.On("GenerateAccessToken", mock.AnythingOfType("domain.TokenClaims")).Return("access", 900, nil)
		token.On("GenerateRefreshToken", mock.AnythingOfType("domain.TokenClaims")).Return("refresh", nil)
		twoFactor := new(mocks.TwoFactorService)
		twoFactor.On("IsEnabled", mock.Anything, user.ID).Return(false, nil)

		result, err := service.NewAuthService(repo, hasher, token, new(mocks.Mailer), new(mocks.OTPGenerator), new(mocks.PasswordResetTokenRepository), new(mocks.MenuRepository), new(mocks.TxManager), 10*time.Minute, new(mocks.AuditLogRepository), twoFactor).
			Login(context.Background(), domain.LoginInput{Email: "Budi@example.com", Password: "Rahasia123!"}, domain.RequestMeta{})

		require.NoError(t, err)
		require.Nil(t, result.Challenge)
		assert.Equal(t, "access", result.Tokens.AccessToken)
		assert.Equal(t, "refresh", result.Tokens.RefreshToken)
		assert.EqualValues(t, 900, result.Tokens.ExpiresIn)
	})

	t.Run("a wrong password still returns ErrInvalidCredentials", func(t *testing.T) {
		t.Parallel()

		repo := new(mocks.UserRepository)
		hasher := new(mocks.PasswordHasher)

		repo.On("GetByEmail", mock.Anything, user.Email).Return(user, nil)
		hasher.On("Compare", "hashed", "wrong-password").Return(bcrypt.ErrMismatchedHashAndPassword)

		_, err := service.NewAuthService(repo, hasher, new(mocks.TokenManager), new(mocks.Mailer), new(mocks.OTPGenerator), new(mocks.PasswordResetTokenRepository), new(mocks.MenuRepository), new(mocks.TxManager), 10*time.Minute, new(mocks.AuditLogRepository), new(mocks.TwoFactorService)).
			Login(context.Background(), domain.LoginInput{Email: user.Email, Password: "wrong-password"}, domain.RequestMeta{})

		require.ErrorIs(t, err, domain.ErrInvalidCredentials)
	})

	t.Run("an unregistered email is not disclosed", func(t *testing.T) {
		t.Parallel()

		repo := new(mocks.UserRepository)
		repo.On("GetByEmail", mock.Anything, "hantu@example.com").Return(nil, domain.ErrNotFound)

		_, err := service.NewAuthService(repo, new(mocks.PasswordHasher), new(mocks.TokenManager), new(mocks.Mailer), new(mocks.OTPGenerator), new(mocks.PasswordResetTokenRepository), new(mocks.MenuRepository), new(mocks.TxManager), 10*time.Minute, new(mocks.AuditLogRepository), new(mocks.TwoFactorService)).
			Login(context.Background(), domain.LoginInput{Email: "hantu@example.com", Password: "Rahasia123!"}, domain.RequestMeta{})

		require.ErrorIs(t, err, domain.ErrInvalidCredentials)
	})
}

func TestAuthService_Refresh(t *testing.T) {
	t.Parallel()

	user := &domain.User{ID: uuid.New(), Email: "budi@example.com", RoleID: domain.RoleIDUser}

	t.Run("a valid refresh token issues a new pair", func(t *testing.T) {
		t.Parallel()

		repo := new(mocks.UserRepository)
		token := new(mocks.TokenManager)

		token.On("VerifyRefreshToken", "refresh-token").
			Return(&domain.TokenClaims{UserID: user.ID, Email: user.Email, RoleID: user.RoleID}, nil)
		repo.On("GetByID", mock.Anything, user.ID).Return(user, nil)
		token.On("GenerateAccessToken", mock.AnythingOfType("domain.TokenClaims")).Return("new-access", 900, nil)
		token.On("GenerateRefreshToken", mock.AnythingOfType("domain.TokenClaims")).Return("new-refresh", nil)

		pair, err := service.NewAuthService(repo, new(mocks.PasswordHasher), token, new(mocks.Mailer), new(mocks.OTPGenerator), new(mocks.PasswordResetTokenRepository), new(mocks.MenuRepository), new(mocks.TxManager), 10*time.Minute, new(mocks.AuditLogRepository), new(mocks.TwoFactorService)).
			Refresh(context.Background(), "refresh-token")

		require.NoError(t, err)
		assert.Equal(t, "new-access", pair.AccessToken)
	})

	t.Run("an expired token is rejected", func(t *testing.T) {
		t.Parallel()

		token := new(mocks.TokenManager)
		token.On("VerifyRefreshToken", "expired").Return(nil, domain.ErrTokenExpired)

		_, err := service.NewAuthService(new(mocks.UserRepository), new(mocks.PasswordHasher), token, new(mocks.Mailer), new(mocks.OTPGenerator), new(mocks.PasswordResetTokenRepository), new(mocks.MenuRepository), new(mocks.TxManager), 10*time.Minute, new(mocks.AuditLogRepository), new(mocks.TwoFactorService)).
			Refresh(context.Background(), "expired")

		require.ErrorIs(t, err, domain.ErrTokenExpired)
	})
}

func TestAuthService_LoginWithTwoFactor(t *testing.T) {
	t.Parallel()

	user := &domain.User{
		ID:           uuid.New(),
		Email:        "budi@example.com",
		PasswordHash: "hashed",
		RoleID:       domain.RoleIDUser,
	}

	newService := func(repo *mocks.UserRepository, hasher *mocks.PasswordHasher, token *mocks.TokenManager, twoFactor *mocks.TwoFactorService) domain.AuthService {
		return service.NewAuthService(repo, hasher, token, new(mocks.Mailer), new(mocks.OTPGenerator), new(mocks.PasswordResetTokenRepository), new(mocks.MenuRepository), new(mocks.TxManager), 10*time.Minute, new(mocks.AuditLogRepository), twoFactor)
	}

	t.Run("a right password on a 2FA account returns a challenge, not tokens", func(t *testing.T) {
		t.Parallel()

		repo, hasher, token, twoFactor := new(mocks.UserRepository), new(mocks.PasswordHasher), new(mocks.TokenManager), new(mocks.TwoFactorService)
		repo.On("GetByEmail", mock.Anything, user.Email).Return(user, nil)
		hasher.On("Compare", "hashed", "Rahasia123!").Return(nil)
		twoFactor.On("IsEnabled", mock.Anything, user.ID).Return(true, nil)
		twoFactor.On("IsTrustedDevice", mock.Anything, user.ID, "").Return(false, nil)
		token.On("GenerateTwoFactorToken", mock.AnythingOfType("domain.TokenClaims")).Return("challenge", 300, nil)

		result, err := newService(repo, hasher, token, twoFactor).
			Login(context.Background(), domain.LoginInput{Email: user.Email, Password: "Rahasia123!"}, domain.RequestMeta{})

		require.NoError(t, err)
		assert.Nil(t, result.Tokens)
		require.NotNil(t, result.Challenge)
		assert.Equal(t, "challenge", result.Challenge.Token)
		token.AssertNotCalled(t, "GenerateAccessToken", mock.Anything)
	})

	t.Run("a trusted device skips the second step", func(t *testing.T) {
		t.Parallel()

		repo, hasher, token, twoFactor := new(mocks.UserRepository), new(mocks.PasswordHasher), new(mocks.TokenManager), new(mocks.TwoFactorService)
		repo.On("GetByEmail", mock.Anything, user.Email).Return(user, nil)
		hasher.On("Compare", "hashed", "Rahasia123!").Return(nil)
		twoFactor.On("IsEnabled", mock.Anything, user.ID).Return(true, nil)
		twoFactor.On("IsTrustedDevice", mock.Anything, user.ID, "device-token").Return(true, nil)
		token.On("GenerateAccessToken", mock.AnythingOfType("domain.TokenClaims")).Return("access", 900, nil)
		token.On("GenerateRefreshToken", mock.AnythingOfType("domain.TokenClaims")).Return("refresh", nil)

		result, err := newService(repo, hasher, token, twoFactor).
			Login(context.Background(), domain.LoginInput{Email: user.Email, Password: "Rahasia123!", TrustedDeviceToken: "device-token"}, domain.RequestMeta{})

		require.NoError(t, err)
		assert.Nil(t, result.Challenge)
		assert.Equal(t, "access", result.Tokens.AccessToken)
	})

	t.Run("the right code completes the sign-in and can remember the device", func(t *testing.T) {
		t.Parallel()

		repo, token, twoFactor := new(mocks.UserRepository), new(mocks.TokenManager), new(mocks.TwoFactorService)
		token.On("VerifyTwoFactorToken", "challenge").
			Return(&domain.TokenClaims{UserID: user.ID, IssuedAt: time.Now()}, nil)
		repo.On("GetByID", mock.Anything, user.ID).Return(user, nil)
		twoFactor.On("VerifyCode", mock.Anything, user.ID, "123456").Return(domain.TwoFactorMethodTOTP, nil)
		twoFactor.On("TrustDevice", mock.Anything, user.ID, "agent").
			Return(&domain.TrustedDeviceGrant{Token: "device-token"}, nil)
		token.On("GenerateAccessToken", mock.AnythingOfType("domain.TokenClaims")).Return("access", 900, nil)
		token.On("GenerateRefreshToken", mock.AnythingOfType("domain.TokenClaims")).Return("refresh", nil)

		result, err := newService(repo, new(mocks.PasswordHasher), token, twoFactor).
			VerifyTwoFactor(context.Background(),
				domain.VerifyTwoFactorInput{ChallengeToken: "challenge", Code: "123456", RememberDevice: true},
				domain.RequestMeta{UserAgent: "agent"})

		require.NoError(t, err)
		assert.Equal(t, "access", result.Tokens.AccessToken)
		require.NotNil(t, result.TrustedDevice)
		assert.Equal(t, "device-token", result.TrustedDevice.Token)
	})

	t.Run("a wrong code counts toward the lock", func(t *testing.T) {
		t.Parallel()

		repo, token, twoFactor := new(mocks.UserRepository), new(mocks.TokenManager), new(mocks.TwoFactorService)
		token.On("VerifyTwoFactorToken", "challenge").
			Return(&domain.TokenClaims{UserID: user.ID, IssuedAt: time.Now()}, nil)
		repo.On("GetByID", mock.Anything, user.ID).Return(user, nil)
		twoFactor.On("VerifyCode", mock.Anything, user.ID, "000000").Return(domain.TwoFactorMethod(""), domain.ErrTwoFactorInvalid)
		repo.On("IncrementFailedLogin", mock.Anything, user.ID).Return(2, nil)

		_, err := newService(repo, new(mocks.PasswordHasher), token, twoFactor).
			VerifyTwoFactor(context.Background(),
				domain.VerifyTwoFactorInput{ChallengeToken: "challenge", Code: "000000"}, domain.RequestMeta{})

		require.ErrorIs(t, err, domain.ErrTwoFactorInvalid)
		repo.AssertCalled(t, "IncrementFailedLogin", mock.Anything, user.ID)
	})

	t.Run("the fifth wrong code locks the account", func(t *testing.T) {
		t.Parallel()

		repo, token, twoFactor := new(mocks.UserRepository), new(mocks.TokenManager), new(mocks.TwoFactorService)
		token.On("VerifyTwoFactorToken", "challenge").
			Return(&domain.TokenClaims{UserID: user.ID, IssuedAt: time.Now()}, nil)
		repo.On("GetByID", mock.Anything, user.ID).Return(user, nil)
		twoFactor.On("VerifyCode", mock.Anything, user.ID, "000000").Return(domain.TwoFactorMethod(""), domain.ErrTwoFactorInvalid)
		repo.On("IncrementFailedLogin", mock.Anything, user.ID).Return(5, nil)
		repo.On("LockUntil", mock.Anything, user.ID, mock.AnythingOfType("time.Time")).Return(nil)

		_, err := newService(repo, new(mocks.PasswordHasher), token, twoFactor).
			VerifyTwoFactor(context.Background(),
				domain.VerifyTwoFactorInput{ChallengeToken: "challenge", Code: "000000"}, domain.RequestMeta{})

		require.ErrorIs(t, err, domain.ErrAccountLocked)
	})

	t.Run("a challenge older than the last password change is void", func(t *testing.T) {
		t.Parallel()

		changed := &domain.User{ID: user.ID, Email: user.Email, PasswordChangedAt: time.Now()}
		repo, token := new(mocks.UserRepository), new(mocks.TokenManager)
		token.On("VerifyTwoFactorToken", "challenge").
			Return(&domain.TokenClaims{UserID: user.ID, IssuedAt: time.Now().Add(-time.Hour)}, nil)
		repo.On("GetByID", mock.Anything, user.ID).Return(changed, nil)

		_, err := newService(repo, new(mocks.PasswordHasher), token, new(mocks.TwoFactorService)).
			VerifyTwoFactor(context.Background(),
				domain.VerifyTwoFactorInput{ChallengeToken: "challenge", Code: "123456"}, domain.RequestMeta{})

		require.ErrorIs(t, err, domain.ErrTokenInvalid)
	})
}
