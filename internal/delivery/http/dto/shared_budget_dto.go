package dto

import (
	"github.com/google/uuid"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type CreateSharedBudgetRequestDTO struct {
	Name     string `json:"name" binding:"required,max=100" example:"Household"`
	Currency string `json:"currency" binding:"required,oneof=IDR USD SGD" example:"IDR"`
}

func (c CreateSharedBudgetRequestDTO) ToInput() domain.CreateSharedBudgetInput {
	return domain.CreateSharedBudgetInput{Name: c.Name, Currency: domain.Currency(c.Currency)}
}

type UpdateSharedBudgetRequestDTO struct {
	Name *string `json:"name" binding:"omitempty,max=100" example:"Household"`
}

func (c UpdateSharedBudgetRequestDTO) ToInput() domain.UpdateSharedBudgetInput {
	return domain.UpdateSharedBudgetInput{Name: c.Name}
}

type InviteSharedMemberRequestDTO struct {
	Email string `json:"email" binding:"required,email,max=255" example:"sari@example.com"`
}

type CreateSharedCategoryRequestDTO struct {
	Name         string `json:"name" binding:"required,max=100" example:"Groceries"`
	MonthlyLimit int64  `json:"monthly_limit" binding:"required" example:"2500000"`
}

func (c CreateSharedCategoryRequestDTO) ToInput() domain.SharedCategoryInput {
	return domain.SharedCategoryInput{Name: &c.Name, MonthlyLimit: &c.MonthlyLimit}
}

type UpdateSharedCategoryRequestDTO struct {
	Name         *string `json:"name" binding:"omitempty,max=100" example:"Groceries"`
	MonthlyLimit *int64  `json:"monthly_limit" binding:"omitempty" example:"2500000"`
}

func (c UpdateSharedCategoryRequestDTO) ToInput() domain.SharedCategoryInput {
	return domain.SharedCategoryInput{Name: c.Name, MonthlyLimit: c.MonthlyLimit}
}

type CreateSharedEntryRequestDTO struct {
	Kind string `json:"kind" binding:"required,oneof=contribution expense" example:"expense"`
	// CategoryID: required for an expense, ignored for a contribution.
	CategoryID *uuid.UUID `json:"category_id" example:"b0000000-0000-0000-0000-000000000002"`
	// Amount: always positive; the kind says which way it went.
	Amount     int64   `json:"amount" binding:"required" example:"350000"`
	OccurredOn *string `json:"occurred_on" binding:"omitempty,datetime=2006-01-02" example:"2026-08-25"`
	Note       string  `json:"note" binding:"omitempty,max=255" example:"Weekly groceries"`
}

func (c CreateSharedEntryRequestDTO) ToInput() domain.CreateSharedEntryInput {
	categoryID := c.CategoryID
	if domain.SharedEntryKind(c.Kind) == domain.SharedEntryContribution {
		categoryID = nil
	}
	return domain.CreateSharedEntryInput{
		Kind:       domain.SharedEntryKind(c.Kind),
		CategoryID: categoryID,
		Amount:     c.Amount,
		OccurredOn: optionalDate(c.OccurredOn),
		Note:       c.Note,
	}
}

// SharedBudgetSummaryDTO: one budget on the list, without its figures.
type SharedBudgetSummaryDTO struct {
	ID            uuid.UUID `json:"id" example:"b0000000-0000-0000-0000-000000000002"`
	Name          string    `json:"name" example:"Household"`
	Currency      string    `json:"currency" example:"IDR" enum:"IDR,USD,SGD"`
	Role          string    `json:"role" example:"owner" enum:"owner,member"`
	ActiveMembers int       `json:"active_members" example:"2"`
}

func NewSharedBudgetSummaryDTOs(budgets []domain.SharedBudget) []SharedBudgetSummaryDTO {
	out := make([]SharedBudgetSummaryDTO, 0, len(budgets))
	for _, b := range budgets {
		out = append(out, SharedBudgetSummaryDTO{
			ID:            b.ID,
			Name:          b.Name,
			Currency:      string(b.Currency),
			Role:          string(b.ViewerRole),
			ActiveMembers: b.ActiveMembers,
		})
	}
	return out
}

type SharedCategoryResponseDTO struct {
	ID           uuid.UUID `json:"id" example:"b0000000-0000-0000-0000-000000000002"`
	Name         string    `json:"name" example:"Groceries"`
	MonthlyLimit int64     `json:"monthly_limit" example:"2500000"`
	Spent        int64     `json:"spent" example:"1640000"`
	UsedPercent  int       `json:"used_percent" example:"65"`
}

func NewSharedCategoryResponseDTO(c *domain.SharedCategory) SharedCategoryResponseDTO {
	return SharedCategoryResponseDTO{
		ID:           c.ID,
		Name:         c.Name,
		MonthlyLimit: c.MonthlyLimit,
		Spent:        c.Spent,
		UsedPercent:  c.UsedPercent(),
	}
}

type SharedMemberResponseDTO struct {
	ID          uuid.UUID `json:"id" example:"b0000000-0000-0000-0000-000000000002"`
	Name        string    `json:"name" example:"Sari Puspita"`
	Email       string    `json:"email" example:"sari@example.com"`
	Role        string    `json:"role" example:"member" enum:"owner,member"`
	Status      string    `json:"status" example:"active" enum:"invited,active"`
	IsYou       bool      `json:"is_you" example:"false"`
	Contributed int64     `json:"contributed" example:"4000000"`
	Spent       int64     `json:"spent" example:"2890000"`
	// Since: when the invitation was taken up; the invitation's own date while it is open.
	Since string `json:"since" example:"2026-08-01"`
}

func newSharedMemberResponseDTO(m *domain.SharedMember, viewerMemberID uuid.UUID) SharedMemberResponseDTO {
	since := m.CreatedAt
	if m.JoinedAt != nil {
		since = *m.JoinedAt
	}
	return SharedMemberResponseDTO{
		ID:          m.ID,
		Name:        m.FullName,
		Email:       m.Email,
		Role:        string(m.Role),
		Status:      string(m.Status),
		IsYou:       m.ID == viewerMemberID,
		Contributed: m.Contributed,
		Spent:       m.Spent,
		Since:       since.Format(dateLayout),
	}
}

func NewSharedMemberResponseDTO(m *domain.SharedMember) SharedMemberResponseDTO {
	return newSharedMemberResponseDTO(m, uuid.Nil)
}

type SharedBudgetResponseDTO struct {
	ID             uuid.UUID `json:"id" example:"b0000000-0000-0000-0000-000000000002"`
	Name           string    `json:"name" example:"Household"`
	Currency       string    `json:"currency" example:"IDR" enum:"IDR,USD,SGD"`
	Role           string    `json:"role" example:"owner" enum:"owner,member"`
	ViewerMemberID uuid.UUID `json:"viewer_member_id" example:"b0000000-0000-0000-0000-000000000002"`
	// Month: the first day of the month every figure is summed over.
	Month       string `json:"month" example:"2026-08-01"`
	Limit       int64  `json:"limit" example:"9000000"`
	Spent       int64  `json:"spent" example:"7240000"`
	Contributed int64  `json:"contributed" example:"9000000"`
	// Balance: contributed minus spent this month; negative when the pot is overspent.
	Balance     int64 `json:"balance" example:"1760000"`
	UsedPercent int   `json:"used_percent" example:"80"`
	// FormerSpent / FormerContributed: recorded this month by people no longer on the budget.
	FormerSpent       int64                       `json:"former_spent" example:"0"`
	FormerContributed int64                       `json:"former_contributed" example:"0"`
	ActiveMembers     int                         `json:"active_members" example:"2"`
	Categories        []SharedCategoryResponseDTO `json:"categories"`
	Members           []SharedMemberResponseDTO   `json:"members"`
}

func NewSharedBudgetResponseDTO(b *domain.SharedBudget) SharedBudgetResponseDTO {
	categories := make([]SharedCategoryResponseDTO, 0, len(b.Categories))
	for i := range b.Categories {
		categories = append(categories, NewSharedCategoryResponseDTO(&b.Categories[i]))
	}
	members := make([]SharedMemberResponseDTO, 0, len(b.Members))
	for i := range b.Members {
		members = append(members, newSharedMemberResponseDTO(&b.Members[i], b.ViewerMemberID))
	}

	return SharedBudgetResponseDTO{
		ID:                b.ID,
		Name:              b.Name,
		Currency:          string(b.Currency),
		Role:              string(b.ViewerRole),
		ViewerMemberID:    b.ViewerMemberID,
		Month:             b.Month.Format(dateLayout),
		Limit:             b.Limit(),
		Spent:             b.Spent,
		Contributed:       b.Contributed,
		Balance:           b.Balance(),
		UsedPercent:       b.UsedPercent(),
		FormerSpent:       b.FormerSpent,
		FormerContributed: b.FormerContributed,
		ActiveMembers:     b.ActiveMembers,
		Categories:        categories,
		Members:           members,
	}
}

type SharedInviteResponseDTO struct {
	ID         uuid.UUID `json:"id" example:"b0000000-0000-0000-0000-000000000002"`
	BudgetID   uuid.UUID `json:"budget_id" example:"b0000000-0000-0000-0000-000000000002"`
	BudgetName string    `json:"budget_name" example:"Household"`
	Currency   string    `json:"currency" example:"IDR" enum:"IDR,USD,SGD"`
	OwnerName  string    `json:"owner_name" example:"Rangga Aditama"`
	InvitedAt  string    `json:"invited_at" example:"2026-08-20"`
}

func NewSharedInviteResponseDTOs(invites []domain.SharedInvite) []SharedInviteResponseDTO {
	out := make([]SharedInviteResponseDTO, 0, len(invites))
	for _, invite := range invites {
		out = append(out, SharedInviteResponseDTO{
			ID:         invite.MemberID,
			BudgetID:   invite.SharedBudgetID,
			BudgetName: invite.BudgetName,
			Currency:   string(invite.Currency),
			OwnerName:  invite.OwnerName,
			InvitedAt:  invite.InvitedAt.Format(dateLayout),
		})
	}
	return out
}

type SharedEntryResponseDTO struct {
	ID           uuid.UUID  `json:"id" example:"b0000000-0000-0000-0000-000000000002"`
	Kind         string     `json:"kind" example:"expense" enum:"contribution,expense"`
	CategoryID   *uuid.UUID `json:"category_id" example:"b0000000-0000-0000-0000-000000000002"`
	CategoryName string     `json:"category_name" example:"Groceries"`
	MemberName   string     `json:"member_name" example:"Sari Puspita"`
	Amount       int64      `json:"amount" example:"350000"`
	OccurredOn   string     `json:"occurred_on" example:"2026-08-25"`
	Note         string     `json:"note" example:"Weekly groceries"`
	CanDelete    bool       `json:"can_delete" example:"true"`
}

func NewSharedEntryResponseDTO(e *domain.SharedEntry) SharedEntryResponseDTO {
	return SharedEntryResponseDTO{
		ID:           e.ID,
		Kind:         string(e.Kind),
		CategoryID:   e.CategoryID,
		CategoryName: e.CategoryName,
		MemberName:   e.MemberName,
		Amount:       e.Amount,
		OccurredOn:   e.OccurredOn.Format(dateLayout),
		Note:         e.Note,
		CanDelete:    e.CanDelete,
	}
}

func NewSharedEntryResponseDTOs(entries []domain.SharedEntry) []SharedEntryResponseDTO {
	out := make([]SharedEntryResponseDTO, 0, len(entries))
	for i := range entries {
		out = append(out, NewSharedEntryResponseDTO(&entries[i]))
	}
	return out
}
