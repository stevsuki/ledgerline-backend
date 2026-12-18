package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/dto"
	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/middleware"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/pkg/response"
)

// TwoFactorHandler: the signed-in user's own two-factor settings.
type TwoFactorHandler struct {
	service domain.TwoFactorService
}

func NewTwoFactorHandler(service domain.TwoFactorService) *TwoFactorHandler {
	return &TwoFactorHandler{service: service}
}

func currentUser(c *gin.Context) (uuid.UUID, bool) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
	}
	return userID, ok
}

// Status godoc
//
//	@Summary	Two-factor status of the signed-in account
//	@Tags		auth
//	@Produce	json
//	@Security	BearerAuth
//	@Success	200	{object}	response.Success{data=dto.TwoFactorStatusResponseDTO}
//	@Failure	401	{object}	response.Error
//	@Router		/auth/2fa [get]
func (h *TwoFactorHandler) Status(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	status, err := h.service.Status(c.Request.Context(), userID)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "success", dto.NewTwoFactorStatusResponseDTO(status))
}

// Setup godoc
//
//	@Summary		Start two-factor setup
//	@Description	Confirms the password and returns a new secret to scan; 2FA is not on until /auth/2fa/enable
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.TwoFactorPasswordRequestDTO	true	"Current password"
//	@Success		200		{object}	response.Success{data=dto.TwoFactorSetupResponseDTO}
//	@Failure		409		{object}	response.Error
//	@Failure		422		{object}	response.Error
//	@Router			/auth/2fa/setup [post]
func (h *TwoFactorHandler) Setup(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	var req dto.TwoFactorPasswordRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}
	setup, err := h.service.BeginSetup(c.Request.Context(), userID, req.Password)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "scan the code with an authenticator app", dto.NewTwoFactorSetupResponseDTO(setup))
}

// Enable godoc
//
//	@Summary		Turn two-factor authentication on
//	@Description	Proves the secret from /auth/2fa/setup and returns ten recovery codes, shown only this once
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.TwoFactorCodeRequestDTO	true	"Code from the authenticator app"
//	@Success		200		{object}	response.Success{data=dto.RecoveryCodesResponseDTO}
//	@Failure		409		{object}	response.Error
//	@Failure		422		{object}	response.Error
//	@Router			/auth/2fa/enable [post]
func (h *TwoFactorHandler) Enable(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	var req dto.TwoFactorCodeRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}
	codes, err := h.service.Enable(c.Request.Context(), userID, req.Code)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "two-factor authentication enabled", dto.RecoveryCodesResponseDTO{RecoveryCodes: codes})
}

// Disable godoc
//
//	@Summary		Turn two-factor authentication off
//	@Description	Needs the password and a current code; also drops recovery codes and trusted devices
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.TwoFactorConfirmRequestDTO	true	"Password + code"
//	@Success		200		{object}	response.Success
//	@Failure		409		{object}	response.Error
//	@Failure		422		{object}	response.Error
//	@Router			/auth/2fa/disable [post]
func (h *TwoFactorHandler) Disable(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	var req dto.TwoFactorConfirmRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}
	if err := h.service.Disable(c.Request.Context(), userID, req.Password, req.Code); err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "two-factor authentication disabled", nil)
}

// RegenerateRecoveryCodes godoc
//
//	@Summary		Replace the recovery codes
//	@Description	Every earlier recovery code stops working
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.TwoFactorConfirmRequestDTO	true	"Password + code"
//	@Success		200		{object}	response.Success{data=dto.RecoveryCodesResponseDTO}
//	@Failure		409		{object}	response.Error
//	@Failure		422		{object}	response.Error
//	@Router			/auth/2fa/recovery-codes [post]
func (h *TwoFactorHandler) RegenerateRecoveryCodes(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	var req dto.TwoFactorConfirmRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}
	codes, err := h.service.RegenerateRecoveryCodes(c.Request.Context(), userID, req.Password, req.Code)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "recovery codes replaced", dto.RecoveryCodesResponseDTO{RecoveryCodes: codes})
}

// ForgetTrustedDevices godoc
//
//	@Summary	Forget every remembered device
//	@Tags		auth
//	@Produce	json
//	@Security	BearerAuth
//	@Success	200	{object}	response.Success
//	@Failure	401	{object}	response.Error
//	@Router		/auth/2fa/trusted-devices [delete]
func (h *TwoFactorHandler) ForgetTrustedDevices(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	if err := h.service.ForgetTrustedDevices(c.Request.Context(), userID); err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "trusted devices forgotten", nil)
}
