package service_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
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
	"github.com/stevensuki/ledgerline-backend/pkg/secretbox"
	"github.com/stevensuki/ledgerline-backend/pkg/totp"
)

const testTOTPSecret = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"

type twoFactorFixture struct {
	repo   *mocks.TwoFactorRepository
	users  *mocks.UserRepository
	hasher *mocks.PasswordHasher
	sealed string
	svc    domain.TwoFactorService
}

func newTwoFactorFixture(t *testing.T) twoFactorFixture {
	t.Helper()

	box, err := secretbox.New("test key")
	require.NoError(t, err)
	sealed, err := box.Seal(testTOTPSecret)
	require.NoError(t, err)

	f := twoFactorFixture{
		repo:   new(mocks.TwoFactorRepository),
		users:  new(mocks.UserRepository),
		hasher: new(mocks.PasswordHasher),
		sealed: sealed,
	}
	f.svc = service.NewTwoFactorService(f.repo, f.users, f.hasher, totp.New(), box,
		new(mocks.TxManager), new(mocks.AuditLogRepository), "Ledgerline", 720*time.Hour)
	return f
}

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestTwoFactorService_VerifyCode(t *testing.T) {
	t.Parallel()

	userID := uuid.New()
	enabledAt := time.Now().Add(-time.Hour)

	t.Run("a current TOTP code is accepted once", func(t *testing.T) {
		t.Parallel()
		f := newTwoFactorFixture(t)
		f.repo.On("Get", mock.Anything, userID).
			Return(&domain.TwoFactor{UserID: userID, SecretEncrypted: f.sealed, EnabledAt: &enabledAt}, nil)
		f.repo.On("ConsumeStep", mock.Anything, userID, mock.AnythingOfType("int64")).Return(true, nil).Once()

		code, err := totp.Code(testTOTPSecret, time.Now())
		require.NoError(t, err)

		method, err := f.svc.VerifyCode(context.Background(), userID, code)
		require.NoError(t, err)
		assert.Equal(t, domain.TwoFactorMethodTOTP, method)
	})

	t.Run("a replayed TOTP code is rejected", func(t *testing.T) {
		t.Parallel()
		f := newTwoFactorFixture(t)
		f.repo.On("Get", mock.Anything, userID).
			Return(&domain.TwoFactor{UserID: userID, SecretEncrypted: f.sealed, EnabledAt: &enabledAt}, nil)
		f.repo.On("ConsumeStep", mock.Anything, userID, mock.AnythingOfType("int64")).Return(false, nil)

		code, err := totp.Code(testTOTPSecret, time.Now())
		require.NoError(t, err)

		_, err = f.svc.VerifyCode(context.Background(), userID, code)
		require.ErrorIs(t, err, domain.ErrTwoFactorInvalid)
	})

	t.Run("a recovery code is matched however it is typed", func(t *testing.T) {
		t.Parallel()
		f := newTwoFactorFixture(t)
		f.repo.On("Get", mock.Anything, userID).
			Return(&domain.TwoFactor{UserID: userID, SecretEncrypted: f.sealed, EnabledAt: &enabledAt}, nil)
		f.repo.On("ConsumeRecoveryCode", mock.Anything, userID, sha("ABCDEFGHJK")).Return(true, nil)

		method, err := f.svc.VerifyCode(context.Background(), userID, " abcde-fghjk ")
		require.NoError(t, err)
		assert.Equal(t, domain.TwoFactorMethodRecoveryCode, method)
	})

	t.Run("a used or unknown recovery code is rejected", func(t *testing.T) {
		t.Parallel()
		f := newTwoFactorFixture(t)
		f.repo.On("Get", mock.Anything, userID).
			Return(&domain.TwoFactor{UserID: userID, SecretEncrypted: f.sealed, EnabledAt: &enabledAt}, nil)
		f.repo.On("ConsumeRecoveryCode", mock.Anything, userID, mock.Anything).Return(false, nil)

		_, err := f.svc.VerifyCode(context.Background(), userID, "ABCDE-FGHJK")
		require.ErrorIs(t, err, domain.ErrTwoFactorInvalid)
	})

	t.Run("an account without 2FA has nothing to verify", func(t *testing.T) {
		t.Parallel()
		f := newTwoFactorFixture(t)
		f.repo.On("Get", mock.Anything, userID).Return(nil, domain.ErrNotFound)

		_, err := f.svc.VerifyCode(context.Background(), userID, "123456")
		require.ErrorIs(t, err, domain.ErrTwoFactorDisabled)
	})
}

func TestTwoFactorService_Enable(t *testing.T) {
	t.Parallel()

	userID := uuid.New()

	t.Run("the right code turns 2FA on and returns ten recovery codes", func(t *testing.T) {
		t.Parallel()
		f := newTwoFactorFixture(t)
		f.repo.On("Get", mock.Anything, userID).
			Return(&domain.TwoFactor{UserID: userID, SecretEncrypted: f.sealed}, nil)
		f.repo.On("Enable", mock.Anything, userID, mock.AnythingOfType("int64")).Return(nil)
		f.repo.On("ReplaceRecoveryCodes", mock.Anything, userID, mock.MatchedBy(func(h []string) bool {
			return len(h) == 10
		})).Return(nil)
		f.users.On("GetByID", mock.Anything, userID).Return(&domain.User{ID: userID}, nil)

		code, err := totp.Code(testTOTPSecret, time.Now())
		require.NoError(t, err)

		codes, err := f.svc.Enable(context.Background(), userID, code)
		require.NoError(t, err)
		require.Len(t, codes, 10)
		for _, c := range codes {
			assert.Len(t, c, 11)
			assert.Equal(t, 5, strings.Index(c, "-"))
		}
	})

	t.Run("a wrong code leaves 2FA off", func(t *testing.T) {
		t.Parallel()
		f := newTwoFactorFixture(t)
		f.repo.On("Get", mock.Anything, userID).
			Return(&domain.TwoFactor{UserID: userID, SecretEncrypted: f.sealed}, nil)

		_, err := f.svc.Enable(context.Background(), userID, "000000x")
		require.ErrorIs(t, err, domain.ErrTwoFactorInvalid)
		f.repo.AssertNotCalled(t, "Enable", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("enabling without setup is refused", func(t *testing.T) {
		t.Parallel()
		f := newTwoFactorFixture(t)
		f.repo.On("Get", mock.Anything, userID).Return(nil, domain.ErrNotFound)

		_, err := f.svc.Enable(context.Background(), userID, "123456")
		require.ErrorIs(t, err, domain.ErrTwoFactorNoSetup)
	})
}

func TestTwoFactorService_BeginSetup(t *testing.T) {
	t.Parallel()

	userID := uuid.New()
	user := &domain.User{ID: userID, Email: "budi@example.com", PasswordHash: "hashed"}

	t.Run("a wrong password is refused", func(t *testing.T) {
		t.Parallel()
		f := newTwoFactorFixture(t)
		f.users.On("GetByID", mock.Anything, userID).Return(user, nil)
		f.hasher.On("Compare", "hashed", "nope").Return(bcrypt.ErrMismatchedHashAndPassword)

		_, err := f.svc.BeginSetup(context.Background(), userID, "nope")
		require.ErrorIs(t, err, domain.ErrWrongPassword)
	})

	t.Run("returns a scannable secret and stores it encrypted", func(t *testing.T) {
		t.Parallel()
		f := newTwoFactorFixture(t)
		f.users.On("GetByID", mock.Anything, userID).Return(user, nil)
		f.hasher.On("Compare", "hashed", "Rahasia123!").Return(nil)
		f.repo.On("Get", mock.Anything, userID).Return(nil, domain.ErrNotFound)

		var stored string
		f.repo.On("SavePending", mock.Anything, userID, mock.AnythingOfType("string")).
			Run(func(args mock.Arguments) { stored = args.String(2) }).Return(nil)

		setup, err := f.svc.BeginSetup(context.Background(), userID, "Rahasia123!")
		require.NoError(t, err)
		assert.Contains(t, setup.OTPAuthURI, "secret="+setup.Secret)
		assert.NotContains(t, stored, setup.Secret)
	})
}
