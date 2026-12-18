// Package totp: domain.TOTP implementation, RFC 6238 (HMAC-SHA1, 30s steps, 6 digits).
//
// These are the parameters every authenticator app (Google Authenticator,
// Authy, 1Password, Microsoft Authenticator) uses by default.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 default; HMAC-SHA1 is not broken as a MAC
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

const (
	period      = 30 // seconds per step
	digits      = 6
	secretBytes = 20 // 160 bits, as RFC 4226 recommends
	// skew accepts the previous and the next step, for clocks a little off.
	skew = 1
)

var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

type Generator struct{}

func New() *Generator { return &Generator{} }

// Compile-time check against the domain contract.
var _ domain.TOTP = (*Generator)(nil)

// GenerateSecret returns a fresh base32 secret, the form authenticator apps take.
func (*Generator) GenerateSecret() (string, error) {
	raw := make([]byte, secretBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("read random: %w", err)
	}
	return encoding.EncodeToString(raw), nil
}

// URI is the otpauth:// link a QR code carries.
func (*Generator) URI(secret, account, issuer string) string {
	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)
	query := url.Values{}
	query.Set("secret", secret)
	query.Set("issuer", issuer)
	query.Set("algorithm", "SHA1")
	query.Set("digits", fmt.Sprint(digits))
	query.Set("period", fmt.Sprint(period))
	return "otpauth://totp/" + label + "?" + query.Encode()
}

// Validate checks a code against the steps around at and returns the step it matched.
func (*Generator) Validate(secret, code string, at time.Time) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != digits {
		return 0, false
	}
	key, err := encoding.DecodeString(strings.ToUpper(secret))
	if err != nil {
		return 0, false
	}

	current := at.Unix() / period
	for offset := int64(-skew); offset <= skew; offset++ {
		step := current + offset
		if subtle.ConstantTimeCompare([]byte(codeAt(key, step)), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// Code returns the code for the step containing at; used by tests.
func Code(secret string, at time.Time) (string, error) {
	key, err := encoding.DecodeString(strings.ToUpper(secret))
	if err != nil {
		return "", fmt.Errorf("decode secret: %w", err)
	}
	return codeAt(key, at.Unix()/period), nil
}

// codeAt is RFC 4226 HOTP with the step as the counter.
func codeAt(key []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step)) //nolint:gosec // steps are positive

	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", digits, value%1_000_000)
}
