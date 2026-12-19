// Package config: application configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	App       App
	HTTP      HTTP
	Database  Database
	JWT       JWT
	SMTP      SMTP
	OTP       OTP
	TwoFactor TwoFactor
	Recurring Recurring
	Cron      Cron
	Log       Log
}

type App struct {
	Name    string `env:"APP_NAME" envDefault:"ledgerline-backend"`
	Env     string `env:"APP_ENV" envDefault:"development"`
	Version string `env:"APP_VERSION" envDefault:"0.1.0"`
}

func (a App) IsProduction() bool { return a.Env == "production" }

type HTTP struct {
	Host string `env:"HTTP_HOST" envDefault:"0.0.0.0"`
	Port int    `env:"HTTP_PORT" envDefault:"8080"`
	// PlatformPort: the port the host assigns (Vercel, Render); it wins over Port.
	PlatformPort    int           `env:"PORT"`
	ReadTimeout     time.Duration `env:"HTTP_READ_TIMEOUT" envDefault:"10s"`
	WriteTimeout    time.Duration `env:"HTTP_WRITE_TIMEOUT" envDefault:"15s"`
	IdleTimeout     time.Duration `env:"HTTP_IDLE_TIMEOUT" envDefault:"60s"`
	ShutdownTimeout time.Duration `env:"HTTP_SHUTDOWN_TIMEOUT" envDefault:"15s"`
	RequestTimeout  time.Duration `env:"HTTP_REQUEST_TIMEOUT" envDefault:"10s"`
	AllowedOrigins  []string      `env:"HTTP_ALLOWED_ORIGINS" envSeparator:"," envDefault:"*"`
	RateLimitRPS    int           `env:"HTTP_RATE_LIMIT_RPS" envDefault:"20"`
	RateLimitBurst  int           `env:"HTTP_RATE_LIMIT_BURST" envDefault:"40"`
	// ClientIPHeader: the header the hosting proxy writes the caller's IP into.
	// Empty uses the connection's own address, so a caller cannot pick its IP.
	ClientIPHeader string `env:"HTTP_CLIENT_IP_HEADER"`
}

func (h HTTP) Addr() string {
	port := h.Port
	if h.PlatformPort != 0 {
		port = h.PlatformPort
	}
	return fmt.Sprintf("%s:%d", h.Host, port)
}

type Database struct {
	Host            string        `env:"DB_HOST" envDefault:"localhost"`
	Port            int           `env:"DB_PORT" envDefault:"5432"`
	User            string        `env:"DB_USER" envDefault:"postgres"`
	Password        string        `env:"DB_PASSWORD" envDefault:"postgres"`
	Name            string        `env:"DB_NAME" envDefault:"ledgerline"`
	SSLMode         string        `env:"DB_SSLMODE" envDefault:"disable"`
	MaxConns        int32         `env:"DB_MAX_CONNS" envDefault:"20"`
	MinConns        int32         `env:"DB_MIN_CONNS" envDefault:"2"`
	MaxConnLifetime time.Duration `env:"DB_MAX_CONN_LIFETIME" envDefault:"1h"`
	MaxConnIdleTime time.Duration `env:"DB_MAX_CONN_IDLE_TIME" envDefault:"30m"`
}

// DSN for GORM & golang-migrate. Escaped, so a password may hold any character.
func (d Database) DSN() string {
	dsn := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(d.User, d.Password),
		Host:     net.JoinHostPort(d.Host, strconv.Itoa(d.Port)),
		Path:     "/" + d.Name,
		RawQuery: url.Values{"sslmode": {d.SSLMode}}.Encode(),
	}
	return dsn.String()
}

type JWT struct {
	Secret          string        `env:"JWT_SECRET,required"`
	Issuer          string        `env:"JWT_ISSUER" envDefault:"ledgerline"`
	AccessTokenTTL  time.Duration `env:"JWT_ACCESS_TOKEN_TTL" envDefault:"15m"`
	RefreshTokenTTL time.Duration `env:"JWT_REFRESH_TOKEN_TTL" envDefault:"168h"`
	ResetTokenTTL   time.Duration `env:"JWT_RESET_TOKEN_TTL" envDefault:"10m"`
}

type OTP struct {
	Length int           `env:"OTP_LENGTH" envDefault:"6"`
	TTL    time.Duration `env:"OTP_TTL" envDefault:"10m"`
}

type Recurring struct {
	// AutoInterval: how often automatic payments that have fallen due are looked for.
	// 0 turns the server's own clock off, for a host that calls /jobs/recurring instead.
	AutoInterval time.Duration `env:"RECURRING_AUTO_INTERVAL" envDefault:"5m"`
}

type Cron struct {
	// Secret: what the host's cron must present. Empty keeps the job endpoints closed.
	Secret string `env:"CRON_SECRET"`
}

type TwoFactor struct {
	// Issuer: the account name authenticator apps show.
	Issuer string `env:"TWO_FACTOR_ISSUER" envDefault:"Ledgerline"`
	// EncryptionKey: encrypts TOTP secrets at rest. Empty derives one from JWT_SECRET;
	// set it in production so rotating the JWT secret does not void every enrolment.
	EncryptionKey string `env:"TWO_FACTOR_ENCRYPTION_KEY"`
	// ChallengeTTL: how long the user has to type the code after the password.
	ChallengeTTL time.Duration `env:"TWO_FACTOR_CHALLENGE_TTL" envDefault:"5m"`
	// TrustedDeviceTTL: how long "remember this device" skips the second step.
	TrustedDeviceTTL time.Duration `env:"TWO_FACTOR_TRUSTED_DEVICE_TTL" envDefault:"720h"`
}

// Key returns the encryption key, falling back to one derived from the JWT secret.
func (t TwoFactor) Key(jwtSecret string) string {
	if t.EncryptionKey != "" {
		return t.EncryptionKey
	}
	return "ledgerline-2fa:" + jwtSecret
}

type SMTP struct {
	Host        string        `env:"SMTP_HOST" envDefault:"localhost"`
	Port        int           `env:"SMTP_PORT" envDefault:"1025"`
	Username    string        `env:"SMTP_USERNAME"`
	Password    string        `env:"SMTP_PASSWORD"`
	FromName    string        `env:"SMTP_FROM_NAME" envDefault:"LedgerLine"`
	FromAddress string        `env:"SMTP_FROM_ADDRESS" envDefault:"no-reply@ledgerline.local"`
	TLS         string        `env:"SMTP_TLS" envDefault:"opportunistic"`
	Timeout     time.Duration `env:"SMTP_TIMEOUT" envDefault:"10s"`
	Enabled     bool          `env:"SMTP_ENABLED" envDefault:"false"`
}

type Log struct {
	Level  string `env:"LOG_LEVEL" envDefault:"info"`
	Format string `env:"LOG_FORMAT" envDefault:"json"`
}

// Load reads .env (optional) then parses environment variables.
func Load() (*Config, error) {
	_ = godotenv.Load()

	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("parse env: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("check config: %w", err)
	}
	return &cfg, nil
}

const (
	minSecretLength  = 32
	exampleJWTSecret = "replace-with-a-random-secret-min-32-chars" //nolint:gosec // the .env.example placeholder
)

// Validate refuses to start production on secrets that only suit development.
func (c Config) Validate() error {
	if !c.App.IsProduction() {
		return nil
	}

	var errs []error
	if len(c.JWT.Secret) < minSecretLength || c.JWT.Secret == exampleJWTSecret {
		errs = append(errs, fmt.Errorf("JWT_SECRET must be a random value of at least %d characters", minSecretLength))
	}
	if len(c.TwoFactor.EncryptionKey) < minSecretLength {
		errs = append(errs, fmt.Errorf("TWO_FACTOR_ENCRYPTION_KEY must have at least %d characters", minSecretLength))
	}
	if c.Cron.Secret != "" && len(c.Cron.Secret) < minSecretLength {
		errs = append(errs, fmt.Errorf("CRON_SECRET must have at least %d characters", minSecretLength))
	}
	return errors.Join(errs...)
}
