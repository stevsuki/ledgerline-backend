package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/dto"
	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/middleware"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/pkg/response"
)

type ReminderHandler struct {
	reminderService domain.ReminderService
}

func NewReminderHandler(reminderService domain.ReminderService) *ReminderHandler {
	return &ReminderHandler{reminderService: reminderService}
}

// List godoc
//
//	@Summary	Bills coming due, budgets past their alert, and goals reached or slipping
//	@Tags		reminders
//	@Produce	json
//	@Security	BearerAuth
//	@Param		date	query		string	false	"The caller's today (YYYY-MM-DD)"
//	@Success	200		{object}	response.Success{data=dto.RemindersResponseDTO}
//	@Failure	401		{object}	response.Error
//	@Failure	403		{object}	response.Error
//	@Router		/reminders [get]
func (h *ReminderHandler) List(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}

	reminders, err := h.reminderService.Reminders(c.Request.Context(), userID, today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "reminders", dto.NewRemindersResponseDTO(reminders))
}
