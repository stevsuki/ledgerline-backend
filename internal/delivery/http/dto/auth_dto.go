package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type RegisterRequestDTO struct {
	Email    string `json:"email" binding:"required,email" example:"budi@example.com"`
	FullName string `json:"full_name" binding:"required,min=3,max=100" example:"Budi Santoso"`
	Password string `json:"password" binding:"required,min=8,max=72" example:"Rahasia123!"`
	// BaseCurrency: what headline totals are stated in; IDR when left out.
	BaseCurrency string `json:"base_currency" binding:"omitempty,len=3" example:"IDR"`
}

func (r RegisterRequestDTO) ToInput() domain.RegisterInput {
	return domain.RegisterInput{
		Email:        r.Email,
		FullName:     r.FullName,
		Password:     r.Password,
		BaseCurrency: domain.Currency(r.BaseCurrency),
	}
}

// UpdateProfileRequestDTO: pointers so partial updates are detectable.
type UpdateProfileRequestDTO struct {
	FullName     *string `json:"full_name" binding:"omitempty,min=3,max=100" example:"Budi Santoso"`
	BaseCurrency *string `json:"base_currency" binding:"omitempty,len=3" example:"IDR"`
}

func (r UpdateProfileRequestDTO) ToInput() domain.UpdateProfileInput {
	input := domain.UpdateProfileInput{FullName: r.FullName}
	if r.BaseCurrency != nil {
		currency := domain.Currency(*r.BaseCurrency)
		input.BaseCurrency = &currency
	}
	return input
}

type ChangePasswordRequestDTO struct {
	CurrentPassword    string `json:"current_password" binding:"required,max=72" example:"Rahasia123!"`
	NewPassword        string `json:"new_password" binding:"required,min=8,max=72" example:"RahasiaBaru123!"`
	ConfirmNewPassword string `json:"confirm_new_password" binding:"required,eqfield=NewPassword" example:"RahasiaBaru123!"`
}

func (r ChangePasswordRequestDTO) ToInput() domain.ChangePasswordInput {
	return domain.ChangePasswordInput{CurrentPassword: r.CurrentPassword, NewPassword: r.NewPassword}
}

type LoginRequestDTO struct {
	Email    string `json:"email" binding:"required,email" example:"budi@example.com"`
	Password string `json:"password" binding:"required,min=8,max=72" example:"Rahasia123!"`
	// TrustedDeviceToken: from an earlier "remember this device"; lets 2FA be skipped.
	TrustedDeviceToken string `json:"trusted_device_token,omitempty" binding:"omitempty,max=128"`
}

func (r LoginRequestDTO) ToInput() domain.LoginInput {
	return domain.LoginInput{Email: r.Email, Password: r.Password, TrustedDeviceToken: r.TrustedDeviceToken}
}

// LoginResponseDTO: either the token pair, or two_factor_required with a challenge.
type LoginResponseDTO struct {
	TwoFactorRequired bool `json:"two_factor_required" example:"false"`
	// Set when two_factor_required: send it to /auth/2fa/verify with the code.
	ChallengeToken     string `json:"challenge_token,omitempty" example:"eyJhbGciOiJIUzI1NiIs..."`
	ChallengeExpiresIn int64  `json:"challenge_expires_in,omitempty" example:"300"`

	AccessToken  string `json:"access_token,omitempty" example:"eyJhbGciOiJIUzI1NiIs..."`
	RefreshToken string `json:"refresh_token,omitempty" example:"eyJhbGciOiJIUzI1NiIs..."`
	TokenType    string `json:"token_type,omitempty" example:"Bearer"`
	ExpiresIn    int64  `json:"expires_in,omitempty" example:"900"`

	// Set when the user asked to remember this device: keep it and send it on the next login.
	TrustedDeviceToken     string     `json:"trusted_device_token,omitempty"`
	TrustedDeviceExpiresAt *time.Time `json:"trusted_device_expires_at,omitempty"`
}

func NewLoginResponseDTO(r *domain.LoginResult) LoginResponseDTO {
	var out LoginResponseDTO
	if r.Challenge != nil {
		out.TwoFactorRequired = true
		out.ChallengeToken = r.Challenge.Token
		out.ChallengeExpiresIn = r.Challenge.ExpiresIn
	}
	if r.Tokens != nil {
		out.AccessToken = r.Tokens.AccessToken
		out.RefreshToken = r.Tokens.RefreshToken
		out.TokenType = "Bearer"
		out.ExpiresIn = r.Tokens.ExpiresIn
	}
	if r.TrustedDevice != nil {
		out.TrustedDeviceToken = r.TrustedDevice.Token
		expiresAt := r.TrustedDevice.ExpiresAt
		out.TrustedDeviceExpiresAt = &expiresAt
	}
	return out
}

type VerifyTwoFactorRequestDTO struct {
	ChallengeToken string `json:"challenge_token" binding:"required"`
	// Code: the 6-digit authenticator code, or a recovery code such as ABCDE-FGHJK.
	Code           string `json:"code" binding:"required,max=32" example:"123456"`
	RememberDevice bool   `json:"remember_device" example:"true"`
}

func (r VerifyTwoFactorRequestDTO) ToInput() domain.VerifyTwoFactorInput {
	return domain.VerifyTwoFactorInput{ChallengeToken: r.ChallengeToken, Code: r.Code, RememberDevice: r.RememberDevice}
}

type ForgotPasswordRequestDTO struct {
	Email string `json:"email" binding:"required,email" example:"budi@example.com"`
}

func (r ForgotPasswordRequestDTO) ToInput() domain.ForgotPasswordInput {
	return domain.ForgotPasswordInput{Email: r.Email}
}

type VerifyOTPResetPasswordRequestDTO struct {
	Email string `json:"email" binding:"required,email" example:"budi@example.com"`
	OTP   string `json:"otp" binding:"required" example:"123456"`
}

func (r VerifyOTPResetPasswordRequestDTO) ToInput() domain.VerifyOTPResetPasswordInput {
	return domain.VerifyOTPResetPasswordInput{
		Email: r.Email,
		OTP:   r.OTP,
	}
}

// ResetTokenResponseDTO: the grant returned once an OTP is verified.
type ResetTokenResponseDTO struct {
	ResetToken string `json:"reset_token" example:"eyJhbGciOiJIUzI1NiIs..."`
	ExpiresIn  int64  `json:"expires_in" example:"600"`
}

func NewResetTokenResponseDTO(t *domain.ResetToken) ResetTokenResponseDTO {
	return ResetTokenResponseDTO{ResetToken: t.Token, ExpiresIn: t.ExpiresIn}
}

type ResetPasswordRequestDTO struct {
	ResetToken         string `json:"reset_token" binding:"required" example:"abc123"`
	NewPassword        string `json:"new_password" binding:"required,min=8,max=72" example:"RahasiaBaru123!"`
	ConfirmNewPassword string `json:"confirm_new_password" binding:"required,eqfield=NewPassword" example:"RahasiaBaru123!"`
}

func (r ResetPasswordRequestDTO) ToInput() domain.ResetPasswordInput {
	return domain.ResetPasswordInput{
		ResetToken:         r.ResetToken,
		NewPassword:        r.NewPassword,
		ConfirmNewPassword: r.ConfirmNewPassword,
	}
}

type RefreshTokenRequestDTO struct {
	RefreshToken string `json:"refresh_token" binding:"required" example:"eyJhbGciOiJIUzI1NiIs..."`
}

type TokenResponseDTO struct {
	AccessToken  string `json:"access_token" example:"eyJhbGciOiJIUzI1NiIs..."`
	RefreshToken string `json:"refresh_token" example:"eyJhbGciOiJIUzI1NiIs..."`
	TokenType    string `json:"token_type" example:"Bearer"`
	ExpiresIn    int64  `json:"expires_in" example:"900"`
}

func NewTokenResponseDTO(t *domain.TokenPair) TokenResponseDTO {
	return TokenResponseDTO{
		AccessToken:  t.AccessToken,
		RefreshToken: t.RefreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    t.ExpiresIn,
	}
}

// ProfileResponseDTO: /auth/me -- the account plus the sidebar it may see.
type ProfileResponseDTO struct {
	User  UserResponseDTO   `json:"user"`
	Menus []MenuResponseDTO `json:"menus"`
}

// MenuResponseDTO: a group carries children, a page carries access.
type MenuResponseDTO struct {
	ID       uuid.UUID              `json:"id"`
	Code     string                 `json:"code" example:"transactions"`
	Name     string                 `json:"name" example:"Transactions"`
	Path     string                 `json:"path,omitempty"`
	Icon     string                 `json:"icon,omitempty" example:"swap"`
	Access   *MenuAccessResponseDTO `json:"access,omitempty"`
	Children []MenuResponseDTO      `json:"children,omitempty"`
}

type MenuAccessResponseDTO struct {
	CanCreate  bool `json:"can_create" example:"true"`
	CanRead    bool `json:"can_read" example:"true"`
	CanUpdate  bool `json:"can_update" example:"true"`
	CanDelete  bool `json:"can_delete" example:"true"`
	CanApprove bool `json:"can_approve" example:"false"`
}

func NewProfileResponseDTO(p *domain.Profile) ProfileResponseDTO {
	return ProfileResponseDTO{
		User:  NewUserResponseDTO(&p.User),
		Menus: NewMenuResponseDTOs(p.Menus),
	}
}

func NewMenuResponseDTOs(menus []domain.Menu) []MenuResponseDTO {
	out := make([]MenuResponseDTO, 0, len(menus))
	for i := range menus {
		m := menus[i]
		item := MenuResponseDTO{
			ID:   m.ID,
			Code: m.Code,
			Name: m.Name,
			Path: m.Path,
			Icon: m.Icon,
		}
		if len(m.Children) > 0 {
			item.Children = NewMenuResponseDTOs(m.Children)
		} else {
			item.Access = &MenuAccessResponseDTO{
				CanCreate:  m.Access.CanCreate,
				CanRead:    m.Access.CanRead,
				CanUpdate:  m.Access.CanUpdate,
				CanDelete:  m.Access.CanDelete,
				CanApprove: m.Access.CanApprove,
			}
		}
		out = append(out, item)
	}
	return out
}
