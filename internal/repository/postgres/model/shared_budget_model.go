package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type SharedBudgetModel struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	OwnerID   uuid.UUID `gorm:"type:uuid;not null;index"`
	Name      string    `gorm:"size:100;not null"`
	Currency  string    `gorm:"size:3;not null"`
	CreatedAt time.Time
	CreatedBy *uuid.UUID `gorm:"type:uuid"`
	UpdatedAt time.Time
	UpdatedBy *uuid.UUID     `gorm:"type:uuid"`
	DeletedAt gorm.DeletedAt `gorm:"index"`
	DeletedBy *uuid.UUID     `gorm:"type:uuid"`
}

func (SharedBudgetModel) TableName() string { return "shared_budgets" }

func SharedBudgetFromDomain(b *domain.SharedBudget) SharedBudgetModel {
	return SharedBudgetModel{
		ID:        b.ID,
		OwnerID:   b.OwnerID,
		Name:      b.Name,
		Currency:  string(b.Currency),
		CreatedAt: b.CreatedAt,
		CreatedBy: b.CreatedBy,
		UpdatedAt: b.UpdatedAt,
		UpdatedBy: b.UpdatedBy,
	}
}

// SharedBudgetRow: a budget read back for one viewer, with their place on it.
type SharedBudgetRow struct {
	ID             uuid.UUID
	OwnerID        uuid.UUID
	Name           string
	Currency       string
	ViewerRole     string
	ViewerMemberID uuid.UUID
	ActiveMembers  int
	CreatedAt      time.Time
	CreatedBy      *uuid.UUID
	UpdatedAt      time.Time
	UpdatedBy      *uuid.UUID
}

func (r *SharedBudgetRow) ToDomain() *domain.SharedBudget {
	return &domain.SharedBudget{
		ID:             r.ID,
		OwnerID:        r.OwnerID,
		Name:           r.Name,
		Currency:       domain.Currency(r.Currency),
		ViewerRole:     domain.SharedRole(r.ViewerRole),
		ViewerMemberID: r.ViewerMemberID,
		ActiveMembers:  r.ActiveMembers,
		CreatedAt:      r.CreatedAt,
		CreatedBy:      r.CreatedBy,
		UpdatedAt:      r.UpdatedAt,
		UpdatedBy:      r.UpdatedBy,
	}
}

type SharedMemberModel struct {
	ID             uuid.UUID  `gorm:"type:uuid;primaryKey"`
	SharedBudgetID uuid.UUID  `gorm:"type:uuid;not null;index"`
	UserID         *uuid.UUID `gorm:"type:uuid"`
	Email          string     `gorm:"size:255;not null"`
	Role           string     `gorm:"size:10;not null"`
	Status         string     `gorm:"size:10;not null"`
	InvitedBy      *uuid.UUID `gorm:"type:uuid"`
	JoinedAt       *time.Time
	CreatedAt      time.Time
}

func (SharedMemberModel) TableName() string { return "shared_budget_members" }

func SharedMemberFromDomain(m *domain.SharedMember) SharedMemberModel {
	return SharedMemberModel{
		ID:             m.ID,
		SharedBudgetID: m.SharedBudgetID,
		UserID:         m.UserID,
		Email:          m.Email,
		Role:           string(m.Role),
		Status:         string(m.Status),
		InvitedBy:      m.InvitedBy,
		JoinedAt:       m.JoinedAt,
		CreatedAt:      m.CreatedAt,
	}
}

// SharedMemberRow: a member with the name their account goes by.
type SharedMemberRow struct {
	ID             uuid.UUID
	SharedBudgetID uuid.UUID
	UserID         *uuid.UUID
	Email          string
	FullName       string
	Role           string
	Status         string
	InvitedBy      *uuid.UUID
	JoinedAt       *time.Time
	CreatedAt      time.Time
}

func (r *SharedMemberRow) ToDomain() *domain.SharedMember {
	return &domain.SharedMember{
		ID:             r.ID,
		SharedBudgetID: r.SharedBudgetID,
		UserID:         r.UserID,
		Email:          r.Email,
		FullName:       r.FullName,
		Role:           domain.SharedRole(r.Role),
		Status:         domain.SharedMemberStatus(r.Status),
		InvitedBy:      r.InvitedBy,
		JoinedAt:       r.JoinedAt,
		CreatedAt:      r.CreatedAt,
	}
}

type SharedInviteRow struct {
	MemberID       uuid.UUID
	SharedBudgetID uuid.UUID
	BudgetName     string
	Currency       string
	OwnerName      string
	InvitedAt      time.Time
}

func (r *SharedInviteRow) ToDomain() domain.SharedInvite {
	return domain.SharedInvite{
		MemberID:       r.MemberID,
		SharedBudgetID: r.SharedBudgetID,
		BudgetName:     r.BudgetName,
		Currency:       domain.Currency(r.Currency),
		OwnerName:      r.OwnerName,
		InvitedAt:      r.InvitedAt,
	}
}

type SharedCategoryModel struct {
	ID             uuid.UUID `gorm:"type:uuid;primaryKey"`
	SharedBudgetID uuid.UUID `gorm:"type:uuid;not null;index"`
	Name           string    `gorm:"size:100;not null"`
	MonthlyLimit   int64     `gorm:"not null"`
	CreatedAt      time.Time
	CreatedBy      *uuid.UUID `gorm:"type:uuid"`
	UpdatedAt      time.Time
	UpdatedBy      *uuid.UUID     `gorm:"type:uuid"`
	DeletedAt      gorm.DeletedAt `gorm:"index"`
	DeletedBy      *uuid.UUID     `gorm:"type:uuid"`
}

func (SharedCategoryModel) TableName() string { return "shared_budget_categories" }

func SharedCategoryFromDomain(c *domain.SharedCategory) SharedCategoryModel {
	return SharedCategoryModel{
		ID:             c.ID,
		SharedBudgetID: c.SharedBudgetID,
		Name:           c.Name,
		MonthlyLimit:   c.MonthlyLimit,
		CreatedAt:      c.CreatedAt,
	}
}

// SharedCategoryRow: a category with what was spent under it over the window read.
type SharedCategoryRow struct {
	ID             uuid.UUID
	SharedBudgetID uuid.UUID
	Name           string
	MonthlyLimit   int64
	Spent          int64
	CreatedAt      time.Time
}

func (r *SharedCategoryRow) ToDomain() *domain.SharedCategory {
	return &domain.SharedCategory{
		ID:             r.ID,
		SharedBudgetID: r.SharedBudgetID,
		Name:           r.Name,
		MonthlyLimit:   r.MonthlyLimit,
		Spent:          r.Spent,
		CreatedAt:      r.CreatedAt,
	}
}

type SharedEntryModel struct {
	ID             uuid.UUID  `gorm:"type:uuid;primaryKey"`
	SharedBudgetID uuid.UUID  `gorm:"type:uuid;not null;index"`
	UserID         *uuid.UUID `gorm:"type:uuid"`
	Kind           string     `gorm:"size:12;not null"`
	CategoryID     *uuid.UUID `gorm:"type:uuid"`
	Amount         int64      `gorm:"not null"`
	OccurredOn     time.Time  `gorm:"type:date;not null"`
	Note           string     `gorm:"size:255;not null;default:''"`
	CreatedAt      time.Time
	CreatedBy      *uuid.UUID `gorm:"type:uuid"`
}

func (SharedEntryModel) TableName() string { return "shared_budget_entries" }

func SharedEntryFromDomain(e *domain.SharedEntry) SharedEntryModel {
	return SharedEntryModel{
		ID:             e.ID,
		SharedBudgetID: e.SharedBudgetID,
		UserID:         e.UserID,
		Kind:           string(e.Kind),
		CategoryID:     e.CategoryID,
		Amount:         e.Amount,
		OccurredOn:     e.OccurredOn,
		Note:           e.Note,
		CreatedAt:      e.CreatedAt,
		CreatedBy:      e.CreatedBy,
	}
}

// SharedEntryRow: an entry with the names of who recorded it and what it was filed under.
type SharedEntryRow struct {
	ID             uuid.UUID
	SharedBudgetID uuid.UUID
	UserID         *uuid.UUID
	MemberName     string
	Kind           string
	CategoryID     *uuid.UUID
	CategoryName   string
	Amount         int64
	OccurredOn     time.Time
	Note           string
	CreatedAt      time.Time
	CreatedBy      *uuid.UUID
}

func (r *SharedEntryRow) ToDomain() *domain.SharedEntry {
	return &domain.SharedEntry{
		ID:             r.ID,
		SharedBudgetID: r.SharedBudgetID,
		UserID:         r.UserID,
		MemberName:     r.MemberName,
		Kind:           domain.SharedEntryKind(r.Kind),
		CategoryID:     r.CategoryID,
		CategoryName:   r.CategoryName,
		Amount:         r.Amount,
		OccurredOn:     r.OccurredOn,
		Note:           r.Note,
		CreatedAt:      r.CreatedAt,
		CreatedBy:      r.CreatedBy,
	}
}

// SharedUserSumRow: one recording user's totals over a window.
type SharedUserSumRow struct {
	UserID      *uuid.UUID
	Spent       int64
	Contributed int64
}
