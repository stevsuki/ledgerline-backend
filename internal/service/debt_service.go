package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type DebtService struct {
	debtRepo     domain.DebtRepository
	walletRepo   domain.WalletRepository
	txManager    domain.TxManager
	auditLogRepo domain.AuditLogRepository
	currencies   domain.BaseCurrencyReader
	now          func() time.Time
}

func NewDebtService(
	debtRepo domain.DebtRepository,
	walletRepo domain.WalletRepository,
	txManager domain.TxManager,
	auditLogRepo domain.AuditLogRepository,
	currencies domain.BaseCurrencyReader,
) domain.DebtService {
	return &DebtService{
		debtRepo:     debtRepo,
		walletRepo:   walletRepo,
		txManager:    txManager,
		auditLogRepo: auditLogRepo,
		currencies:   currencies,
		now:          time.Now,
	}
}

func (s *DebtService) List(ctx context.Context, userID uuid.UUID, filter domain.DebtFilter) ([]domain.Debt, error) {
	return s.debtRepo.List(ctx, userID, filter)
}

func (s *DebtService) GetByID(ctx context.Context, userID, id uuid.UUID) (*domain.Debt, error) {
	return s.debtRepo.GetByID(ctx, id, userID)
}

func (s *DebtService) Create(
	ctx context.Context, userID uuid.UUID, input domain.CreateDebtInput,
) (*domain.Debt, error) {
	if !input.Direction.Valid() {
		return nil, domain.InvalidInput(domain.CodeDebtInvalidDirection,
			"direction must be payable or receivable").WithField("direction")
	}

	occurredAt := input.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = s.now()
	}

	debt := &domain.Debt{
		UserID:       userID,
		Direction:    input.Direction,
		Counterparty: strings.TrimSpace(input.Counterparty),
		Amount:       input.Amount,
		OccurredAt:   occurredAt,
		DueDate:      datePtr(input.DueDate),
		Note:         strings.TrimSpace(input.Note),
	}
	if err := checkDebt(debt); err != nil {
		return nil, err
	}

	wallet, err := s.wallet(ctx, userID, input.WalletID)
	if err != nil {
		return nil, err
	}
	debt.WalletID, debt.Currency = wallet.ID, wallet.Currency

	if debt.ID, err = uuid.NewV7(); err != nil {
		return nil, fmt.Errorf("generate id: %w", err)
	}
	if err := s.debtRepo.Create(ctx, debt); err != nil {
		return nil, err
	}

	created, err := s.debtRepo.GetByID(ctx, debt.ID, userID)
	if err != nil {
		return nil, err
	}
	recordAction(ctx, s.auditLogRepo, domain.AuditModuleDebts, domain.AuditVerbCreate, debtRecordOf(created))
	return created, nil
}

func (s *DebtService) Update(
	ctx context.Context, userID, id uuid.UUID, input domain.UpdateDebtInput,
) (*domain.Debt, error) {
	var debt *domain.Debt
	err := s.txManager.Do(ctx, func(ctx context.Context) error {
		// Held so a payment cannot slip in between the check against Paid and the write.
		if err := s.debtRepo.Lock(ctx, id, userID); err != nil {
			return err
		}
		var err error
		if debt, err = s.debtRepo.GetByID(ctx, id, userID); err != nil {
			return err
		}

		if input.Counterparty != nil {
			debt.Counterparty = strings.TrimSpace(*input.Counterparty)
		}
		if input.Amount != nil {
			debt.Amount = *input.Amount
		}
		if input.OccurredAt != nil {
			debt.OccurredAt = *input.OccurredAt
		}
		if input.Note != nil {
			debt.Note = strings.TrimSpace(*input.Note)
		}
		switch {
		case input.ClearDueDate:
			debt.DueDate = nil
		case input.DueDate != nil:
			debt.DueDate = datePtr(input.DueDate)
		}

		if err := checkDebt(debt); err != nil {
			return err
		}
		if debt.Amount < debt.Paid {
			paid := domain.Money{Amount: debt.Paid, Currency: debt.Currency}
			return domain.InvalidInput(domain.CodeDebtAmountBelowPaid,
				"amount cannot be less than what is already paid ("+paid.String()+")").WithField("amount")
		}

		if input.WalletID != nil && *input.WalletID != debt.WalletID {
			if err := s.moveWallet(ctx, debt, *input.WalletID); err != nil {
				return err
			}
		}
		return s.debtRepo.Update(ctx, debt)
	})
	if err != nil {
		return nil, err
	}

	updated, err := s.debtRepo.GetByID(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	recordAction(ctx, s.auditLogRepo, domain.AuditModuleDebts, domain.AuditVerbUpdate, debtRecordOf(updated))
	return updated, nil
}

// moveWallet: a debt with payments keeps its currency, since they are stated in it.
func (s *DebtService) moveWallet(ctx context.Context, debt *domain.Debt, walletID uuid.UUID) error {
	wallet, err := s.wallet(ctx, debt.UserID, walletID)
	if err != nil {
		return err
	}
	if wallet.Currency != debt.Currency && debt.PaymentCount > 0 {
		return domain.Conflict(domain.CodeDebtCurrencyLocked,
			"this debt already has payments in "+string(debt.Currency)+
				"; pick a wallet in the same currency").WithField("wallet_id")
	}
	debt.WalletID, debt.Currency = wallet.ID, wallet.Currency
	return nil
}

func (s *DebtService) Delete(ctx context.Context, userID, id uuid.UUID) error {
	debt, err := s.debtRepo.GetByID(ctx, id, userID)
	if err != nil {
		return err
	}
	if err := s.debtRepo.Delete(ctx, id, userID); err != nil {
		return err
	}
	recordAction(ctx, s.auditLogRepo, domain.AuditModuleDebts, domain.AuditVerbDelete, debtRecordOf(debt))
	return nil
}

func (s *DebtService) Overview(ctx context.Context, userID uuid.UUID, today time.Time) (domain.DebtOverview, error) {
	base, err := s.currencies.BaseCurrency(ctx, userID)
	if err != nil {
		return domain.DebtOverview{}, err
	}
	debts, err := s.debtRepo.List(ctx, userID, domain.DebtFilter{})
	if err != nil {
		return domain.DebtOverview{}, err
	}
	return debtOverviewOf(debts, base, today), nil
}

func (s *DebtService) ListPayments(ctx context.Context, userID, debtID uuid.UUID) ([]domain.DebtPayment, error) {
	if _, err := s.debtRepo.GetByID(ctx, debtID, userID); err != nil {
		return nil, err
	}
	return s.debtRepo.ListPayments(ctx, debtID, userID)
}

// AddPayment: money handed over against the debt; never more than is still owed.
func (s *DebtService) AddPayment(
	ctx context.Context, userID, debtID uuid.UUID, input domain.CreateDebtPaymentInput,
) (*domain.Debt, error) {
	if input.Amount <= 0 {
		return nil, domain.InvalidInput(domain.CodeDebtInvalidAmount,
			"amount must be greater than 0").WithField("amount")
	}
	note := strings.TrimSpace(input.Note)
	if utf8.RuneCountInString(note) > domain.DebtNoteMaxLength {
		return nil, domain.InvalidInput(domain.CodeDebtInvalidData,
			fmt.Sprintf("note must be at most %d characters", domain.DebtNoteMaxLength)).WithField("note")
	}
	paidAt := input.PaidAt
	if paidAt.IsZero() {
		paidAt = s.now()
	}

	var debt *domain.Debt
	err := s.txManager.Do(ctx, func(ctx context.Context) error {
		if err := s.debtRepo.Lock(ctx, debtID, userID); err != nil {
			return err
		}
		var err error
		if debt, err = s.debtRepo.GetByID(ctx, debtID, userID); err != nil {
			return err
		}
		if outstanding := debt.Outstanding(); input.Amount > outstanding {
			left := domain.Money{Amount: outstanding, Currency: debt.Currency}
			return domain.InvalidInput(domain.CodeDebtOverpaid,
				"only "+left.String()+" is still owed on this debt").WithField("amount")
		}
		if homeDay(paidAt).Before(homeDay(debt.OccurredAt)) {
			return domain.InvalidInput(domain.CodeDebtInvalidDate,
				"paid_at cannot be before the debt itself").WithField("paid_at")
		}

		walletID := debt.WalletID
		if input.WalletID != nil {
			walletID = *input.WalletID
		}
		wallet, err := s.wallet(ctx, userID, walletID)
		if err != nil {
			return err
		}
		if wallet.Currency != debt.Currency {
			return domain.InvalidInput(domain.CodeDebtPaymentWrongMoney,
				wallet.Name+" holds "+string(wallet.Currency)+
					" but this debt is in "+string(debt.Currency)).WithField("wallet_id")
		}

		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("generate id: %w", err)
		}
		return s.debtRepo.CreatePayment(ctx, &domain.DebtPayment{
			ID:       id,
			DebtID:   debt.ID,
			UserID:   userID,
			WalletID: wallet.ID,
			Amount:   input.Amount,
			Currency: debt.Currency,
			PaidAt:   paidAt,
			Note:     note,
		})
	})
	if err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleDebts, domain.AuditVerbUpdate,
		debtPaymentRecordOf(debt, input.Amount, "payment"))
	return s.debtRepo.GetByID(ctx, debtID, userID)
}

// DeletePayment: a mistaken payment is taken back whole.
func (s *DebtService) DeletePayment(
	ctx context.Context, userID, debtID, paymentID uuid.UUID,
) (*domain.Debt, error) {
	var (
		debt    *domain.Debt
		payment *domain.DebtPayment
	)
	err := s.txManager.Do(ctx, func(ctx context.Context) error {
		if err := s.debtRepo.Lock(ctx, debtID, userID); err != nil {
			return err
		}
		var err error
		if debt, err = s.debtRepo.GetByID(ctx, debtID, userID); err != nil {
			return err
		}
		if payment, err = s.debtRepo.GetPayment(ctx, paymentID, debtID, userID); err != nil {
			return err
		}
		return s.debtRepo.DeletePayment(ctx, paymentID, debtID, userID)
	})
	if err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleDebts, domain.AuditVerbDelete,
		debtPaymentRecordOf(debt, payment.Amount, "payment removed"))
	return s.debtRepo.GetByID(ctx, debtID, userID)
}

func (s *DebtService) wallet(ctx context.Context, userID, walletID uuid.UUID) (*domain.Wallet, error) {
	wallet, err := s.walletRepo.GetByID(ctx, walletID, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.InvalidInput(domain.CodeDebtInvalidWallet,
			"wallet_id does not refer to one of your wallets").WithField("wallet_id")
	}
	return wallet, err
}

// checkDebt: the fields that stand on their own, for create and update alike.
func checkDebt(debt *domain.Debt) error {
	if debt.Counterparty == "" {
		return domain.InvalidInput(domain.CodeDebtInvalidData, "counterparty is required").WithField("counterparty")
	}
	if utf8.RuneCountInString(debt.Counterparty) > domain.DebtCounterpartyMaxLength {
		return domain.InvalidInput(domain.CodeDebtInvalidData,
			fmt.Sprintf("counterparty must be at most %d characters", domain.DebtCounterpartyMaxLength)).
			WithField("counterparty")
	}
	if utf8.RuneCountInString(debt.Note) > domain.DebtNoteMaxLength {
		return domain.InvalidInput(domain.CodeDebtInvalidData,
			fmt.Sprintf("note must be at most %d characters", domain.DebtNoteMaxLength)).WithField("note")
	}
	if debt.Amount <= 0 {
		return domain.InvalidInput(domain.CodeDebtInvalidAmount,
			"amount must be greater than 0").WithField("amount")
	}
	if debt.DueDate != nil && debt.DueDate.Before(homeDay(debt.OccurredAt)) {
		return domain.InvalidInput(domain.CodeDebtInvalidDate,
			"due_date cannot be before the debt itself").WithField("due_date")
	}
	return nil
}

// debtOverviewOf: base-currency totals per direction, and the dated debts nearest their due date.
func debtOverviewOf(debts []domain.Debt, base domain.Currency, today time.Time) domain.DebtOverview {
	overview := domain.DebtOverview{Currency: base, Upcoming: []domain.Debt{}}
	for _, debt := range debts {
		status := debt.Status(today)
		if status == domain.DebtSettled {
			overview.SettledCount++
			continue
		}
		if debt.DueDate != nil {
			overview.Upcoming = append(overview.Upcoming, debt)
		}
		if debt.Currency != base {
			overview.UncountedDebts++
			continue
		}

		side := &overview.Receivable
		if debt.Direction == domain.DebtPayable {
			side = &overview.Payable
		}
		side.Outstanding += debt.Outstanding()
		side.ActiveCount++
		if status == domain.DebtOverdue {
			side.OverdueCount++
		}
	}
	overview.Net = overview.Receivable.Outstanding - overview.Payable.Outstanding

	slices.SortStableFunc(overview.Upcoming, func(a, b domain.Debt) int {
		return a.DueDate.Compare(*b.DueDate)
	})
	if len(overview.Upcoming) > domain.DebtOverviewUpcoming {
		overview.Upcoming = overview.Upcoming[:domain.DebtOverviewUpcoming]
	}
	return overview
}

// debtsForNetWorth: each base-currency debt as a wallet holding what is still owed,
// negative when this account owes it, so netWorthOf can walk it back like any other.
func debtsForNetWorth(debts []domain.Debt, base domain.Currency) []domain.Wallet {
	out := make([]domain.Wallet, 0, len(debts))
	for _, debt := range debts {
		if debt.Currency != base {
			continue
		}
		out = append(out, domain.Wallet{
			ID:             debt.ID,
			Currency:       debt.Currency,
			CurrentBalance: debt.Signed(debt.Amount - debt.Paid),
			IncludeInTotal: true,
			CreatedAt:      debt.OccurredAt,
		})
	}
	return out
}

func debtRecordOf(debt *domain.Debt) domain.RecordDetail {
	detail := domain.NewRecordDetail(domain.RecordTypeDebt, debt.Counterparty)
	detail.Note = string(debt.Direction)
	detail.Amount = &domain.Money{Amount: debt.Amount, Currency: debt.Currency}
	return detail
}

func debtPaymentRecordOf(debt *domain.Debt, amount int64, note string) domain.RecordDetail {
	detail := domain.NewRecordDetail(domain.RecordTypeDebt, debt.Counterparty)
	detail.Note = note
	detail.Amount = &domain.Money{Amount: amount, Currency: debt.Currency}
	return detail
}
