package handler

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/dto"
	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/export"
	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/middleware"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/pkg/logger"
	"github.com/stevensuki/ledgerline-backend/pkg/pagination"
	"github.com/stevensuki/ledgerline-backend/pkg/response"
)

type TransactionHandler struct {
	transactionService domain.TransactionService
}

func NewTransactionHandler(transactionService domain.TransactionService) *TransactionHandler {
	return &TransactionHandler{transactionService: transactionService}
}

// List godoc
//
//	@Summary	List transactions owned by the logged-in user
//	@Tags		transactions
//	@Produce	json
//	@Security	BearerAuth
//	@Param		search		query		string	false	"Search by transaction name or note"
//	@Param		sort		query		string	false	"Order: name, amount, note, type, category, wallet, occurred_at, created_at, updated_at. Prefix - for desc"	default(-occurred_at)
//	@Param		page		query		int		false	"Page"							default(1)
//	@Param		per_page	query		int		false	"Items per page"				default(10)
//	@Param		category		query		string	false	"Filter by category ID (UUID)"
//	@Param		wallet			query		string	false	"Filter by wallet ID (UUID)"
//	@Param		type			query		string	false	"Filter by type: income or expense"	Enums(income, expense)
//	@Param		occurred_from	query		string	false	"Filter occurred_at from (RFC3339)"
//	@Param		occurred_to		query		string	false	"Filter occurred_at to (RFC3339)"
//	@Success	200			{object}	response.Success{data=dto.TransactionListResponseDTO}
//	@Failure	400			{object}	response.Error
//	@Failure	401			{object}	response.Error
//	@Router		/transactions [get]
func (h *TransactionHandler) List(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}

	var query dto.ListTransactionsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		handleBindError(c, err)
		return
	}

	orderBy, err := query.OrderBy()
	if err != nil {
		handleError(c, err)
		return
	}

	params := pagination.Params{Page: query.Page, PerPage: query.PerPage}.Normalize()
	filter := query.ToFilter()
	filter.Limit, filter.Offset, filter.OrderBy = params.Limit(), params.Offset(), orderBy

	transactions, total, err := h.transactionService.List(c.Request.Context(), userID, filter)
	if err != nil {
		handleError(c, err)
		return
	}

	summary, err := h.transactionService.Summary(c.Request.Context(), userID, filter)
	if err != nil {
		handleError(c, err)
		return
	}

	body := dto.TransactionListResponseDTO{
		Summary: dto.NewTransactionSummaryResponseDTO(summary),
		Groups:  dto.NewTransactionGroupResponseDTOs(transactions),
	}

	response.Paginated(c, http.StatusOK, "success", body, response.Meta{
		Page:       params.Page,
		PerPage:    params.PerPage,
		TotalItems: total,
		TotalPages: pagination.TotalPages(total, params.PerPage),
	})
}

// Frequent godoc
//
//	@Summary		What you keep recording, to start a new entry from
//	@Description	The latest entry of each name, wallet and category recorded at least twice in 90 days, most used first.
//	@Tags			transactions
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.Success{data=[]dto.TransactionResponseDTO}
//	@Failure		401	{object}	response.Error
//	@Router			/transactions/frequent [get]
func (h *TransactionHandler) Frequent(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}

	transactions, err := h.transactionService.Frequent(c.Request.Context(), userID, time.Now())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "success", dto.NewTransactionResponseDTOs(transactions))
}

// Export godoc
//
//	@Summary		Download transactions as CSV, Excel or PDF
//	@Description	Takes the list's own filters, so the file matches the screen.
//	@Tags			transactions
//	@Produce		text/csv
//	@Produce		application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
//	@Produce		application/pdf
//	@Security		BearerAuth
//	@Param			format			query		string	false	"File format"	Enums(csv, xlsx, pdf)	default(csv)
//	@Param			search			query		string	false	"Search by transaction name or note"
//	@Param			category		query		string	false	"Filter by category ID (UUID)"
//	@Param			wallet			query		string	false	"Filter by wallet ID (UUID)"
//	@Param			type			query		string	false	"Filter by type: income or expense"	Enums(income, expense)
//	@Param			occurred_from	query		string	false	"Filter occurred_at from (RFC3339)"
//	@Param			occurred_to		query		string	false	"Filter occurred_at to (RFC3339)"
//	@Success		200				{file}		file
//	@Failure		400				{object}	response.Error
//	@Failure		401				{object}	response.Error
//	@Router			/transactions/export [get]
func (h *TransactionHandler) Export(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}

	var query dto.ExportTransactionsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		handleBindError(c, err)
		return
	}
	format := query.ExportFormat()

	// The file is finished before its headers go out, so a failure is still an error and not half a file.
	var file bytes.Buffer
	if err := h.writeExport(c, userID, query, format, &file); err != nil {
		handleError(c, err)
		return
	}

	c.Header("Content-Disposition", `attachment; filename="`+export.Filename(format, time.Now())+`"`)
	c.Header("Content-Type", export.ContentType(format))
	c.Status(http.StatusOK)
	if _, err := file.WriteTo(c.Writer); err != nil {
		logger.FromContext(c.Request.Context()).Error("send transaction export", slog.Any("error", err))
	}
}

func (h *TransactionHandler) writeExport(
	c *gin.Context, userID uuid.UUID, query dto.ExportTransactionsQuery, format domain.ExportFormat, out io.Writer,
) error {
	filter := query.ToFilter()
	writer, err := export.New(format, out, export.Period{From: filter.OccurredFrom, To: filter.OccurredTo})
	if err != nil {
		return err
	}
	if err := h.transactionService.Export(c.Request.Context(), userID, filter, format, writer.Write); err != nil {
		return err
	}
	return writer.Close()
}

// GetByID godoc
//
//	@Summary	Transaction detail
//	@Tags		transactions
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path		string	true	"Transaction ID (UUID)"
//	@Success	200	{object}	response.Success{data=dto.TransactionResponseDTO}
//	@Failure	404	{object}	response.Error
//	@Router		/transactions/{id} [get]
func (h *TransactionHandler) GetByID(c *gin.Context) {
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

	transaction, err := h.transactionService.GetByID(c.Request.Context(), id, userID)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "transaction found", dto.NewTransactionResponseDTO(transaction))
}

// Create godoc
//
//	@Summary	Create a transaction
//	@Tags		transactions
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		request	body		dto.CreateTransactionRequestDTO	true	"Transaction data"
//	@Success	201		{object}	response.Success{data=dto.TransactionResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	422		{object}	response.Error
//	@Router		/transactions [post]
func (h *TransactionHandler) Create(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}

	var req dto.CreateTransactionRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}

	transaction, err := h.transactionService.Create(c.Request.Context(), userID, req.ToInput())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusCreated, "transaction created", dto.NewTransactionResponseDTO(transaction))
}

// Update godoc
//
//	@Summary	Update a transaction
//	@Tags		transactions
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string							true	"Transaction ID (UUID)"
//	@Param		request	body		dto.UpdateTransactionRequestDTO	true	"Fields to update"
//	@Success	200		{object}	response.Success{data=dto.TransactionResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	404		{object}	response.Error
//	@Failure	422		{object}	response.Error
//	@Router		/transactions/{id} [patch]
func (h *TransactionHandler) Update(c *gin.Context) {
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

	var req dto.UpdateTransactionRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}

	transaction, err := h.transactionService.Update(c.Request.Context(), id, userID, req.ToInput())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "transaction updated", dto.NewTransactionResponseDTO(transaction))
}

// Delete godoc
//
//	@Summary	Delete a transaction
//	@Tags		transactions
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path		string	true	"Transaction ID (UUID)"
//	@Success	200	{object}	response.Success
//	@Failure	404	{object}	response.Error
//	@Router		/transactions/{id} [delete]
func (h *TransactionHandler) Delete(c *gin.Context) {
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

	if err := h.transactionService.Delete(c.Request.Context(), id, userID); err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "transaction deleted", nil)
}

// Overview godoc
//
//	@Summary	The dashboard's month, beside the month before it
//	@Tags		transactions
//	@Produce	json
//	@Security	BearerAuth
//	@Param		month	query		string	false	"Month to report, as YYYY-MM. Defaults to the current month"
//	@Success	200		{object}	response.Success{data=dto.TransactionOverviewResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	401		{object}	response.Error
//	@Router		/transactions/overview [get]
func (h *TransactionHandler) Overview(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}

	var query dto.OverviewTransactionsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		handleBindError(c, err)
		return
	}

	month, err := query.Period(time.Now())
	if err != nil {
		handleError(c, err)
		return
	}

	overview, err := h.transactionService.Overview(c.Request.Context(), userID, month)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, http.StatusOK, "transaction overview", dto.NewTransactionOverviewResponseDTO(overview))
}

// Trend godoc
//
//	@Summary	Money in and out per period, for the dashboard's bar chart
//	@Tags		transactions
//	@Produce	json
//	@Security	BearerAuth
//	@Param		range	query		string	false	"weekly (the weeks of this month) or monthly (the last six months)"	Enums(weekly, monthly)
//	@Success	200		{object}	response.Success{data=dto.TransactionTrendResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	401		{object}	response.Error
//	@Router		/transactions/trend [get]
func (h *TransactionHandler) Trend(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}

	var query dto.TrendTransactionsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		handleBindError(c, err)
		return
	}

	trendRange := query.TrendRange()
	trend, err := h.transactionService.Trend(c.Request.Context(), userID, trendRange, time.Now())
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, http.StatusOK, "transaction trend", dto.NewTransactionTrendResponseDTO(trendRange, trend))
}
