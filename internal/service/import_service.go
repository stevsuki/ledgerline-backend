package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/pkg/statement"
)

// The widths of the two text columns an imported row is written to.
const (
	transactionNameMax = 150
	transactionNoteMax = 255
)

const (
	importedNote       = "Imported from a statement"
	unnamedImportedRow = "Statement entry"
)

type ImportService struct {
	transactionRepo domain.TransactionRepository
	transferRepo    domain.TransferRepository
	categoryRepo    domain.CategoryRepository
	walletRepo      domain.WalletRepository
	txManager       domain.TxManager
	auditLogRepo    domain.AuditLogRepository
}

func NewImportService(
	transactionRepo domain.TransactionRepository,
	transferRepo domain.TransferRepository,
	categoryRepo domain.CategoryRepository,
	walletRepo domain.WalletRepository,
	txManager domain.TxManager,
	auditLogRepo domain.AuditLogRepository,
) domain.ImportService {
	return &ImportService{
		transactionRepo: transactionRepo,
		transferRepo:    transferRepo,
		categoryRepo:    categoryRepo,
		walletRepo:      walletRepo,
		txManager:       txManager,
		auditLogRepo:    auditLogRepo,
	}
}

// Preview reads the file and proposes rows; it writes nothing.
func (s *ImportService) Preview(
	ctx context.Context, userID uuid.UUID, input domain.ImportPreviewInput, now time.Time,
) (*domain.ImportPreview, error) {
	wallet, err := s.wallet(ctx, userID, input.WalletID)
	if err != nil {
		return nil, err
	}

	parsed, parseErr := statement.Parse(input.Content, statement.Options{
		Decimals:         wallet.Currency.Decimals(),
		Today:            now,
		Location:         domain.HomeLocation,
		Mapping:          (*statement.Mapping)(input.Mapping),
		UnsignedIsIncome: input.UnsignedIsIncome,
	})
	if parseErr != nil && !errors.Is(parseErr, statement.ErrUnmapped) {
		return nil, domain.InvalidInput(domain.CodeImportUnreadable,
			"the file has no rows to read").WithField("content").WithCause(parseErr)
	}

	preview := &domain.ImportPreview{
		WalletName:       wallet.Name,
		Currency:         wallet.Currency,
		BalanceStatedAt:  wallet.BalanceUpdatedAt,
		Columns:          importColumnsOf(parsed.Columns),
		Mapping:          domain.ImportMapping(parsed.Mapping),
		DirectionUnknown: parsed.DirectionUnknown,
		Rows:             []domain.ImportRow{},
		SkippedLines:     len(parsed.Skipped),
	}
	if len(parsed.Rows) == 0 {
		// The columns are unnamed, or were named and no line fits them; either way somebody has to say.
		preview.NeedsMapping = true
		return preview, nil
	}
	if len(parsed.Rows) > domain.MaxImportRows {
		return nil, importTooLarge(len(parsed.Rows))
	}

	if preview.Rows, err = s.propose(ctx, userID, wallet, parsed.Rows); err != nil {
		return nil, err
	}
	return preview, nil
}

func (s *ImportService) propose(
	ctx context.Context, userID uuid.UUID, wallet *domain.Wallet, parsed []statement.Row,
) ([]domain.ImportRow, error) {
	options, err := s.categoryRepo.OptionsCategoryType(ctx, userID, nil)
	if err != nil {
		return nil, err
	}
	usage, err := s.transactionRepo.CategoryUsage(ctx, userID)
	if err != nil {
		return nil, err
	}
	recorded, err := s.recorded(ctx, userID, wallet.ID, parsed)
	if err != nil {
		return nil, err
	}

	guesser := newCategoryGuesser(options, usage)
	rows := make([]domain.ImportRow, 0, len(parsed))
	for _, item := range parsed {
		kind := transactionTypeOf(item.Amount)
		row := domain.ImportRow{
			Line:       item.Line,
			Name:       importedName(item.Description),
			Note:       importedNoteOf(item.Description),
			Type:       kind,
			Amount:     item.Amount,
			OccurredAt: item.Date,
			CategoryID: guesser.guess(kind, item.Description, item.Category),
		}
		row.Match, row.MatchName = recorded.take(item.Date, item.Amount)
		rows = append(rows, row)
	}
	return rows, nil
}

func (s *ImportService) wallet(ctx context.Context, userID, id uuid.UUID) (*domain.Wallet, error) {
	wallet, err := s.walletRepo.GetByID(ctx, id, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.InvalidInput(domain.CodeTransactionInvalidWallet,
			"wallet_id does not refer to one of your wallets").WithField("wallet_id")
	}
	return wallet, err
}

// transactionTypeOf: the sign is the direction, as the table's own check has it.
func transactionTypeOf(amount int64) domain.TransactionType {
	if amount > 0 {
		return domain.TransactionTypeIncome
	}
	return domain.TransactionTypeExpense
}

/* ── what is already on record ─────────────────────────────────────────── */

type recordedKey struct {
	day    string
	amount int64
}

type recordedEntry struct {
	match domain.ImportMatch
	name  string
}

// recordedEntries: each accounts for one row only, so a second coffee the same day is not a duplicate.
type recordedEntries map[recordedKey][]recordedEntry

func recordedKeyOf(at time.Time, amount int64) recordedKey {
	return recordedKey{day: at.In(domain.HomeLocation).Format(time.DateOnly), amount: amount}
}

func (r recordedEntries) add(at time.Time, amount int64, entry recordedEntry) {
	key := recordedKeyOf(at, amount)
	r[key] = append(r[key], entry)
}

func (r recordedEntries) take(at time.Time, amount int64) (domain.ImportMatch, string) {
	key := recordedKeyOf(at, amount)
	entries := r[key]
	if len(entries) == 0 {
		return domain.ImportMatchNone, ""
	}
	r[key] = entries[1:]
	return entries[0].match, entries[0].name
}

// recorded: this wallet's transactions and transfers over the days the file covers.
func (s *ImportService) recorded(
	ctx context.Context, userID, walletID uuid.UUID, rows []statement.Row,
) (recordedEntries, error) {
	first, last := rows[0].Date, rows[0].Date
	for _, row := range rows {
		if row.Date.Before(first) {
			first = row.Date
		}
		if row.Date.After(last) {
			last = row.Date
		}
	}
	from := startOfDay(first)
	to := startOfDay(last).AddDate(0, 0, 1).Add(-time.Microsecond)

	transactions, err := s.transactionRepo.ListRows(ctx, userID, domain.TransactionFilter{
		WalletID: &walletID, OccurredFrom: &from, OccurredTo: &to, Limit: domain.NoLimit,
	})
	if err != nil {
		return nil, err
	}
	transfers, _, err := s.transferRepo.List(ctx, userID, domain.TransferFilter{
		WalletID: &walletID, OccurredFrom: &from, OccurredTo: &to, Limit: domain.NoLimit,
	})
	if err != nil {
		return nil, err
	}

	recorded := recordedEntries{}
	for _, item := range transactions {
		recorded.add(item.OccurredAt, item.Amount,
			recordedEntry{match: domain.ImportMatchTransaction, name: item.Name})
	}
	for _, item := range transfers {
		entry := recordedEntry{match: domain.ImportMatchTransfer, name: item.FromWalletName + " → " + item.ToWalletName}
		if item.FromWalletID == walletID {
			recorded.add(item.OccurredAt, -item.AmountOut, entry)
		} else {
			recorded.add(item.OccurredAt, item.AmountIn, entry)
		}
	}
	return recorded, nil
}

func startOfDay(at time.Time) time.Time {
	local := at.In(domain.HomeLocation)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, domain.HomeLocation)
}

/* ── saving ────────────────────────────────────────────────────────────── */

func (s *ImportService) Import(ctx context.Context, userID uuid.UUID, input domain.ImportInput) (int, error) {
	if len(input.Entries) == 0 {
		return 0, domain.InvalidInput(domain.CodeImportInvalidRow, "pick at least one row to import").WithField("rows")
	}
	if len(input.Entries) > domain.MaxImportRows {
		return 0, importTooLarge(len(input.Entries))
	}

	wallet, err := s.wallet(ctx, userID, input.WalletID)
	if err != nil {
		return 0, err
	}

	err = s.txManager.Do(ctx, func(ctx context.Context) error {
		categories := map[uuid.UUID]*domain.Category{}
		transactions := make([]domain.Transaction, 0, len(input.Entries))
		for i, entry := range input.Entries {
			transaction, err := s.transactionOf(ctx, userID, wallet, entry, categories)
			if err != nil {
				return rowError(i+1, err)
			}
			transactions = append(transactions, *transaction)
		}
		return s.transactionRepo.CreateBatch(ctx, transactions)
	})
	if err != nil {
		return 0, err
	}

	detail := domain.NewDataJobDetail(domain.DataJobImport)
	detail.Format = domain.DataFormatCSV
	detail.Source = "Statement into " + wallet.Name
	detail.Rows = len(input.Entries)
	recordAction(ctx, s.auditLogRepo, domain.AuditModuleTransactions, domain.AuditVerbCreate, detail)
	return len(input.Entries), nil
}

func (s *ImportService) transactionOf(
	ctx context.Context, userID uuid.UUID, wallet *domain.Wallet,
	entry domain.ImportEntry, resolved map[uuid.UUID]*domain.Category,
) (*domain.Transaction, error) {
	kind := transactionTypeOf(entry.Amount)
	if err := checkAmountSign(entry.Amount, kind); err != nil {
		return nil, err
	}

	name, note := strings.TrimSpace(entry.Name), strings.TrimSpace(entry.Note)
	if name == "" || utf8.RuneCountInString(name) > transactionNameMax {
		return nil, domain.InvalidInput(domain.CodeTransactionInvalidData,
			fmt.Sprintf("the name must be between 1 and %d characters", transactionNameMax))
	}
	if note == "" {
		note = importedNote
	}
	if entry.OccurredAt.IsZero() {
		return nil, domain.InvalidInput(domain.CodeTransactionInvalidData, "the date is missing")
	}

	category := resolved[entry.CategoryID]
	if category == nil {
		found, err := s.categoryRepo.ResolveForUser(ctx, userID, entry.CategoryID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.InvalidInput(domain.CodeTransactionInvalidCategory, "pick one of your categories")
		}
		if err != nil {
			return nil, err
		}
		category, resolved[entry.CategoryID] = found, found
	}
	if err := checkCategoryType(kind, category); err != nil {
		return nil, err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generate id: %w", err)
	}
	return &domain.Transaction{
		ID:         id,
		UserID:     userID,
		CategoryID: category.ID,
		WalletID:   wallet.ID,
		Name:       name,
		Note:       truncate(note, transactionNoteMax),
		Type:       kind,
		Amount:     entry.Amount,
		Currency:   wallet.Currency,
		OccurredAt: entry.OccurredAt,
	}, nil
}

// rowError says which row was refused; a failure that is not about the row passes through.
func rowError(position int, err error) error {
	cause, ok := domain.AsError(err)
	if !ok || cause.Kind != domain.KindInvalidInput {
		return err
	}
	return domain.InvalidInput(domain.CodeImportInvalidRow,
		fmt.Sprintf("row %d: %s", position, cause.Message)).WithField("rows").WithCause(err)
}

func importTooLarge(rows int) error {
	return domain.InvalidInput(domain.CodeImportTooLarge,
		fmt.Sprintf("the file holds %d rows; import at most %d at a time", rows, domain.MaxImportRows)).WithField("content")
}

func importedName(description string) string {
	if description == "" {
		return unnamedImportedRow
	}
	return truncate(description, transactionNameMax)
}

// importedNoteOf keeps the bank's full wording when the name had to be cut.
func importedNoteOf(description string) string {
	if utf8.RuneCountInString(description) > transactionNameMax {
		return truncate(description, transactionNoteMax)
	}
	return importedNote
}

func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func importColumnsOf(columns []statement.Column) []domain.ImportColumn {
	out := make([]domain.ImportColumn, 0, len(columns))
	for _, column := range columns {
		out = append(out, domain.ImportColumn(column))
	}
	return out
}
