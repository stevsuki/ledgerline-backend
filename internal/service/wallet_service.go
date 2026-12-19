package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type WalletService struct {
	walletRepo   domain.WalletRepository
	auditLogRepo domain.AuditLogRepository
	currencies   domain.BaseCurrencyReader
	debtRepo     domain.DebtRepository
}

func NewWalletService(
	walletRepo domain.WalletRepository,
	auditLogRepo domain.AuditLogRepository,
	currencies domain.BaseCurrencyReader,
	debtRepo domain.DebtRepository,
) domain.WalletService {
	return &WalletService{walletRepo: walletRepo, auditLogRepo: auditLogRepo, currencies: currencies, debtRepo: debtRepo}
}

func (s *WalletService) List(ctx context.Context, userID uuid.UUID) ([]domain.Wallet, error) {
	return s.walletRepo.List(ctx, userID)
}

func (s *WalletService) GetByID(ctx context.Context, userID, id uuid.UUID) (*domain.Wallet, error) {
	return s.walletRepo.GetByID(ctx, id, userID)
}

func (s *WalletService) Create(ctx context.Context, userID uuid.UUID, input domain.CreateWalletInput) (*domain.Wallet, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, domain.InvalidInput(domain.CodeWalletInvalidData, "wallet name is required").WithField("name")
	}

	if !input.Type.Valid() {
		return nil, domain.InvalidInput(domain.CodeWalletInvalidType, "wallet type must be bank, ewallet, card, or cash").WithField("type")
	}

	if !input.Currency.Valid() {
		return nil, domain.InvalidInput(domain.CodeWalletInvalidCurrency, "wallet currency must be IDR, USD, or SGD").WithField("currency")
	}

	if err := checkCardFields(input.Type, input.CreditLimit, input.DueDay); err != nil {
		return nil, err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generate id: %w", err)
	}

	wallet := &domain.Wallet{
		ID:             id,
		UserID:         userID,
		Name:           name,
		Type:           input.Type,
		Icon:           strings.TrimSpace(input.Icon),
		Currency:       input.Currency,
		Reference:      strings.TrimSpace(input.Reference),
		Balance:        input.Balance,
		IncludeInTotal: input.IncludeInTotal,
		CreditLimit:    input.CreditLimit,
		DueDay:         input.DueDay,
	}

	if err := s.walletRepo.Create(ctx, wallet); err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleWallets, domain.AuditVerbCreate,
		domain.NewRecordDetail(domain.RecordTypeWallet, wallet.Name))
	return wallet, nil
}

func (s *WalletService) Update(ctx context.Context, userID, id uuid.UUID, input domain.UpdateWalletInput) (*domain.Wallet, error) {
	wallet, err := s.walletRepo.GetByID(ctx, id, userID)
	if err != nil {
		return nil, err
	}

	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" {
			return nil, domain.InvalidInput(domain.CodeWalletInvalidData, "wallet name must not be empty").WithField("name")
		}
		wallet.Name = name
	}

	if input.Type != nil {
		if !input.Type.Valid() {
			return nil, domain.InvalidInput(domain.CodeWalletInvalidType, "wallet type must be bank, ewallet, card, or cash").WithField("type")
		}
		wallet.Type = *input.Type
	}

	if input.Currency != nil {
		if !input.Currency.Valid() {
			return nil, domain.InvalidInput(domain.CodeWalletInvalidCurrency, "wallet currency must be IDR, USD, or SGD").WithField("currency")
		}
		wallet.Currency = *input.Currency
	}

	if input.Icon != nil {
		wallet.Icon = strings.TrimSpace(*input.Icon)
	}

	if input.Reference != nil {
		wallet.Reference = strings.TrimSpace(*input.Reference)
	}

	if input.Balance != nil {
		wallet.Balance = *input.Balance
	}

	if input.IncludeInTotal != nil {
		wallet.IncludeInTotal = *input.IncludeInTotal
	}

	if input.CreditLimit != nil {
		wallet.CreditLimit = input.CreditLimit
	}
	if input.DueDay != nil {
		wallet.DueDay = input.DueDay
	}

	if wallet.Type != domain.WalletTypeCard {
		if input.CreditLimit != nil || input.DueDay != nil {
			return nil, domain.InvalidInput(domain.CodeWalletInvalidCard,
				"credit_limit and due_day apply to a card wallet only").WithField("type")
		}
		wallet.CreditLimit, wallet.DueDay = nil, nil
	} else if err := checkCardFields(wallet.Type, wallet.CreditLimit, wallet.DueDay); err != nil {
		return nil, err
	}

	if err := s.walletRepo.Update(ctx, wallet); err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleWallets, domain.AuditVerbUpdate,
		domain.NewRecordDetail(domain.RecordTypeWallet, wallet.Name))
	return wallet, nil
}

func (s *WalletService) Delete(ctx context.Context, userID, id uuid.UUID) error {
	wallet, err := s.walletRepo.GetByID(ctx, id, userID)
	if err != nil {
		return err
	}
	if err := s.walletRepo.Delete(ctx, id, userID); err != nil {
		return err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleWallets, domain.AuditVerbDelete,
		domain.NewRecordDetail(domain.RecordTypeWallet, wallet.Name))
	return nil
}

func (s *WalletService) Overview(ctx context.Context, userID uuid.UUID) (domain.WalletOverview, error) {
	return s.walletRepo.Overview(ctx, userID)
}

func (s *WalletService) NetWorth(ctx context.Context, userID uuid.UUID, now time.Time) (domain.NetWorth, error) {
	base, err := s.currencies.BaseCurrency(ctx, userID)
	if err != nil {
		return domain.NetWorth{}, err
	}
	wallets, err := s.walletRepo.List(ctx, userID)
	if err != nil {
		return domain.NetWorth{}, err
	}
	movements, err := s.walletRepo.MonthlyMovements(ctx, userID)
	if err != nil {
		return domain.NetWorth{}, err
	}

	// What is owed either way counts too: each debt joins as a wallet of its own.
	debts, err := s.debtRepo.List(ctx, userID, domain.DebtFilter{})
	if err != nil {
		return domain.NetWorth{}, err
	}
	debtMovements, err := s.debtRepo.MonthlyMovements(ctx, userID)
	if err != nil {
		return domain.NetWorth{}, err
	}
	wallets = append(wallets, debtsForNetWorth(debts, base)...)
	movements = append(movements, debtMovements...)

	return netWorthOf(wallets, movements, base, now), nil
}

func (s *WalletService) Options(ctx context.Context, userID uuid.UUID) ([]domain.WalletOption, error) {
	return s.walletRepo.Options(ctx, userID)
}

// checkCardFields: the card-only fields must match the type stored with them.
func checkCardFields(walletType domain.WalletType, limit *int64, dueDay *int) error {
	if walletType != domain.WalletTypeCard {
		if limit != nil || dueDay != nil {
			return domain.InvalidInput(domain.CodeWalletInvalidCard,
				"credit_limit and due_day apply to a card wallet only").WithField("type")
		}
		return nil
	}

	if limit != nil && *limit < 0 {
		return domain.InvalidInput(domain.CodeWalletInvalidCard,
			"credit_limit must not be negative").WithField("credit_limit")
	}
	if dueDay != nil && (*dueDay < domain.MinDueDay || *dueDay > domain.MaxDueDay) {
		return domain.InvalidInput(domain.CodeWalletInvalidCard,
			fmt.Sprintf("due_day must be between %d and %d", domain.MinDueDay, domain.MaxDueDay)).
			WithField("due_day")
	}
	return nil
}
