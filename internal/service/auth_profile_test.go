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

func newProfileService(repo *mocks.UserRepository, hasher *mocks.PasswordHasher, token *mocks.TokenManager) domain.AuthService {
	return service.NewAuthService(repo, hasher, token, new(mocks.Mailer), new(mocks.OTPGenerator),
		new(mocks.PasswordResetTokenRepository), new(mocks.MenuRepository), new(mocks.TxManager),
		10*time.Minute, new(mocks.AuditLogRepository), new(mocks.TwoFactorService))
}

func TestAuthService_RegisterBaseCurrency(t *testing.T) {
	t.Parallel()

	for input, want := range map[domain.Currency]domain.Currency{
		"":                 domain.CurrencyIDR,
		domain.CurrencyUSD: domain.CurrencyUSD,
	} {
		repo, hasher := new(mocks.UserRepository), new(mocks.PasswordHasher)
		repo.On("ExistsByEmail", mock.Anything, "budi@example.com").Return(false, nil)
		repo.On("Create", mock.Anything, mock.Anything).Return(nil)
		hasher.On("Hash", "Rahasia123!").Return("hashed", nil)

		user, err := newProfileService(repo, hasher, new(mocks.TokenManager)).Register(context.Background(),
			domain.RegisterInput{Email: "budi@example.com", FullName: "Budi", Password: "Rahasia123!", BaseCurrency: input})
		require.NoError(t, err)
		assert.Equal(t, want, user.BaseCurrency)
	}

	_, err := newProfileService(new(mocks.UserRepository), new(mocks.PasswordHasher), new(mocks.TokenManager)).
		Register(context.Background(), domain.RegisterInput{Email: "budi@example.com", BaseCurrency: "EUR"})
	failure, ok := domain.AsError(err)
	require.True(t, ok)
	assert.Equal(t, domain.CodeUserInvalidCurrency, failure.Code)
}

func TestAuthService_UpdateProfile(t *testing.T) {
	t.Parallel()

	userID := uuid.New()
	name, blank := " Budi Santoso ", "   "
	usd, euro := domain.CurrencyUSD, domain.Currency("EUR")

	cases := []struct {
		name     string
		input    domain.UpdateProfileInput
		wantCode string
		wantName string
		wantBase domain.Currency
	}{
		{"a field left out is left alone", domain.UpdateProfileInput{BaseCurrency: &usd}, "", "Budi", usd},
		{"the name is trimmed", domain.UpdateProfileInput{FullName: &name}, "", "Budi Santoso", domain.CurrencyIDR},
		{"a blank name", domain.UpdateProfileInput{FullName: &blank}, domain.CodeUserInvalidData, "", ""},
		{"a currency the app does not hold", domain.UpdateProfileInput{BaseCurrency: &euro}, domain.CodeUserInvalidCurrency, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			repo := new(mocks.UserRepository)
			repo.On("GetByID", mock.Anything, userID).
				Return(&domain.User{ID: userID, FullName: "Budi", BaseCurrency: domain.CurrencyIDR}, nil)
			repo.On("Update", mock.Anything, mock.Anything).Return(nil)

			user, err := newProfileService(repo, new(mocks.PasswordHasher), new(mocks.TokenManager)).
				UpdateProfile(context.Background(), userID, tc.input)
			if tc.wantCode != "" {
				failure, ok := domain.AsError(err)
				require.True(t, ok)
				assert.Equal(t, tc.wantCode, failure.Code)
				repo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantName, user.FullName)
			assert.Equal(t, tc.wantBase, user.BaseCurrency)
		})
	}
}

func TestAuthService_ChangePassword(t *testing.T) {
	t.Parallel()

	user := &domain.User{ID: uuid.New(), PasswordHash: "hashed"}
	setup := func() (*mocks.UserRepository, *mocks.PasswordHasher, *mocks.TokenManager) {
		repo, hasher, token := new(mocks.UserRepository), new(mocks.PasswordHasher), new(mocks.TokenManager)
		repo.On("GetByID", mock.Anything, user.ID).Return(user, nil)
		hasher.On("Compare", "hashed", "Rahasia123!").Return(nil)
		hasher.On("Compare", "hashed", "wrong").Return(bcrypt.ErrMismatchedHashAndPassword)
		return repo, hasher, token
	}

	t.Run("hands this session a fresh pair", func(t *testing.T) {
		t.Parallel()

		repo, hasher, token := setup()
		hasher.On("Hash", "RahasiaBaru123!").Return("rehashed", nil)
		repo.On("UpdatePassword", mock.Anything, user.ID, "rehashed").Return(nil)
		token.On("GenerateAccessToken", mock.Anything).Return("access", 900, nil)
		token.On("GenerateRefreshToken", mock.Anything).Return("refresh", nil)

		pair, err := newProfileService(repo, hasher, token).ChangePassword(context.Background(), user.ID,
			domain.ChangePasswordInput{CurrentPassword: "Rahasia123!", NewPassword: "RahasiaBaru123!"})
		require.NoError(t, err)
		assert.Equal(t, "refresh", pair.RefreshToken)
		repo.AssertExpectations(t)
	})

	for name, tc := range map[string]struct {
		input domain.ChangePasswordInput
		code  string
		field string
	}{
		"the current password must be right": {domain.ChangePasswordInput{CurrentPassword: "wrong", NewPassword: "RahasiaBaru123!"}, domain.CodeWrongPassword, "current_password"},
		"the new one must be new":            {domain.ChangePasswordInput{CurrentPassword: "Rahasia123!", NewPassword: "Rahasia123!"}, domain.CodePasswordUnchanged, "new_password"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repo, hasher, token := setup()
			_, err := newProfileService(repo, hasher, token).ChangePassword(context.Background(), user.ID, tc.input)
			failure, ok := domain.AsError(err)
			require.True(t, ok)
			assert.Equal(t, tc.code, failure.Code)
			assert.Equal(t, tc.field, failure.Field)
			repo.AssertNotCalled(t, "UpdatePassword", mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

func TestAuthService_RefreshEndsSessionsOlderThanThePassword(t *testing.T) {
	t.Parallel()

	changed := time.Date(2026, time.September, 10, 9, 0, 0, 500_000_000, time.UTC)
	user := &domain.User{ID: uuid.New(), PasswordChangedAt: changed}

	for name, tc := range map[string]struct {
		issued time.Time
		valid  bool
	}{
		"issued before the change":          {changed.Add(-time.Minute), false},
		"issued by the change, same second": {changed.Truncate(time.Second), true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repo, token := new(mocks.UserRepository), new(mocks.TokenManager)
			repo.On("GetByID", mock.Anything, user.ID).Return(user, nil)
			token.On("VerifyRefreshToken", "refresh").Return(&domain.TokenClaims{UserID: user.ID, IssuedAt: tc.issued}, nil)
			token.On("GenerateAccessToken", mock.Anything).Return("access", 900, nil)
			token.On("GenerateRefreshToken", mock.Anything).Return("next", nil)

			_, err := newProfileService(repo, new(mocks.PasswordHasher), token).Refresh(context.Background(), "refresh")
			if tc.valid {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, domain.ErrTokenInvalid)
		})
	}
}
