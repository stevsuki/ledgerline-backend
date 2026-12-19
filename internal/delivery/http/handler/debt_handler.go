package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/dto"
	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/middleware"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/pkg/response"
)

type DebtHandler struct {
	debtService domain.DebtService
}

func NewDebtHandler(debtService domain.DebtService) *DebtHandler {
	return &DebtHandler{debtService: debtService}
}

// List godoc
//
//	@Summary	Debts and loans of the logged-in user: unpaid first, nearest due date leading
//	@Tags		debts
//	@Produce	json
//	@Security	BearerAuth
//	@Param		direction	query		string	false	"payable or receivable"
//	@Param		status		query		string	false	"active or settled"
//	@Param		date		query		string	false	"The caller's today (YYYY-MM-DD)"
//	@Success	200			{object}	response.Success{data=[]dto.DebtResponseDTO}
//	@Failure	401			{object}	response.Error
//	@Router		/debts [get]
func (h *DebtHandler) List(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}

	var query dto.ListDebtsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		handleBindError(c, err)
		return
	}
	today := dto.TodayQuery{Date: query.Date}.Today(time.Now())

	debts, err := h.debtService.List(c.Request.Context(), userID, query.Filter())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "debt list", dto.NewDebtResponseDTOs(debts, today))
}

// Overview godoc
//
//	@Summary	What is owed each way in the base currency, and the debts due soonest
//	@Tags		debts
//	@Produce	json
//	@Security	BearerAuth
//	@Param		date	query		string	false	"The caller's today (YYYY-MM-DD)"
//	@Success	200		{object}	response.Success{data=dto.DebtOverviewResponseDTO}
//	@Failure	401		{object}	response.Error
//	@Router		/debts/overview [get]
func (h *DebtHandler) Overview(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}

	overview, err := h.debtService.Overview(c.Request.Context(), userID, today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "debt overview", dto.NewDebtOverviewResponseDTO(overview, today))
}

// GetByID godoc
//
//	@Summary	Debt detail
//	@Tags		debts
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string	true	"Debt ID (UUID)"
//	@Param		date	query		string	false	"The caller's today (YYYY-MM-DD)"
//	@Success	200		{object}	response.Success{data=dto.DebtResponseDTO}
//	@Failure	404		{object}	response.Error
//	@Router		/debts/{id} [get]
func (h *DebtHandler) GetByID(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		handleError(c, err)
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}

	debt, err := h.debtService.GetByID(c.Request.Context(), userID, id)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "debt found", dto.NewDebtResponseDTO(debt, today))
}

// Create godoc
//
//	@Summary		Record money borrowed (payable) or lent (receivable)
//	@Description	The wallet moves at once: borrowing brings the money in, lending takes it out. Neither is income or expense.
//	@Tags			debts
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.CreateDebtRequestDTO	true	"Debt data"
//	@Param			date	query		string						false	"The caller's today (YYYY-MM-DD)"
//	@Success		201		{object}	response.Success{data=dto.DebtResponseDTO}
//	@Failure		400		{object}	response.Error
//	@Failure		422		{object}	response.Error
//	@Router			/debts [post]
func (h *DebtHandler) Create(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}

	var req dto.CreateDebtRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}

	debt, err := h.debtService.Create(c.Request.Context(), userID, req.ToInput())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusCreated, "debt recorded", dto.NewDebtResponseDTO(debt, today))
}

// Update godoc
//
//	@Summary	Correct a debt; its direction never changes
//	@Tags		debts
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string						true	"Debt ID (UUID)"
//	@Param		request	body		dto.UpdateDebtRequestDTO	true	"Fields to change"
//	@Param		date	query		string						false	"The caller's today (YYYY-MM-DD)"
//	@Success	200		{object}	response.Success{data=dto.DebtResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	404		{object}	response.Error
//	@Failure	409		{object}	response.Error
//	@Router		/debts/{id} [patch]
func (h *DebtHandler) Update(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		handleError(c, err)
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}

	var req dto.UpdateDebtRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}

	debt, err := h.debtService.Update(c.Request.Context(), userID, id, req.ToInput())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "debt updated", dto.NewDebtResponseDTO(debt, today))
}

// Delete godoc
//
//	@Summary	Delete a debt and, with it, its payments
//	@Tags		debts
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path		string	true	"Debt ID (UUID)"
//	@Success	200	{object}	response.Success
//	@Failure	404	{object}	response.Error
//	@Router		/debts/{id} [delete]
func (h *DebtHandler) Delete(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		handleError(c, err)
		return
	}

	if err := h.debtService.Delete(c.Request.Context(), userID, id); err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "debt deleted", nil)
}

// ListPayments godoc
//
//	@Summary	Payments made against a debt, newest first
//	@Tags		debts
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path		string	true	"Debt ID (UUID)"
//	@Success	200	{object}	response.Success{data=[]dto.DebtPaymentResponseDTO}
//	@Failure	404	{object}	response.Error
//	@Router		/debts/{id}/payments [get]
func (h *DebtHandler) ListPayments(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		handleError(c, err)
		return
	}

	payments, err := h.debtService.ListPayments(c.Request.Context(), userID, id)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "payment list", dto.NewDebtPaymentResponseDTOs(payments))
}

// AddPayment godoc
//
//	@Summary		Record a payment against a debt
//	@Description	Partial payments are fine; more than is still owed is refused. The wallet moves at once.
//	@Tags			debts
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string							true	"Debt ID (UUID)"
//	@Param			request	body		dto.CreateDebtPaymentRequestDTO	true	"Payment data"
//	@Param			date	query		string							false	"The caller's today (YYYY-MM-DD)"
//	@Success		201		{object}	response.Success{data=dto.DebtResponseDTO}
//	@Failure		400		{object}	response.Error
//	@Failure		404		{object}	response.Error
//	@Router			/debts/{id}/payments [post]
func (h *DebtHandler) AddPayment(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		handleError(c, err)
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}

	var req dto.CreateDebtPaymentRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}

	debt, err := h.debtService.AddPayment(c.Request.Context(), userID, id, req.ToInput())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusCreated, "payment recorded", dto.NewDebtResponseDTO(debt, today))
}

// DeletePayment godoc
//
//	@Summary	Remove a mistaken payment
//	@Tags		debts
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id			path		string	true	"Debt ID (UUID)"
//	@Param		paymentId	path		string	true	"Payment ID (UUID)"
//	@Param		date		query		string	false	"The caller's today (YYYY-MM-DD)"
//	@Success	200			{object}	response.Success{data=dto.DebtResponseDTO}
//	@Failure	404			{object}	response.Error
//	@Router		/debts/{id}/payments/{paymentId} [delete]
func (h *DebtHandler) DeletePayment(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		handleError(c, err)
		return
	}
	paymentID, err := parseUUIDParam(c, "paymentId")
	if err != nil {
		handleError(c, err)
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}

	debt, err := h.debtService.DeletePayment(c.Request.Context(), userID, id, paymentID)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "payment removed", dto.NewDebtResponseDTO(debt, today))
}
