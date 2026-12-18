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

type ImportHandler struct {
	importService domain.ImportService
}

func NewImportHandler(importService domain.ImportService) *ImportHandler {
	return &ImportHandler{importService: importService}
}

// Preview godoc
//
//	@Summary		Read a bank statement CSV without saving anything
//	@Description	Recognises the columns, guesses a category per row, and marks rows that look already recorded.
//	@Tags			transactions
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.PreviewImportRequestDTO	true	"Wallet and file"
//	@Success		200		{object}	response.Success{data=dto.ImportPreviewResponseDTO}
//	@Failure		400		{object}	response.Error
//	@Failure		422		{object}	response.Error
//	@Router			/transactions/import/preview [post]
func (h *ImportHandler) Preview(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}

	var req dto.PreviewImportRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}

	preview, err := h.importService.Preview(c.Request.Context(), userID, req.ToInput(), time.Now())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "statement read", dto.NewImportPreviewResponseDTO(preview))
}

// Import godoc
//
//	@Summary	Save the rows picked from a statement, all of them or none
//	@Tags		transactions
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		request	body		dto.ImportTransactionsRequestDTO	true	"Wallet and rows"
//	@Success	201		{object}	response.Success{data=dto.ImportResultResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	422		{object}	response.Error
//	@Router		/transactions/import [post]
func (h *ImportHandler) Import(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}

	var req dto.ImportTransactionsRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}

	imported, err := h.importService.Import(c.Request.Context(), userID, req.ToInput())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusCreated, "transactions imported", dto.ImportResultResponseDTO{Imported: imported})
}
