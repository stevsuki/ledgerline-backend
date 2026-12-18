package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/dto"
	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/middleware"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/pkg/response"
)

type InsightHandler struct {
	insightService domain.InsightService
}

func NewInsightHandler(insightService domain.InsightService) *InsightHandler {
	return &InsightHandler{insightService: insightService}
}

// Get godoc
//
//	@Summary	Six months of spending by category, the savings streak, and what the schedule takes soon
//	@Tags		insights
//	@Produce	json
//	@Security	BearerAuth
//	@Param		date	query		string	false	"The caller's today (YYYY-MM-DD)"
//	@Success	200		{object}	response.Success{data=dto.InsightsResponseDTO}
//	@Failure	401		{object}	response.Error
//	@Failure	403		{object}	response.Error
//	@Router		/insights [get]
func (h *InsightHandler) Get(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}

	insights, err := h.insightService.Insights(c.Request.Context(), userID, today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "insights", dto.NewInsightsResponseDTO(insights))
}
