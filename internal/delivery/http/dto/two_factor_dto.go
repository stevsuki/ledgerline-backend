package dto

import (
	"time"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type TwoFactorStatusResponseDTO struct {
	Enabled                bool       `json:"enabled" example:"true"`
	EnabledAt              *time.Time `json:"enabled_at,omitempty"`
	RecoveryCodesRemaining int        `json:"recovery_codes_remaining" example:"10"`
	TrustedDevices         int        `json:"trusted_devices" example:"1"`
}

func NewTwoFactorStatusResponseDTO(s *domain.TwoFactorStatus) TwoFactorStatusResponseDTO {
	return TwoFactorStatusResponseDTO{
		Enabled:                s.Enabled,
		EnabledAt:              s.EnabledAt,
		RecoveryCodesRemaining: s.RecoveryCodesRemaining,
		TrustedDevices:         s.TrustedDevices,
	}
}

type TwoFactorPasswordRequestDTO struct {
	Password string `json:"password" binding:"required,max=72" example:"Rahasia123!"`
}

type TwoFactorSetupResponseDTO struct {
	Secret     string `json:"secret" example:"JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"`
	OTPAuthURI string `json:"otpauth_uri" example:"otpauth://totp/Ledgerline:budi@example.com?secret=..."`
}

func NewTwoFactorSetupResponseDTO(s *domain.TwoFactorSetup) TwoFactorSetupResponseDTO {
	return TwoFactorSetupResponseDTO{Secret: s.Secret, OTPAuthURI: s.OTPAuthURI}
}

type TwoFactorCodeRequestDTO struct {
	Code string `json:"code" binding:"required,max=32" example:"123456"`
}

type TwoFactorConfirmRequestDTO struct {
	Password string `json:"password" binding:"required,max=72" example:"Rahasia123!"`
	Code     string `json:"code" binding:"required,max=32" example:"123456"`
}

// RecoveryCodesResponseDTO: shown once; the server keeps only hashes.
type RecoveryCodesResponseDTO struct {
	RecoveryCodes []string `json:"recovery_codes" example:"ABCDE-FGHJK"`
}
