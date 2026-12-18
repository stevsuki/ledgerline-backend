package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

const goalIconMaxLength = 50

type GoalService struct {
	goalRepo        domain.GoalRepository
	walletRepo      domain.WalletRepository
	transactionRepo domain.TransactionRepository
	txManager       domain.TxManager
	auditLogRepo    domain.AuditLogRepository
	currencies      domain.BaseCurrencyReader
}

func NewGoalService(
	goalRepo domain.GoalRepository,
	walletRepo domain.WalletRepository,
	transactionRepo domain.TransactionRepository,
	txManager domain.TxManager,
	auditLogRepo domain.AuditLogRepository,
	currencies domain.BaseCurrencyReader,
) domain.GoalService {
	return &GoalService{
		goalRepo:        goalRepo,
		walletRepo:      walletRepo,
		transactionRepo: transactionRepo,
		txManager:       txManager,
		auditLogRepo:    auditLogRepo,
		currencies:      currencies,
	}
}

func (s *GoalService) List(ctx context.Context, userID uuid.UUID, today time.Time) ([]domain.Goal, error) {
	return s.goalRepo.List(ctx, userID, today)
}

func (s *GoalService) GetByID(ctx context.Context, userID, id uuid.UUID, today time.Time) (*domain.Goal, error) {
	return s.goalRepo.GetByID(ctx, id, userID, today)
}

func (s *GoalService) Create(
	ctx context.Context, userID uuid.UUID, input domain.CreateGoalInput, today time.Time,
) (*domain.Goal, error) {
	name := strings.TrimSpace(input.Name)
	icon := strings.TrimSpace(input.Icon)
	if err := checkGoal(name, icon, input.TargetAmount); err != nil {
		return nil, err
	}
	if input.TargetDate != nil && dateOnly(*input.TargetDate).Before(dateOnly(today)) {
		return nil, domain.InvalidInput(domain.CodeGoalInvalidDate,
			"target_date cannot be in the past").WithField("target_date")
	}
	if input.OpeningAmount < 0 {
		return nil, domain.InvalidInput(domain.CodeGoalInvalidAmount,
			"opening_amount cannot be negative").WithField("opening_amount")
	}

	wallet, err := s.checkWallet(ctx, userID, input.WalletID)
	if err != nil {
		return nil, err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generate id: %w", err)
	}

	goal := &domain.Goal{
		ID:           id,
		UserID:       userID,
		WalletID:     wallet.ID,
		Name:         name,
		Icon:         icon,
		TargetAmount: input.TargetAmount,
		Currency:     wallet.Currency,
		TargetDate:   datePtr(input.TargetDate),
	}

	err = s.txManager.Do(ctx, func(ctx context.Context) error {
		if err := s.goalRepo.Create(ctx, goal); err != nil {
			return err
		}
		if input.OpeningAmount == 0 {
			return nil
		}
		return s.createContribution(ctx, goal, input.OpeningAmount, dateOnly(today), "Already saved")
	})
	if err != nil {
		return nil, err
	}

	created, err := s.goalRepo.GetByID(ctx, goal.ID, userID, today)
	if err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleGoals, domain.AuditVerbCreate, goalRecordOf(created))
	return created, nil
}

func (s *GoalService) Update(
	ctx context.Context, userID, id uuid.UUID, input domain.UpdateGoalInput, today time.Time,
) (*domain.Goal, error) {
	goal, err := s.goalRepo.GetByID(ctx, id, userID, today)
	if err != nil {
		return nil, err
	}

	if input.WalletID != nil && *input.WalletID != goal.WalletID {
		if err := s.moveWallet(ctx, goal, *input.WalletID); err != nil {
			return nil, err
		}
	}
	if input.Name != nil {
		goal.Name = strings.TrimSpace(*input.Name)
	}
	if input.Icon != nil {
		goal.Icon = strings.TrimSpace(*input.Icon)
	}
	if input.TargetAmount != nil {
		goal.TargetAmount = *input.TargetAmount
	}

	switch {
	case input.ClearTargetDate:
		goal.TargetDate = nil
	case input.TargetDate != nil:
		// Only a date being changed is held to today; an overdue goal can still be renamed.
		if dateOnly(*input.TargetDate).Before(dateOnly(today)) {
			return nil, domain.InvalidInput(domain.CodeGoalInvalidDate,
				"target_date cannot be in the past").WithField("target_date")
		}
		goal.TargetDate = datePtr(input.TargetDate)
	}

	if err := checkGoal(goal.Name, goal.Icon, goal.TargetAmount); err != nil {
		return nil, err
	}

	if err := s.goalRepo.Update(ctx, goal); err != nil {
		return nil, err
	}

	updated, err := s.goalRepo.GetByID(ctx, id, userID, today)
	if err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleGoals, domain.AuditVerbUpdate, goalRecordOf(updated))
	return updated, nil
}

// moveWallet: a goal with history keeps its currency, since its contributions are stated in it.
func (s *GoalService) moveWallet(ctx context.Context, goal *domain.Goal, walletID uuid.UUID) error {
	wallet, err := s.checkWallet(ctx, goal.UserID, walletID)
	if err != nil {
		return err
	}

	if wallet.Currency != goal.Currency {
		contributions, err := s.goalRepo.ListContributions(ctx, goal.ID, goal.UserID)
		if err != nil {
			return err
		}
		if len(contributions) > 0 {
			return domain.Conflict(domain.CodeGoalCurrencyLocked,
				"this goal already holds money in "+string(goal.Currency)+
					"; pick a wallet in the same currency").WithField("wallet_id")
		}
	}

	goal.WalletID = wallet.ID
	goal.Currency = wallet.Currency
	return nil
}

func (s *GoalService) Delete(ctx context.Context, userID, id uuid.UUID) error {
	goal, err := s.goalRepo.GetByID(ctx, id, userID, time.Now())
	if err != nil {
		return err
	}
	if err := s.goalRepo.Delete(ctx, id, userID); err != nil {
		return err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleGoals, domain.AuditVerbDelete, goalRecordOf(goal))
	return nil
}

func (s *GoalService) Overview(ctx context.Context, userID uuid.UUID, today time.Time) (domain.GoalOverview, error) {
	goals, err := s.goalRepo.List(ctx, userID, today)
	if err != nil {
		return domain.GoalOverview{}, err
	}

	buckets := streakBuckets(today)
	window := domain.TimeRange{From: buckets[0], To: buckets[len(buckets)-1].AddDate(0, 1, 0)}
	points, err := s.transactionRepo.Trend(ctx, userID, window, domain.TrendBucketMonth)
	if err != nil {
		return domain.GoalOverview{}, err
	}

	base, err := s.currencies.BaseCurrency(ctx, userID)
	if err != nil {
		return domain.GoalOverview{}, err
	}

	overview := goalOverviewOf(goals, base)
	overview.Streak = savingsStreakOf(fillTrend(buckets, domain.TrendBucketMonth, points))
	return overview, nil
}

func (s *GoalService) ListContributions(ctx context.Context, userID, goalID uuid.UUID) ([]domain.GoalContribution, error) {
	if _, err := s.goalRepo.GetByID(ctx, goalID, userID, time.Now()); err != nil {
		return nil, err
	}
	return s.goalRepo.ListContributions(ctx, goalID, userID)
}

// AddContribution: puts money aside, or takes it back out when negative; never below nothing.
func (s *GoalService) AddContribution(
	ctx context.Context, userID, goalID uuid.UUID, input domain.CreateContributionInput, today time.Time,
) (*domain.Goal, error) {
	if input.Amount == 0 {
		return nil, domain.InvalidInput(domain.CodeGoalInvalidAmount, "amount cannot be 0").WithField("amount")
	}

	on := dateOnly(today)
	if input.ContributedOn != nil {
		on = dateOnly(*input.ContributedOn)
	}
	if on.After(dateOnly(today)) {
		return nil, domain.InvalidInput(domain.CodeGoalInvalidDate,
			"contributed_on cannot be in the future").WithField("contributed_on")
	}

	var goal *domain.Goal
	err := s.txManager.Do(ctx, func(ctx context.Context) error {
		if err := s.goalRepo.Lock(ctx, goalID, userID); err != nil {
			return err
		}
		var err error
		goal, err = s.goalRepo.GetByID(ctx, goalID, userID, today)
		if err != nil {
			return err
		}
		if goal.Saved+input.Amount < 0 {
			return insufficientSaved(goal)
		}
		return s.createContribution(ctx, goal, input.Amount, on, strings.TrimSpace(input.Note))
	})
	if err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleGoals, domain.AuditVerbUpdate,
		contributionRecordOf(goal, input.Amount))
	return s.goalRepo.GetByID(ctx, goalID, userID, today)
}

// DeleteContribution: a mistake is taken back whole; it may not leave the goal below nothing.
func (s *GoalService) DeleteContribution(
	ctx context.Context, userID, goalID, contributionID uuid.UUID, today time.Time,
) (*domain.Goal, error) {
	var (
		goal         *domain.Goal
		contribution *domain.GoalContribution
	)
	err := s.txManager.Do(ctx, func(ctx context.Context) error {
		if err := s.goalRepo.Lock(ctx, goalID, userID); err != nil {
			return err
		}
		var err error
		if goal, err = s.goalRepo.GetByID(ctx, goalID, userID, today); err != nil {
			return err
		}
		if contribution, err = s.goalRepo.GetContribution(ctx, contributionID, goalID, userID); err != nil {
			return err
		}
		if goal.Saved-contribution.Amount < 0 {
			return insufficientSaved(goal)
		}
		return s.goalRepo.DeleteContribution(ctx, contributionID, goalID, userID)
	})
	if err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleGoals, domain.AuditVerbDelete,
		contributionRecordOf(goal, contribution.Amount))
	return s.goalRepo.GetByID(ctx, goalID, userID, today)
}

func (s *GoalService) createContribution(
	ctx context.Context, goal *domain.Goal, amount int64, on time.Time, note string,
) error {
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("generate id: %w", err)
	}
	return s.goalRepo.CreateContribution(ctx, &domain.GoalContribution{
		ID:            id,
		GoalID:        goal.ID,
		UserID:        goal.UserID,
		Amount:        amount,
		ContributedOn: on,
		Note:          note,
	})
}

func (s *GoalService) checkWallet(ctx context.Context, userID, walletID uuid.UUID) (*domain.Wallet, error) {
	wallet, err := s.walletRepo.GetByID(ctx, walletID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.InvalidInput(domain.CodeGoalInvalidWallet,
				"wallet_id does not refer to one of your wallets").WithField("wallet_id")
		}
		return nil, err
	}
	return wallet, nil
}

func checkGoal(name, icon string, target int64) error {
	if name == "" {
		return domain.InvalidInput(domain.CodeGoalInvalidData, "name is required").WithField("name")
	}
	if len(icon) > goalIconMaxLength {
		return domain.InvalidInput(domain.CodeGoalInvalidData, "icon is too long").WithField("icon")
	}
	if target <= 0 {
		return domain.InvalidInput(domain.CodeGoalInvalidTarget,
			"target_amount must be greater than 0").WithField("target_amount")
	}
	return nil
}

func insufficientSaved(goal *domain.Goal) error {
	saved := domain.Money{Amount: goal.Saved, Currency: goal.Currency}
	return domain.InvalidInput(domain.CodeGoalInsufficientSaved,
		"this goal only holds "+saved.String()).WithField("amount")
}

func datePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	day := dateOnly(*t)
	return &day
}

func goalRecordOf(goal *domain.Goal) domain.RecordDetail {
	detail := domain.NewRecordDetail(domain.RecordTypeGoal, goal.Name)
	detail.Note = "target " + domain.Money{Amount: goal.TargetAmount, Currency: goal.Currency}.String()
	return detail
}

func contributionRecordOf(goal *domain.Goal, amount int64) domain.RecordDetail {
	detail := domain.NewRecordDetail(domain.RecordTypeGoal, goal.Name)
	detail.Note = "contribution"
	if amount < 0 {
		detail.Note = "withdrawal"
	}
	detail.Amount = &domain.Money{Amount: amount, Currency: goal.Currency}
	return detail
}

func goalOverviewOf(goals []domain.Goal, base domain.Currency) domain.GoalOverview {
	overview := domain.GoalOverview{Currency: base}
	for _, goal := range goals {
		if goal.Saved >= goal.TargetAmount {
			overview.AchievedCount++
		} else {
			overview.ActiveCount++
		}
		if goal.Currency != base {
			overview.UncountedGoals++
			continue
		}
		overview.TotalSaved += goal.Saved
		overview.TotalTarget += goal.TargetAmount
	}
	return overview
}

// streakBuckets: the first day of each month the streak reads, earliest first, today's last.
func streakBuckets(today time.Time) []time.Time {
	start := domain.MonthStart(today)
	months := make([]time.Time, 0, domain.SavingsStreakMonths)
	for i := domain.SavingsStreakMonths - 1; i >= 0; i-- {
		months = append(months, start.AddDate(0, -i, 0))
	}
	return months
}

// savingsStreakOf: the current month joins the run once it qualifies, and never breaks it.
func savingsStreakOf(points []domain.TransactionTrendPoint) domain.SavingsStreak {
	streak := domain.SavingsStreak{
		Percent: domain.SavingsStreakPercent,
		Months:  make([]domain.SavingsMonth, 0, len(points)),
	}

	for i, point := range points {
		state := savingsMonthState(point.MoneyIn, point.MoneyOut)
		if i == len(points)-1 && state != domain.SavingsMonthKept {
			state = domain.SavingsMonthInProgress
		}
		streak.Months = append(streak.Months, domain.SavingsMonth{
			Start:    point.Start,
			MoneyIn:  point.MoneyIn,
			MoneyOut: point.MoneyOut,
			State:    state,
		})
	}

	for i := len(streak.Months) - 1; i >= 0; i-- {
		state := streak.Months[i].State
		if state == domain.SavingsMonthInProgress {
			continue
		}
		if state != domain.SavingsMonthKept {
			break
		}
		streak.Length++
	}
	return streak
}

// savingsMonthState: moneyOut arrives negative, as the transactions table stores it.
func savingsMonthState(moneyIn, moneyOut int64) domain.SavingsMonthState {
	if moneyIn <= 0 {
		return domain.SavingsMonthNoIncome
	}
	kept := moneyIn + moneyOut
	if kept*100 >= moneyIn*domain.SavingsStreakPercent {
		return domain.SavingsMonthKept
	}
	return domain.SavingsMonthMissed
}
