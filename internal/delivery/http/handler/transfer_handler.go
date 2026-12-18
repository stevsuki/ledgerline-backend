package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/dto"
	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/middleware"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/pkg/pagination"
	"github.com/stevensuki/ledgerline-backend/pkg/response"
)

type TransferHandler struct {
	transferService domain.TransferService
}

func NewTransferHandler(transferService domain.TransferService) *TransferHandler {
	return &TransferHandler{transferService: transferService}
}

// List godoc
//
//	@Summary	Transfers between the logged-in user's wallets, newest first
//	@Tags		transfers
//	@Produce	json
//	@Security	BearerAuth
//	@Param		page		query		int		false	"Page"				default(1)
//	@Param		per_page	query		int		false	"Items per page"	default(10)
//	@Param		wallet		query		string	false	"Either side of the transfer (wallet UUID)"
//	@Success	200			{object}	response.Success{data=[]dto.TransferResponseDTO}
//	@Failure	401			{object}	response.Error
//	@Router		/transfers [get]
func (h *TransferHandler) List(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}

	var query dto.ListTransfersQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		handleBindError(c, err)
		return
	}

	params := pagination.Params{Page: query.Page, PerPage: query.PerPage}.Normalize()
	transfers, total, err := h.transferService.List(c.Request.Context(), userID, domain.TransferFilter{
		WalletID: query.WalletID,
		Limit:    params.Limit(),
		Offset:   params.Offset(),
	})
	if err != nil {
		handleError(c, err)
		return
	}

	response.Paginated(c, http.StatusOK, "success", dto.NewTransferResponseDTOs(transfers), response.Meta{
		Page:       params.Page,
		PerPage:    params.PerPage,
		TotalItems: total,
		TotalPages: pagination.TotalPages(total, params.PerPage),
	})
}

// GetByID godoc
//
//	@Summary	Transfer detail
//	@Tags		transfers
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path		string	true	"Transfer ID (UUID)"
//	@Success	200	{object}	response.Success{data=dto.TransferResponseDTO}
//	@Failure	404	{object}	response.Error
//	@Router		/transfers/{id} [get]
func (h *TransferHandler) GetByID(c *gin.Context) {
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

	transfer, err := h.transferService.GetByID(c.Request.Context(), userID, id)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "transfer found", dto.NewTransferResponseDTO(transfer))
}

// Create godoc
//
//	@Summary		Move money between two wallets
//	@Description	Neither income nor expense: both running balances move and no report counts it.
//	@Tags			transfers
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.SaveTransferRequestDTO	true	"Transfer data"
//	@Success		201		{object}	response.Success{data=dto.TransferResponseDTO}
//	@Failure		400		{object}	response.Error
//	@Failure		422		{object}	response.Error
//	@Router			/transfers [post]
func (h *TransferHandler) Create(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}

	var req dto.SaveTransferRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}

	transfer, err := h.transferService.Create(c.Request.Context(), userID, req.ToInput())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusCreated, "transfer recorded", dto.NewTransferResponseDTO(transfer))
}

// Update godoc
//
//	@Summary	Correct a transfer
//	@Tags		transfers
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string						true	"Transfer ID (UUID)"
//	@Param		request	body		dto.SaveTransferRequestDTO	true	"The whole transfer"
//	@Success	200		{object}	response.Success{data=dto.TransferResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	404		{object}	response.Error
//	@Failure	422		{object}	response.Error
//	@Router		/transfers/{id} [patch]
func (h *TransferHandler) Update(c *gin.Context) {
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

	var req dto.SaveTransferRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}

	transfer, err := h.transferService.Update(c.Request.Context(), userID, id, req.ToInput())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "transfer updated", dto.NewTransferResponseDTO(transfer))
}

// Delete godoc
//
//	@Summary	Delete a transfer
//	@Tags		transfers
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path		string	true	"Transfer ID (UUID)"
//	@Success	200	{object}	response.Success
//	@Failure	404	{object}	response.Error
//	@Router		/transfers/{id} [delete]
func (h *TransferHandler) Delete(c *gin.Context) {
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

	if err := h.transferService.Delete(c.Request.Context(), userID, id); err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "transfer deleted", nil)
}
