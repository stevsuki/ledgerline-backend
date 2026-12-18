package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// SharedRole: what a person may do on a shared budget.
type SharedRole string

const (
	// SharedRoleOwner manages the members and the categories, and may delete the budget.
	SharedRoleOwner SharedRole = "owner"
	// SharedRoleMember records entries and may leave.
	SharedRoleMember SharedRole = "member"
)

// SharedMemberStatus: an invitation not yet taken up, or a member.
type SharedMemberStatus string

const (
	SharedMemberInvited SharedMemberStatus = "invited"
	SharedMemberActive  SharedMemberStatus = "active"
)

// SharedEntryKind: which way money moved through the pot.
type SharedEntryKind string

const (
	SharedEntryContribution SharedEntryKind = "contribution"
	SharedEntryExpense      SharedEntryKind = "expense"
)

func (k SharedEntryKind) Valid() bool {
	return k == SharedEntryContribution || k == SharedEntryExpense
}

// SharedBudget: a budget several accounts keep together, read for one month and one viewer.
type SharedBudget struct {
	ID       uuid.UUID
	OwnerID  uuid.UUID
	Name     string
	Currency Currency

	// The viewer's own place on it.
	ViewerRole     SharedRole
	ViewerMemberID uuid.UUID

	// ActiveMembers: filled on the list, where members are not read one by one.
	ActiveMembers int

	// The month every figure below is summed over.
	Month       time.Time
	Categories  []SharedCategory
	Members     []SharedMember
	Spent       int64
	Contributed int64
	// What people no longer on the budget recorded this month, so the member split still adds up.
	FormerSpent       int64
	FormerContributed int64

	CreatedAt time.Time
	CreatedBy *uuid.UUID
	UpdatedAt time.Time
	UpdatedBy *uuid.UUID
}

// Limit: the budget's limit is the sum of its categories' limits.
func (b SharedBudget) Limit() int64 {
	var total int64
	for _, category := range b.Categories {
		total += category.MonthlyLimit
	}
	return total
}

// Balance: what was put into the pot this month and not yet spent; negative when overspent.
func (b SharedBudget) Balance() int64 {
	return b.Contributed - b.Spent
}

// UsedPercent: spent against the limit, floored; 0 with no limit to measure against.
func (b SharedBudget) UsedPercent() int {
	return usedPercent(b.Spent, b.Limit())
}

func (b SharedBudget) IsOwner() bool {
	return b.ViewerRole == SharedRoleOwner
}

func usedPercent(spent, limit int64) int {
	if limit <= 0 || spent <= 0 {
		return 0
	}
	return int(spent * percentWhole / limit)
}

// SharedCategory: a bucket the budget's limit is split into.
type SharedCategory struct {
	ID             uuid.UUID
	SharedBudgetID uuid.UUID
	Name           string
	MonthlyLimit   int64
	// Spent: this month's expenses filed under it.
	Spent     int64
	CreatedAt time.Time
}

func (c SharedCategory) UsedPercent() int {
	return usedPercent(c.Spent, c.MonthlyLimit)
}

// SharedMember: one person on a budget, or one invitation to it.
type SharedMember struct {
	ID             uuid.UUID
	SharedBudgetID uuid.UUID
	// UserID is nil while the invitation is open.
	UserID    *uuid.UUID
	Email     string
	FullName  string
	Role      SharedRole
	Status    SharedMemberStatus
	InvitedBy *uuid.UUID
	JoinedAt  *time.Time
	CreatedAt time.Time
	// This month's figures, zero for an invitation.
	Contributed int64
	Spent       int64
}

// SharedInvite: an open invitation, as the person it is addressed to sees it.
type SharedInvite struct {
	MemberID       uuid.UUID
	SharedBudgetID uuid.UUID
	BudgetName     string
	Currency       Currency
	OwnerName      string
	InvitedAt      time.Time
}

// SharedEntry: money put into the pot, or spent from it under a category.
type SharedEntry struct {
	ID             uuid.UUID
	SharedBudgetID uuid.UUID
	// UserID: who recorded it; nil once their account is gone.
	UserID       *uuid.UUID
	MemberName   string
	Kind         SharedEntryKind
	CategoryID   *uuid.UUID
	CategoryName string
	Amount       int64
	OccurredOn   time.Time
	Note         string
	CreatedAt    time.Time
	CreatedBy    *uuid.UUID
	// CanDelete: whether the reader may take it back — its author, or the owner.
	CanDelete bool
}

// SharedMonthSums: the month's totals, and each recording user's share of them.
type SharedMonthSums struct {
	Spent       int64
	Contributed int64
	ByUser      map[uuid.UUID]SharedUserSums
}

type SharedUserSums struct {
	Spent       int64
	Contributed int64
}

type SharedBudgetRepository interface {
	// ListForUser: every budget the user is an active member of, with their role and the member count.
	ListForUser(ctx context.Context, userID uuid.UUID) ([]SharedBudget, error)
	// GetForUser: the budget's header, only when the user is an active member of it.
	GetForUser(ctx context.Context, id, userID uuid.UUID) (*SharedBudget, error)
	Create(ctx context.Context, budget *SharedBudget) error
	Update(ctx context.Context, budget *SharedBudget) error
	Delete(ctx context.Context, id uuid.UUID) error

	ListMembers(ctx context.Context, budgetID uuid.UUID) ([]SharedMember, error)
	GetMember(ctx context.Context, id, budgetID uuid.UUID) (*SharedMember, error)
	CreateMember(ctx context.Context, member *SharedMember) error
	DeleteMember(ctx context.Context, id, budgetID uuid.UUID) error
	// ListInvites: open invitations addressed to an email, newest first.
	ListInvites(ctx context.Context, email string) ([]SharedInvite, error)
	// GetInvite: an open invitation, only when it is addressed to the email given.
	GetInvite(ctx context.Context, memberID uuid.UUID, email string) (*SharedMember, error)
	// Activate: turns an invitation into a membership for the user.
	Activate(ctx context.Context, memberID, userID uuid.UUID) error

	// ListCategories: the live categories, each with what was spent under it in [from, until),
	// and any removed one that was spent under in that window.
	ListCategories(ctx context.Context, budgetID uuid.UUID, from, until time.Time) ([]SharedCategory, error)
	GetCategory(ctx context.Context, id, budgetID uuid.UUID) (*SharedCategory, error)
	CreateCategory(ctx context.Context, category *SharedCategory) error
	UpdateCategory(ctx context.Context, category *SharedCategory) error
	DeleteCategory(ctx context.Context, id, budgetID uuid.UUID) error
	// CountCategoryEntries: expenses filed under a category in [from, until).
	CountCategoryEntries(ctx context.Context, categoryID uuid.UUID, from, until time.Time) (int64, error)

	// MonthSums: the totals over [from, until), and per recording user.
	MonthSums(ctx context.Context, budgetID uuid.UUID, from, until time.Time) (SharedMonthSums, error)
	// ListEntries: entries in [from, until), newest first.
	ListEntries(ctx context.Context, budgetID uuid.UUID, from, until time.Time) ([]SharedEntry, error)
	GetEntry(ctx context.Context, id, budgetID uuid.UUID) (*SharedEntry, error)
	CreateEntry(ctx context.Context, entry *SharedEntry) error
	DeleteEntry(ctx context.Context, id, budgetID uuid.UUID) error
}

type CreateSharedBudgetInput struct {
	Name     string
	Currency Currency
}

type UpdateSharedBudgetInput struct {
	Name *string
}

type SharedCategoryInput struct {
	Name         *string
	MonthlyLimit *int64
}

type CreateSharedEntryInput struct {
	Kind       SharedEntryKind
	CategoryID *uuid.UUID
	Amount     int64
	OccurredOn *time.Time
	Note       string
}

type SharedBudgetService interface {
	List(ctx context.Context, userID uuid.UUID) ([]SharedBudget, error)
	// Get: the budget with every figure, summed over the month today falls in.
	Get(ctx context.Context, userID, id uuid.UUID, today time.Time) (*SharedBudget, error)
	Create(ctx context.Context, userID uuid.UUID, input CreateSharedBudgetInput, today time.Time) (*SharedBudget, error)
	Update(ctx context.Context, userID, id uuid.UUID, input UpdateSharedBudgetInput, today time.Time) (*SharedBudget, error)
	Delete(ctx context.Context, userID, id uuid.UUID) error
	Leave(ctx context.Context, userID, id uuid.UUID) error

	Invite(ctx context.Context, userID, id uuid.UUID, email string) (*SharedMember, error)
	RemoveMember(ctx context.Context, userID, id, memberID uuid.UUID) error
	ListInvites(ctx context.Context, userID uuid.UUID) ([]SharedInvite, error)
	AcceptInvite(ctx context.Context, userID, memberID uuid.UUID) (*SharedBudget, error)
	DeclineInvite(ctx context.Context, userID, memberID uuid.UUID) error

	CreateCategory(ctx context.Context, userID, id uuid.UUID, input SharedCategoryInput) (*SharedCategory, error)
	UpdateCategory(ctx context.Context, userID, id, categoryID uuid.UUID, input SharedCategoryInput) (*SharedCategory, error)
	DeleteCategory(ctx context.Context, userID, id, categoryID uuid.UUID, today time.Time) error

	ListEntries(ctx context.Context, userID, id uuid.UUID, today time.Time) ([]SharedEntry, error)
	AddEntry(ctx context.Context, userID, id uuid.UUID, input CreateSharedEntryInput, today time.Time) (*SharedEntry, error)
	DeleteEntry(ctx context.Context, userID, id, entryID uuid.UUID) error
}
