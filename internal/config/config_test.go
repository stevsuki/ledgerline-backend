package config_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stevensuki/ledgerline-backend/internal/config"
)

func TestDatabase_DSNKeepsSpecialCharacters(t *testing.T) {
	t.Parallel()

	db := config.Database{
		Host: "db.example.com", Port: 5432, User: "owner",
		Password: "p@ss/w:rd?#%", Name: "ledgerline", SSLMode: "verify-full",
	}

	parsed, err := url.Parse(db.DSN())
	require.NoError(t, err)
	password, _ := parsed.User.Password()
	assert.Equal(t, db.Password, password)
	assert.Equal(t, "db.example.com:5432", parsed.Host)
	assert.Equal(t, "/ledgerline", parsed.Path)
	assert.Equal(t, "verify-full", parsed.Query().Get("sslmode"))
}

func TestHTTP_AddrPrefersThePlatformPort(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "0.0.0.0:8080", config.HTTP{Host: "0.0.0.0", Port: 8080}.Addr())
	assert.Equal(t, "0.0.0.0:3000", config.HTTP{Host: "0.0.0.0", Port: 8080, PlatformPort: 3000}.Addr())
}

func TestConfig_Validate(t *testing.T) {
	t.Parallel()

	strong := strings.Repeat("k", 32)
	tests := []struct {
		name, env, jwt, twoFactor, cron string
		wantErr                         bool
	}{
		{"development accepts anything", "development", "short", "", "short", false},
		{"production with both secrets", "production", strong, strong, "", false},
		{"production with a short jwt secret", "production", "short", strong, "", true},
		{"production with the example secret", "production", "replace-with-a-random-secret-min-32-chars", strong, "", true},
		{"production without a 2fa key", "production", strong, "", "", true},
		{"production with a short cron secret", "production", strong, strong, "short", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := config.Config{
				App:       config.App{Env: tt.env},
				JWT:       config.JWT{Secret: tt.jwt},
				TwoFactor: config.TwoFactor{EncryptionKey: tt.twoFactor},
				Cron:      config.Cron{Secret: tt.cron},
			}
			assert.Equal(t, tt.wantErr, cfg.Validate() != nil)
		})
	}
}
