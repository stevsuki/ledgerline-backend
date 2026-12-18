package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type TransferService struct {
	transferRepo domain.TransferRepository
	walletRepo   domain.WalletRepository
	auditLogRepo domain.AuditLogRepository
}

func NewTransferService(
	transferRepo domain.TransferRepository,
	walletRepo domain.WalletRepository,
	auditLogRepo domain.AuditLogRepository,
) domain.TransferService {
	return &TransferService{transferRepo: transferRepo, walletRepo: walletRepo, auditLogRepo: auditLogRepo}
}

func (s *TransferService) List(
	ctx context.Context, userID uuid.UUID, filter domain.TransferFilter,
) ([]domain.Transfer, int, error) {
	return s.transferRepo.List(ctx, userID, filter)
}

func (s *TransferService) GetByID(ctx context.Context, userID, id uuid.UUID) (*domain.Transfer, error) {
	return s.transferRepo.GetByID(ctx, id, userID)
}

func (s *TransferService) Create(
	ctx context.Context, userID uuid.UUID, input domain.SaveTransferInput,
) (*domain.Transfer, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generate id: %w", err)
	}

	transfer := &domain.Transfer{ID: id, UserID: userID}
	if err := s.apply(ctx, transfer, input); err != nil {
		return nil, err
	}
	if err := s.transferRepo.Create(ctx, transfer); err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleWallets, domain.AuditVerbCreate, transferRecordOf(transfer))
	return transfer, nil
}

func (s *TransferService) Update(
	ctx context.Context, userID, id uuid.UUID, input domain.SaveTransferInput,
) (*domain.Transfer, error) {
	transfer, err := s.transferRepo.GetByID(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if err := s.apply(ctx, transfer, input); err != nil {
		return nil, err
	}
	if err := s.transferRepo.Update(ctx, transfer); err != nil {
		return nil, err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleWallets, domain.AuditVerbUpdate, transferRecordOf(transfer))
	return transfer, nil
}

func (s *TransferService) Delete(ctx context.Context, userID, id uuid.UUID) error {
	transfer, err := s.transferRepo.GetByID(ctx, id, userID)
	if err != nil {
		return err
	}
	if err := s.transferRepo.Delete(ctx, id, userID); err != nil {
		return err
	}

	recordAction(ctx, s.auditLogRepo, domain.AuditModuleWallets, domain.AuditVerbDelete, transferRecordOf(transfer))
	return nil
}

// apply validates the input and writes it onto the transfer, currencies taken from the wallets.
func (s *TransferService) apply(
	ctx context.Context, transfer *domain.Transfer, input domain.SaveTransferInput,
) error {
	if input.FromWalletID == input.ToWalletID {
		return domain.InvalidInput(domain.CodeTransferSameWallet,
			"a transfer needs two different wallets").WithField("to_wallet_id")
	}
	if input.AmountOut <= 0 {
		return domain.InvalidInput(domain.CodeTransferInvalidAmount,
			"amount_out must be greater than zero").WithField("amount_out")
	}

	note := strings.TrimSpace(input.Note)
	if utf8.RuneCountInString(note) > domain.TransferNoteMaxLength {
		return domain.InvalidInput(domain.CodeTransferInvalidData,
			fmt.Sprintf("note must be at most %d characters", domain.TransferNoteMaxLength)).WithField("note")
	}
	if input.OccurredAt.IsZero() {
		return domain.InvalidInput(domain.CodeTransferInvalidData,
			"occurred_at is required").WithField("occurred_at")
	}

	from, err := s.wallet(ctx, transfer.UserID, input.FromWalletID, "from_wallet_id")
	if err != nil {
		return err
	}
	to, err := s.wallet(ctx, transfer.UserID, input.ToWalletID, "to_wallet_id")
	if err != nil {
		return err
	}

	amountIn, err := transferAmountIn(input, from, to)
	if err != nil {
		return err
	}

	transfer.FromWalletID, transfer.FromWalletName = from.ID, from.Name
	transfer.ToWalletID, transfer.ToWalletName = to.ID, to.Name
	transfer.AmountOut, transfer.CurrencyOut = input.AmountOut, from.Currency
	transfer.AmountIn, transfer.CurrencyIn = amountIn, to.Currency
	transfer.Note = note
	transfer.OccurredAt = input.OccurredAt
	return nil
}

func (s *TransferService) wallet(ctx context.Context, userID, id uuid.UUID, field string) (*domain.Wallet, error) {
	wallet, err := s.walletRepo.GetByID(ctx, id, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.InvalidInput(domain.CodeTransferInvalidWallet,
			field+" does not refer to one of your wallets").WithField(field)
	}
	return wallet, err
}

// transferAmountIn: within one currency what leaves is what arrives; a fee is an expense of its own.
func transferAmountIn(input domain.SaveTransferInput, from, to *domain.Wallet) (int64, error) {
	if from.Currency == to.Currency {
		if input.AmountIn != nil && *input.AmountIn != input.AmountOut {
			return 0, domain.InvalidInput(domain.CodeTransferInvalidAmount,
				"amount_in must equal amount_out when both wallets hold the same currency").WithField("amount_in")
		}
		return input.AmountOut, nil
	}
	if input.AmountIn == nil || *input.AmountIn <= 0 {
		return 0, domain.InvalidInput(domain.CodeTransferInvalidAmount,
			fmt.Sprintf("%s holds %s, so amount_in must say how much arrived", to.Name, to.Currency)).
			WithField("amount_in")
	}
	return *input.AmountIn, nil
}

func transferRecordOf(transfer *domain.Transfer) domain.RecordDetail {
	detail := domain.NewRecordDetail(domain.RecordTypeTransfer,
		transfer.FromWalletName+" → "+transfer.ToWalletName)
	detail.Note = "moved " + domain.Money{Amount: transfer.AmountOut, Currency: transfer.CurrencyOut}.String()
	return detail
}
