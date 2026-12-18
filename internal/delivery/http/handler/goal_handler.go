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

type GoalHandler struct {
	goalService domain.GoalService
}

func NewGoalHandler(goalService domain.GoalService) *GoalHandler {
	return &GoalHandler{goalService: goalService}
}

// todayOf: the caller's day from ?date=, else the server's.
func todayOf(c *gin.Context) (time.Time, bool) {
	var query dto.TodayQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		handleBindError(c, err)
		return time.Time{}, false
	}
	return query.Today(time.Now()), true
}

// List godoc
//
//	@Summary	List goals owned by the logged-in user, with their progress
//	@Tags		goals
//	@Produce	json
//	@Security	BearerAuth
//	@Param		date	query		string	false	"The caller's today (YYYY-MM-DD)"
//	@Success	200		{object}	response.Success{data=[]dto.GoalResponseDTO}
//	@Failure	401		{object}	response.Error
//	@Router		/goals [get]
func (h *GoalHandler) List(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}

	goals, err := h.goalService.List(c.Request.Context(), userID, today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "goal list", dto.NewGoalResponseDTOs(goals, today))
}

// Overview godoc
//
//	@Summary	Goal totals and the savings streak
//	@Tags		goals
//	@Produce	json
//	@Security	BearerAuth
//	@Param		date	query		string	false	"The caller's today (YYYY-MM-DD)"
//	@Success	200		{object}	response.Success{data=dto.GoalOverviewResponseDTO}
//	@Failure	401		{object}	response.Error
//	@Router		/goals/overview [get]
func (h *GoalHandler) Overview(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}

	overview, err := h.goalService.Overview(c.Request.Context(), userID, today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "goal overview", dto.NewGoalOverviewResponseDTO(overview))
}

// GetByID godoc
//
//	@Summary	Goal detail
//	@Tags		goals
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string	true	"Goal ID (UUID)"
//	@Param		date	query		string	false	"The caller's today (YYYY-MM-DD)"
//	@Success	200		{object}	response.Success{data=dto.GoalResponseDTO}
//	@Failure	401		{object}	response.Error
//	@Failure	404		{object}	response.Error
//	@Router		/goals/{id} [get]
func (h *GoalHandler) GetByID(c *gin.Context) {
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

	goal, err := h.goalService.GetByID(c.Request.Context(), userID, id, today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "goal found", dto.NewGoalResponseDTO(goal, today))
}

// Create godoc
//
//	@Summary	Create a goal
//	@Tags		goals
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		date	query		string					false	"The caller's today (YYYY-MM-DD)"
//	@Param		request	body		dto.CreateGoalRequestDTO	true	"Goal data"
//	@Success	201		{object}	response.Success{data=dto.GoalResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	401		{object}	response.Error
//	@Failure	409		{object}	response.Error
//	@Router		/goals [post]
func (h *GoalHandler) Create(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}

	var req dto.CreateGoalRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}

	goal, err := h.goalService.Create(c.Request.Context(), userID, req.ToInput(), today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusCreated, "goal created", dto.NewGoalResponseDTO(goal, today))
}

// Update godoc
//
//	@Summary	Update a goal
//	@Tags		goals
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string					true	"Goal ID (UUID)"
//	@Param		date	query		string					false	"The caller's today (YYYY-MM-DD)"
//	@Param		request	body		dto.UpdateGoalRequestDTO	true	"Fields to update"
//	@Success	200		{object}	response.Success{data=dto.GoalResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	401		{object}	response.Error
//	@Failure	404		{object}	response.Error
//	@Failure	409		{object}	response.Error
//	@Router		/goals/{id} [patch]
func (h *GoalHandler) Update(c *gin.Context) {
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

	var req dto.UpdateGoalRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}

	goal, err := h.goalService.Update(c.Request.Context(), userID, id, req.ToInput(), today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "goal updated", dto.NewGoalResponseDTO(goal, today))
}

// Delete godoc
//
//	@Summary	Delete a goal
//	@Tags		goals
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path		string	true	"Goal ID (UUID)"
//	@Success	200	{object}	response.Success
//	@Failure	401	{object}	response.Error
//	@Failure	404	{object}	response.Error
//	@Router		/goals/{id} [delete]
func (h *GoalHandler) Delete(c *gin.Context) {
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

	if err := h.goalService.Delete(c.Request.Context(), userID, id); err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "goal deleted", nil)
}

// ListContributions godoc
//
//	@Summary	Every contribution to a goal, newest first
//	@Tags		goals
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path		string	true	"Goal ID (UUID)"
//	@Success	200	{object}	response.Success{data=[]dto.GoalContributionResponseDTO}
//	@Failure	401	{object}	response.Error
//	@Failure	404	{object}	response.Error
//	@Router		/goals/{id}/contributions [get]
func (h *GoalHandler) ListContributions(c *gin.Context) {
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

	items, err := h.goalService.ListContributions(c.Request.Context(), userID, id)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "goal contributions", dto.NewGoalContributionResponseDTOs(items))
}

// AddContribution godoc
//
//	@Summary	Put money aside for a goal, or take it back out with a negative amount
//	@Tags		goals
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string							true	"Goal ID (UUID)"
//	@Param		date	query		string							false	"The caller's today (YYYY-MM-DD)"
//	@Param		request	body		dto.CreateContributionRequestDTO	true	"Contribution"
//	@Success	201		{object}	response.Success{data=dto.GoalResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	401		{object}	response.Error
//	@Failure	404		{object}	response.Error
//	@Router		/goals/{id}/contributions [post]
func (h *GoalHandler) AddContribution(c *gin.Context) {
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

	var req dto.CreateContributionRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}

	goal, err := h.goalService.AddContribution(c.Request.Context(), userID, id, req.ToInput(), today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusCreated, "contribution recorded", dto.NewGoalResponseDTO(goal, today))
}

// DeleteContribution godoc
//
//	@Summary	Take back a contribution recorded by mistake
//	@Tags		goals
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id				path		string	true	"Goal ID (UUID)"
//	@Param		contributionId	path		string	true	"Contribution ID (UUID)"
//	@Param		date			query		string	false	"The caller's today (YYYY-MM-DD)"
//	@Success	200				{object}	response.Success{data=dto.GoalResponseDTO}
//	@Failure	400				{object}	response.Error
//	@Failure	401				{object}	response.Error
//	@Failure	404				{object}	response.Error
//	@Router		/goals/{id}/contributions/{contributionId} [delete]
func (h *GoalHandler) DeleteContribution(c *gin.Context) {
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
	contributionID, err := parseUUIDParam(c, "contributionId")
	if err != nil {
		handleError(c, err)
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}

	goal, err := h.goalService.DeleteContribution(c.Request.Context(), userID, id, contributionID, today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "contribution removed", dto.NewGoalResponseDTO(goal, today))
}
