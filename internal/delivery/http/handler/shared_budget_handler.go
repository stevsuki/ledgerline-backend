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

type SharedBudgetHandler struct {
	service domain.SharedBudgetService
}

func NewSharedBudgetHandler(service domain.SharedBudgetService) *SharedBudgetHandler {
	return &SharedBudgetHandler{service: service}
}

// callerAndIDs: the signed-in user and every UUID path param named, in order.
func callerAndIDs(c *gin.Context, params ...string) (uuid.UUID, []uuid.UUID, bool) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		handleError(c, domain.ErrAuthRequired)
		return uuid.Nil, nil, false
	}
	ids := make([]uuid.UUID, 0, len(params))
	for _, name := range params {
		id, err := parseUUIDParam(c, name)
		if err != nil {
			handleError(c, err)
			return uuid.Nil, nil, false
		}
		ids = append(ids, id)
	}
	return userID, ids, true
}

// List godoc
//
//	@Summary	Shared budgets the logged-in user is a member of
//	@Tags		shared-budgets
//	@Produce	json
//	@Security	BearerAuth
//	@Success	200	{object}	response.Success{data=[]dto.SharedBudgetSummaryDTO}
//	@Failure	401	{object}	response.Error
//	@Router		/shared-budgets [get]
func (h *SharedBudgetHandler) List(c *gin.Context) {
	userID, _, ok := callerAndIDs(c)
	if !ok {
		return
	}
	budgets, err := h.service.List(c.Request.Context(), userID)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "shared budget list", dto.NewSharedBudgetSummaryDTOs(budgets))
}

// Get godoc
//
//	@Summary	A shared budget with this month's figures, its categories and its members
//	@Tags		shared-budgets
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string	true	"Shared budget ID (UUID)"
//	@Param		date	query		string	false	"The caller's today (YYYY-MM-DD)"
//	@Success	200		{object}	response.Success{data=dto.SharedBudgetResponseDTO}
//	@Failure	401		{object}	response.Error
//	@Failure	404		{object}	response.Error
//	@Router		/shared-budgets/{id} [get]
func (h *SharedBudgetHandler) Get(c *gin.Context) {
	userID, ids, ok := callerAndIDs(c, "id")
	if !ok {
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}
	budget, err := h.service.Get(c.Request.Context(), userID, ids[0], today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "shared budget found", dto.NewSharedBudgetResponseDTO(budget))
}

// Create godoc
//
//	@Summary	Start a shared budget; the caller becomes its owner
//	@Tags		shared-budgets
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		date	query		string							false	"The caller's today (YYYY-MM-DD)"
//	@Param		request	body		dto.CreateSharedBudgetRequestDTO	true	"Shared budget"
//	@Success	201		{object}	response.Success{data=dto.SharedBudgetResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	401		{object}	response.Error
//	@Router		/shared-budgets [post]
func (h *SharedBudgetHandler) Create(c *gin.Context) {
	userID, _, ok := callerAndIDs(c)
	if !ok {
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}
	var req dto.CreateSharedBudgetRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}
	budget, err := h.service.Create(c.Request.Context(), userID, req.ToInput(), today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusCreated, "shared budget created", dto.NewSharedBudgetResponseDTO(budget))
}

// Update godoc
//
//	@Summary	Rename a shared budget (owner only)
//	@Tags		shared-budgets
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string							true	"Shared budget ID (UUID)"
//	@Param		date	query		string							false	"The caller's today (YYYY-MM-DD)"
//	@Param		request	body		dto.UpdateSharedBudgetRequestDTO	true	"Fields to update"
//	@Success	200		{object}	response.Success{data=dto.SharedBudgetResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	403		{object}	response.Error
//	@Failure	404		{object}	response.Error
//	@Router		/shared-budgets/{id} [patch]
func (h *SharedBudgetHandler) Update(c *gin.Context) {
	userID, ids, ok := callerAndIDs(c, "id")
	if !ok {
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}
	var req dto.UpdateSharedBudgetRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}
	budget, err := h.service.Update(c.Request.Context(), userID, ids[0], req.ToInput(), today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "shared budget updated", dto.NewSharedBudgetResponseDTO(budget))
}

// Delete godoc
//
//	@Summary	Delete a shared budget for every member (owner only)
//	@Tags		shared-budgets
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path		string	true	"Shared budget ID (UUID)"
//	@Success	200	{object}	response.Success
//	@Failure	403	{object}	response.Error
//	@Failure	404	{object}	response.Error
//	@Router		/shared-budgets/{id} [delete]
func (h *SharedBudgetHandler) Delete(c *gin.Context) {
	userID, ids, ok := callerAndIDs(c, "id")
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), userID, ids[0]); err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "shared budget deleted", nil)
}

// Leave godoc
//
//	@Summary	Leave a shared budget; what you recorded stays on it
//	@Tags		shared-budgets
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path		string	true	"Shared budget ID (UUID)"
//	@Success	200	{object}	response.Success
//	@Failure	404	{object}	response.Error
//	@Failure	409	{object}	response.Error
//	@Router		/shared-budgets/{id}/leave [post]
func (h *SharedBudgetHandler) Leave(c *gin.Context) {
	userID, ids, ok := callerAndIDs(c, "id")
	if !ok {
		return
	}
	if err := h.service.Leave(c.Request.Context(), userID, ids[0]); err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "left the shared budget", nil)
}

// Invite godoc
//
//	@Summary	Invite somebody by email (owner only); they accept it once signed in
//	@Tags		shared-budgets
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string							true	"Shared budget ID (UUID)"
//	@Param		request	body		dto.InviteSharedMemberRequestDTO	true	"Invitation"
//	@Success	201		{object}	response.Success{data=dto.SharedMemberResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	403		{object}	response.Error
//	@Failure	409		{object}	response.Error
//	@Router		/shared-budgets/{id}/members [post]
func (h *SharedBudgetHandler) Invite(c *gin.Context) {
	userID, ids, ok := callerAndIDs(c, "id")
	if !ok {
		return
	}
	var req dto.InviteSharedMemberRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}
	member, err := h.service.Invite(c.Request.Context(), userID, ids[0], req.Email)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusCreated, "invitation sent", dto.NewSharedMemberResponseDTO(member))
}

// RemoveMember godoc
//
//	@Summary	Remove a member or withdraw an invitation (owner only)
//	@Tags		shared-budgets
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id			path		string	true	"Shared budget ID (UUID)"
//	@Param		memberId	path		string	true	"Member ID (UUID)"
//	@Success	200			{object}	response.Success
//	@Failure	403			{object}	response.Error
//	@Failure	404			{object}	response.Error
//	@Router		/shared-budgets/{id}/members/{memberId} [delete]
func (h *SharedBudgetHandler) RemoveMember(c *gin.Context) {
	userID, ids, ok := callerAndIDs(c, "id", "memberId")
	if !ok {
		return
	}
	if err := h.service.RemoveMember(c.Request.Context(), userID, ids[0], ids[1]); err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "member removed", nil)
}

// ListInvites godoc
//
//	@Summary	Open invitations addressed to the logged-in user's email
//	@Tags		shared-budgets
//	@Produce	json
//	@Security	BearerAuth
//	@Success	200	{object}	response.Success{data=[]dto.SharedInviteResponseDTO}
//	@Failure	401	{object}	response.Error
//	@Router		/shared-budgets/invites [get]
func (h *SharedBudgetHandler) ListInvites(c *gin.Context) {
	userID, _, ok := callerAndIDs(c)
	if !ok {
		return
	}
	invites, err := h.service.ListInvites(c.Request.Context(), userID)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "invitations", dto.NewSharedInviteResponseDTOs(invites))
}

// AcceptInvite godoc
//
//	@Summary	Accept an invitation
//	@Tags		shared-budgets
//	@Produce	json
//	@Security	BearerAuth
//	@Param		inviteId	path		string	true	"Invitation ID (UUID)"
//	@Success	200			{object}	response.Success{data=dto.SharedBudgetSummaryDTO}
//	@Failure	404			{object}	response.Error
//	@Failure	409			{object}	response.Error
//	@Router		/shared-budgets/invites/{inviteId}/accept [post]
func (h *SharedBudgetHandler) AcceptInvite(c *gin.Context) {
	userID, ids, ok := callerAndIDs(c, "inviteId")
	if !ok {
		return
	}
	budget, err := h.service.AcceptInvite(c.Request.Context(), userID, ids[0])
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "invitation accepted",
		dto.NewSharedBudgetSummaryDTOs([]domain.SharedBudget{*budget})[0])
}

// DeclineInvite godoc
//
//	@Summary	Decline an invitation
//	@Tags		shared-budgets
//	@Produce	json
//	@Security	BearerAuth
//	@Param		inviteId	path		string	true	"Invitation ID (UUID)"
//	@Success	200			{object}	response.Success
//	@Failure	404			{object}	response.Error
//	@Router		/shared-budgets/invites/{inviteId}/decline [post]
func (h *SharedBudgetHandler) DeclineInvite(c *gin.Context) {
	userID, ids, ok := callerAndIDs(c, "inviteId")
	if !ok {
		return
	}
	if err := h.service.DeclineInvite(c.Request.Context(), userID, ids[0]); err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "invitation declined", nil)
}

// CreateCategory godoc
//
//	@Summary	Add a category with its monthly limit (owner only)
//	@Tags		shared-budgets
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string								true	"Shared budget ID (UUID)"
//	@Param		request	body		dto.CreateSharedCategoryRequestDTO	true	"Category"
//	@Success	201		{object}	response.Success{data=dto.SharedCategoryResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	403		{object}	response.Error
//	@Failure	409		{object}	response.Error
//	@Router		/shared-budgets/{id}/categories [post]
func (h *SharedBudgetHandler) CreateCategory(c *gin.Context) {
	userID, ids, ok := callerAndIDs(c, "id")
	if !ok {
		return
	}
	var req dto.CreateSharedCategoryRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}
	category, err := h.service.CreateCategory(c.Request.Context(), userID, ids[0], req.ToInput())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusCreated, "shared category created", dto.NewSharedCategoryResponseDTO(category))
}

// UpdateCategory godoc
//
//	@Summary	Rename a category or change its limit (owner only)
//	@Tags		shared-budgets
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id			path		string								true	"Shared budget ID (UUID)"
//	@Param		categoryId	path		string								true	"Category ID (UUID)"
//	@Param		request		body		dto.UpdateSharedCategoryRequestDTO	true	"Fields to update"
//	@Success	200			{object}	response.Success{data=dto.SharedCategoryResponseDTO}
//	@Failure	400			{object}	response.Error
//	@Failure	403			{object}	response.Error
//	@Failure	404			{object}	response.Error
//	@Router		/shared-budgets/{id}/categories/{categoryId} [patch]
func (h *SharedBudgetHandler) UpdateCategory(c *gin.Context) {
	userID, ids, ok := callerAndIDs(c, "id", "categoryId")
	if !ok {
		return
	}
	var req dto.UpdateSharedCategoryRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}
	category, err := h.service.UpdateCategory(c.Request.Context(), userID, ids[0], ids[1], req.ToInput())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "shared category updated", dto.NewSharedCategoryResponseDTO(category))
}

// DeleteCategory godoc
//
//	@Summary	Remove a category with no spending this month (owner only)
//	@Tags		shared-budgets
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id			path		string	true	"Shared budget ID (UUID)"
//	@Param		categoryId	path		string	true	"Category ID (UUID)"
//	@Param		date		query		string	false	"The caller's today (YYYY-MM-DD)"
//	@Success	200			{object}	response.Success
//	@Failure	403			{object}	response.Error
//	@Failure	404			{object}	response.Error
//	@Failure	409			{object}	response.Error
//	@Router		/shared-budgets/{id}/categories/{categoryId} [delete]
func (h *SharedBudgetHandler) DeleteCategory(c *gin.Context) {
	userID, ids, ok := callerAndIDs(c, "id", "categoryId")
	if !ok {
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}
	if err := h.service.DeleteCategory(c.Request.Context(), userID, ids[0], ids[1], today); err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "shared category deleted", nil)
}

// ListEntries godoc
//
//	@Summary	This month's entries, newest first
//	@Tags		shared-budgets
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string	true	"Shared budget ID (UUID)"
//	@Param		date	query		string	false	"The caller's today (YYYY-MM-DD)"
//	@Success	200		{object}	response.Success{data=[]dto.SharedEntryResponseDTO}
//	@Failure	404		{object}	response.Error
//	@Router		/shared-budgets/{id}/entries [get]
func (h *SharedBudgetHandler) ListEntries(c *gin.Context) {
	userID, ids, ok := callerAndIDs(c, "id")
	if !ok {
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}
	entries, err := h.service.ListEntries(c.Request.Context(), userID, ids[0], today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "shared entries", dto.NewSharedEntryResponseDTOs(entries))
}

// AddEntry godoc
//
//	@Summary	Record money put into the pot, or spent from it under a category
//	@Tags		shared-budgets
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string							true	"Shared budget ID (UUID)"
//	@Param		date	query		string							false	"The caller's today (YYYY-MM-DD)"
//	@Param		request	body		dto.CreateSharedEntryRequestDTO	true	"Entry"
//	@Success	201		{object}	response.Success{data=dto.SharedEntryResponseDTO}
//	@Failure	400		{object}	response.Error
//	@Failure	404		{object}	response.Error
//	@Router		/shared-budgets/{id}/entries [post]
func (h *SharedBudgetHandler) AddEntry(c *gin.Context) {
	userID, ids, ok := callerAndIDs(c, "id")
	if !ok {
		return
	}
	today, ok := todayOf(c)
	if !ok {
		return
	}
	var req dto.CreateSharedEntryRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		handleBindError(c, err)
		return
	}
	entry, err := h.service.AddEntry(c.Request.Context(), userID, ids[0], req.ToInput(), today)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusCreated, "entry recorded", dto.NewSharedEntryResponseDTO(entry))
}

// DeleteEntry godoc
//
//	@Summary	Take back an entry (its author, or the owner)
//	@Tags		shared-budgets
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id		path		string	true	"Shared budget ID (UUID)"
//	@Param		entryId	path		string	true	"Entry ID (UUID)"
//	@Success	200		{object}	response.Success
//	@Failure	403		{object}	response.Error
//	@Failure	404		{object}	response.Error
//	@Router		/shared-budgets/{id}/entries/{entryId} [delete]
func (h *SharedBudgetHandler) DeleteEntry(c *gin.Context) {
	userID, ids, ok := callerAndIDs(c, "id", "entryId")
	if !ok {
		return
	}
	if err := h.service.DeleteEntry(c.Request.Context(), userID, ids[0], ids[1]); err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, http.StatusOK, "entry removed", nil)
}
