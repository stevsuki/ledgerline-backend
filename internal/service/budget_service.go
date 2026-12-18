package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type BudgetService struct {
	budgetRepo   domain.BudgetRepository
	categoryRepo domain.CategoryRepository
	auditLogRepo domain.AuditLogRepository
	currencies   domain.BaseCurrencyReader
}

func NewBudgetService(
	budgetRepo domain.BudgetRepository,
	categoryRepo domain.CategoryRepository,
	auditLogRepo domain.AuditLogRepository,
	currencies domain.BaseCurrencyReader,
) domain.BudgetService {
	return &BudgetService{budgetRepo: budgetRepo, categoryRepo: categoryRepo, auditLogRepo: auditLogRepo, currencies: currencies}
}

func (s *BudgetService) List(ctx context.Context, userID uuid.UUID) ([]domain.Budget, error) {
	return s.budgetRepo.List(ctx, userID)
}

func (s *BudgetService) GetByID(ctx context.Context, userID, id uuid.UUID) (*domain.Budget, error) {
	return s.budgetRepo.GetByID(ctx, id, userID)
}

func (s *BudgetService) Create(ctx context.Context, userID uuid.UUID, input domain.CreateBudgetInput) (*domain.Budget, error) {
	if !input.Currency.Valid() {
		return nil, domain.InvalidInput(domain.CodeBudgetInvalidCurrency, "budget currency must be IDR, USD, or SGD").WithField("currency")
	}

	if err := checkBudgetLimits(input.MonthlyLimit, input.AlertThresholdPercent, input.IsFixed); err != nil {
		return nil, err
	}

	categoryID, err := s.checkCategory(ctx, userID, input.CategoryID)
	if err != nil {
		return nil, err
	}
	input.CategoryID = categoryID

	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generate id: %w", err)
	}

	budget := &domain.Budget{
		ID:                    id,
		UserID:                userID,
		CategoryID:            input.CategoryID,
		Currency:              input.Currency,
		MonthlyLimit:          input.MonthlyLimit,
		AlertThresholdPercent: input.AlertThresholdPercent,
		IsFixed:               input.IsFixed,
		Rollover:              input.Rollover,
	}

	if err := s.budgetRepo.Create(ctx, budget); err != nil {
		return nil, err
	}

	created, err := s.budgetRepo.GetByID(ctx, budget.ID, userID)
	if err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleBudgets, domain.AuditVerbCreate, budgetRecordOf(created))
	return created, nil
}

func (s *BudgetService) Update(ctx context.Context, userID, id uuid.UUID, input domain.UpdateBudgetInput) (*domain.Budget, error) {
	budget, err := s.GetByID(ctx, userID, id)
	if err != nil {
		return nil, err
	}

	previousLimit := domain.Money{Amount: budget.MonthlyLimit, Currency: budget.Currency}

	if input.CategoryID != nil {
		categoryID, err := s.checkCategory(ctx, userID, *input.CategoryID)
		if err != nil {
			return nil, err
		}
		budget.CategoryID = categoryID
	}

	if input.Currency != nil {
		if !input.Currency.Valid() {
			return nil, domain.InvalidInput(domain.CodeBudgetInvalidCurrency, "budget currency must be IDR, USD, or SGD").WithField("currency")
		}
		budget.Currency = *input.Currency
	}

	if input.MonthlyLimit != nil {
		budget.MonthlyLimit = *input.MonthlyLimit
	}

	if input.AlertThresholdPercent != nil {
		budget.AlertThresholdPercent = *input.AlertThresholdPercent
	}

	if input.IsFixed != nil {
		budget.IsFixed = *input.IsFixed
	}

	if input.Rollover != nil {
		budget.Rollover = *input.Rollover
	}

	if err := checkBudgetLimits(budget.MonthlyLimit, budget.AlertThresholdPercent, budget.IsFixed); err != nil {
		return nil, err
	}

	if err := s.budgetRepo.Update(ctx, budget); err != nil {
		return nil, err
	}

	updated, err := s.budgetRepo.GetByID(ctx, budget.ID, userID)
	if err != nil {
		return nil, err
	}

	var detail domain.AuditDetail = budgetRecordOf(updated)
	if limit := (domain.Money{Amount: updated.MonthlyLimit, Currency: updated.Currency}); limit != previousLimit {
		detail = domain.NewLimitChangeDetail(updated.CategoryName, previousLimit, limit)
	}
	recordAction(ctx, s.auditLogRepo, domain.AuditModuleBudgets, domain.AuditVerbUpdate, detail)
	return updated, nil
}

func (s *BudgetService) Delete(ctx context.Context, userID, id uuid.UUID) error {
	budget, err := s.budgetRepo.GetByID(ctx, id, userID)
	if err != nil {
		return err
	}
	if err := s.budgetRepo.Delete(ctx, id, userID); err != nil {
		return err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleBudgets, domain.AuditVerbDelete, budgetRecordOf(budget))
	return nil
}

// budgetRecordOf: a budget is named by the category it limits.
func budgetRecordOf(budget *domain.Budget) domain.RecordDetail {
	detail := domain.NewRecordDetail(domain.RecordTypeBudget, budget.CategoryName)
	detail.Note = "limit " + domain.Money{Amount: budget.MonthlyLimit, Currency: budget.Currency}.String()
	return detail
}

func (s *BudgetService) Overview(ctx context.Context, userID uuid.UUID) (domain.BudgetOverview, error) {
	usages, err := s.budgetRepo.Usage(ctx, userID)
	if err != nil {
		return domain.BudgetOverview{}, err
	}
	base, err := s.currencies.BaseCurrency(ctx, userID)
	if err != nil {
		return domain.BudgetOverview{}, err
	}
	return budgetOverviewOf(usages, base, time.Now()), nil
}

// checkCategory: the category a budget will limit, resolved to an id this account owns.
func (s *BudgetService) checkCategory(
	ctx context.Context, userID, categoryID uuid.UUID,
) (uuid.UUID, error) {
	category, err := s.categoryRepo.ResolveForUser(ctx, userID, categoryID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return uuid.Nil, domain.InvalidInput(domain.CodeBudgetInvalidCategory,
				"category_id does not refer to one of your categories").WithField("category_id")
		}
		return uuid.Nil, err
	}

	if category.Type != domain.CategoryTypeExpense {
		return uuid.Nil, domain.InvalidInput(domain.CodeBudgetInvalidCategory,
			"a budget can only limit an expense category").WithField("category_id")
	}
	return category.ID, nil
}

func checkBudgetLimits(monthlyLimit int64, threshold int, isFixed bool) error {
	if monthlyLimit <= 0 {
		return domain.InvalidInput(domain.CodeBudgetInvalidLimit,
			"monthly_limit must be greater than 0").WithField("monthly_limit")
	}

	if threshold < domain.MinAlertThresholdPercent || threshold > domain.MaxAlertThresholdPercent {
		return domain.InvalidInput(domain.CodeBudgetInvalidThreshold,
			fmt.Sprintf("alert_threshold_percent must be between %d and %d",
				domain.MinAlertThresholdPercent, domain.MaxAlertThresholdPercent)).
			WithField("alert_threshold_percent")
	}

	if isFixed && threshold != domain.MaxAlertThresholdPercent {
		return domain.InvalidInput(domain.CodeBudgetInvalidFixed,
			fmt.Sprintf("a fixed budget alerts at %d percent only", domain.MaxAlertThresholdPercent)).
			WithField("alert_threshold_percent")
	}
	return nil
}

func budgetOverviewOf(all []domain.BudgetUsage, base domain.Currency, now time.Time) domain.BudgetOverview {
	usages := make([]domain.BudgetUsage, 0, len(all))
	uncounted := 0
	for _, usage := range all {
		if usage.Currency != base {
			uncounted++
			continue
		}
		usages = append(usages, usage)
	}

	overview := domain.BudgetOverview{
		Currency:            base,
		CategoryCount:       len(usages),
		UncountedBudgets:    uncounted,
		DaysLeft:            daysLeftInCycle(now),
		CycleElapsedPercent: cycleElapsedPercent(now),
		Shares:              budgetShares(usages),
		NeedAttention:       budgetAttention(usages),
	}

	for _, usage := range usages {
		overview.TotalAllocated += usage.MonthlyLimit
		overview.TotalCarriedOver += usage.CarriedOver
		overview.TotalSpent += usage.Spent
	}

	spendable := overview.TotalAllocated + overview.TotalCarriedOver
	overview.TotalLeft = spendable - overview.TotalSpent
	overview.UsedPercent = domain.PercentOf(overview.TotalSpent, spendable)
	overview.IsOver = overview.TotalSpent > spendable

	return overview
}

func budgetShares(usages []domain.BudgetUsage) []domain.BudgetShare {
	shares := make([]domain.BudgetShare, 0, len(usages))

	var allocated int64
	for _, usage := range usages {
		allocated += usage.MonthlyLimit
	}
	if allocated <= 0 {
		return shares
	}

	claimed := 0
	for i, usage := range usages {
		percent := domain.PercentOf(usage.MonthlyLimit, allocated)
		if i == len(usages)-1 {
			percent = domain.FullPercent - claimed
		}
		claimed += percent

		shares = append(shares, domain.BudgetShare{
			CategoryID:   usage.CategoryID,
			CategoryName: usage.CategoryName,
			Color:        usage.Color,
			Percent:      percent,
		})
	}
	return shares
}

func budgetAttention(usages []domain.BudgetUsage) []domain.BudgetAttention {
	items := make([]domain.BudgetAttention, 0, len(usages))

	for _, usage := range usages {
		limit := usage.EffectiveLimit()
		used := domain.PercentOf(usage.Spent, limit)
		isOver := usage.Spent > limit
		if !isOver && (usage.IsFixed || used < usage.AlertThresholdPercent) {
			continue
		}

		items = append(items, domain.BudgetAttention{
			BudgetID:              usage.BudgetID,
			CategoryID:            usage.CategoryID,
			CategoryName:          usage.CategoryName,
			Icon:                  usage.Icon,
			Color:                 usage.Color,
			MonthlyLimit:          usage.MonthlyLimit,
			Spent:                 usage.Spent,
			CarriedOver:           usage.CarriedOver,
			Remaining:             limit - usage.Spent,
			UsedPercent:           used,
			AlertThresholdPercent: usage.AlertThresholdPercent,
			IsFixed:               usage.IsFixed,
			IsOver:                isOver,
		})
	}

	sort.SliceStable(items, func(i, j int) bool {
		return items[i].UsedPercent > items[j].UsedPercent
	})
	return items
}

// lastDayOfMonth: day 0 of next month.
func lastDayOfMonth(now time.Time) int {
	return time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, now.Location()).Day()
}

func daysLeftInCycle(now time.Time) int {
	return lastDayOfMonth(now) - now.Day()
}

func cycleElapsedPercent(now time.Time) int {
	return domain.PercentOf(int64(now.Day()), int64(lastDayOfMonth(now)))
}
