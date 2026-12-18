package totp_test

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stevensuki/ledgerline-backend/pkg/totp"
)

// The RFC 6238 appendix B secret ("12345678901234567890") and its SHA-1 vectors, last 6 digits.
var rfcSecret = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))

func TestCode_RFC6238Vectors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		unix int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
	}
	for _, tt := range tests {
		got, err := totp.Code(rfcSecret, time.Unix(tt.unix, 0))
		require.NoError(t, err)
		assert.Equal(t, tt.want, got, "unix %d", tt.unix)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()

	gen := totp.New()
	now := time.Unix(1_700_000_000, 0)
	code, err := totp.Code(rfcSecret, now)
	require.NoError(t, err)

	tests := []struct {
		name string
		code string
		at   time.Time
		ok   bool
	}{
		{"the current code", code, now, true},
		{"one step of clock drift", code, now.Add(30 * time.Second), true},
		{"two steps late is rejected", code, now.Add(90 * time.Second), false},
		{"a wrong code", "000000", now, code == "000000"},
		{"too short", "12345", now, false},
		{"not digits", "abcdef", now, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			step, ok := gen.Validate(rfcSecret, tt.code, tt.at)
			assert.Equal(t, tt.ok, ok)
			if ok {
				assert.Equal(t, now.Unix()/30, step)
			}
		})
	}
}

func TestGenerateSecretAndURI(t *testing.T) {
	t.Parallel()

	gen := totp.New()
	secret, err := gen.GenerateSecret()
	require.NoError(t, err)
	assert.Len(t, secret, 32)

	uri := gen.URI(secret, "budi@example.com", "Ledgerline")
	assert.True(t, strings.HasPrefix(uri, "otpauth://totp/Ledgerline:budi@example.com?"))
	assert.Contains(t, uri, "secret="+secret)
	assert.Contains(t, uri, "issuer=Ledgerline")
}
