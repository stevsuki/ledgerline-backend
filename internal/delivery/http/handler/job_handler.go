package handler

import (
	"crypto/subtle"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/pkg/response"
)

// JobHandler runs scheduled work when the host calls for it, for hosts that stop the
// server between requests and so cannot rely on its own clock.
type JobHandler struct {
	recurringService domain.RecurringService
	secret           string
}

func NewJobHandler(recurringService domain.RecurringService, secret string) *JobHandler {
	return &JobHandler{recurringService: recurringService, secret: secret}
}

// RecordRecurring godoc
//
//	@Summary		Record the automatic payments that are due
//	@Description	Called by the host's cron with `Authorization: Bearer {CRON_SECRET}`. Closed while CRON_SECRET is empty. Safe to repeat: a payment is recorded once.
//	@Tags			jobs
//	@Produce		json
//	@Success		200	{object}	response.Success
//	@Failure		401	{object}	response.Error
//	@Failure		500	{object}	response.Error
//	@Router			/jobs/recurring [get]
func (h *JobHandler) RecordRecurring(c *gin.Context) {
	if !h.authorized(c.GetHeader("Authorization")) {
		handleError(c, domain.ErrAuthRequired)
		return
	}

	count, err := h.recurringService.RecordDue(c.Request.Context(), time.Now())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "recurring payments recorded", gin.H{"recorded": count})
}

func (h *JobHandler) authorized(header string) bool {
	return h.secret != "" && subtle.ConstantTimeCompare([]byte(header), []byte("Bearer "+h.secret)) == 1
}
