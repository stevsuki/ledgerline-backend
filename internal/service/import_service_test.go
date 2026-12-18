package service_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/internal/mocks"
	"github.com/stevensuki/ledgerline-backend/internal/service"
)

type importFixture struct {
	userID       uuid.UUID
	wallet       *domain.Wallet
	food         domain.OptionCategoryType
	fun          domain.OptionCategoryType
	salary       domain.OptionCategoryType
	transactions *mocks.TransactionRepository
	transfers    *mocks.TransferRepository
	categories   *mocks.CategoryRepository
	service      domain.ImportService
}

func newImportFixture() importFixture {
	f := importFixture{
		userID:       uuid.New(),
		wallet:       &domain.Wallet{ID: uuid.New(), Name: "BCA", Currency: domain.CurrencyIDR},
		food:         domain.OptionCategoryType{ID: uuid.New(), Name: "Food & Drink", Type: "expense"},
		fun:          domain.OptionCategoryType{ID: uuid.New(), Name: "Hangouts", Type: "expense"},
		salary:       domain.OptionCategoryType{ID: uuid.New(), Name: "Salary", Type: "income"},
		transactions: new(mocks.TransactionRepository),
		transfers:    new(mocks.TransferRepository),
		categories:   new(mocks.CategoryRepository),
	}
	wallets := new(mocks.WalletRepository)
	wallets.On("GetByID", mock.Anything, f.wallet.ID, f.userID).Return(f.wallet, nil)
	f.categories.On("OptionsCategoryType", mock.Anything, f.userID, mock.Anything).
		Return([]domain.OptionCategoryType{f.food, f.fun, f.salary}, nil)
	for _, option := range []domain.OptionCategoryType{f.food, f.fun, f.salary} {
		f.categories.On("ResolveForUser", mock.Anything, f.userID, option.ID).
			Return(&domain.Category{ID: option.ID, Name: option.Name, Type: option.Type}, nil)
	}
	f.service = service.NewImportService(f.transactions, f.transfers, f.categories, wallets,
		new(mocks.TxManager), new(mocks.AuditLogRepository))
	return f
}

func TestImportService_Preview(t *testing.T) {
	t.Parallel()

	f := newImportFixture()
	other := uuid.New()
	onThe := func(day int) time.Time { return time.Date(2026, time.September, day, 20, 0, 0, 0, domain.HomeLocation) }

	f.transactions.On("CategoryUsage", mock.Anything, f.userID).Return([]domain.CategoryUsage{
		{Name: "kopi tuku", Type: domain.TransactionTypeExpense, CategoryID: f.fun.ID, Uses: 4},
	}, nil)
	f.transactions.On("ListRows", mock.Anything, f.userID, mock.Anything).Return([]domain.Transaction{
		{Name: "Morning coffee", Amount: -25_000, OccurredAt: onThe(1)},
	}, nil)
	f.transfers.On("List", mock.Anything, f.userID, mock.Anything).Return([]domain.Transfer{
		{FromWalletID: f.wallet.ID, ToWalletID: other, FromWalletName: "BCA", ToWalletName: "GoPay", AmountOut: 500_000, AmountIn: 500_000, OccurredAt: onThe(2)},
	}, 1, nil)

	preview, err := f.service.Preview(context.Background(), f.userID, domain.ImportPreviewInput{
		WalletID: f.wallet.ID,
		Content: "Tanggal,Keterangan,Jumlah\n" +
			"01/09/2026,QRIS KOPI TUKU 8812,25000 DB\n" +
			"01/09/2026,QRIS KOPI TUKU 8813,25000 DB\n" +
			"02/09/2026,TOPUP 0812,500000 DB\n" +
			"03/09/2026,KR OTOMATIS GAJI,8500000 CR\n" +
			"04/09/2026,INDOMARET SUDIRMAN,42000 DB\n" +
			"05/09/2026,XYZ 123,9000 DB\n",
	}, onThe(30))

	require.NoError(t, err)
	require.Len(t, preview.Rows, 6)
	rows := preview.Rows

	assert.Equal(t, domain.ImportMatchTransaction, rows[0].Match)
	assert.Equal(t, "Morning coffee", rows[0].MatchName)
	assert.Equal(t, domain.ImportMatchNone, rows[1].Match, "one entry on record accounts for one row, not two")
	assert.Equal(t, domain.ImportMatchTransfer, rows[2].Match, "a top-up already recorded as a transfer is not spending")

	require.NotNil(t, rows[0].CategoryID)
	assert.Equal(t, f.fun.ID, *rows[0].CategoryID, "what this account did before beats the common guess")
	require.NotNil(t, rows[3].CategoryID)
	assert.Equal(t, f.salary.ID, *rows[3].CategoryID)
	assert.Equal(t, domain.TransactionTypeIncome, rows[3].Type)
	require.NotNil(t, rows[4].CategoryID)
	assert.Equal(t, f.food.ID, *rows[4].CategoryID)
	assert.Nil(t, rows[5].CategoryID, "no guess is better than a wrong one")
}

func TestImportService_PreviewAsksWhenColumnsAreUnclear(t *testing.T) {
	t.Parallel()

	f := newImportFixture()
	preview, err := f.service.Preview(context.Background(), f.userID,
		domain.ImportPreviewInput{WalletID: f.wallet.ID, Content: "a,b,c\nfoo,bar,baz\n"}, time.Now())

	require.NoError(t, err)
	assert.True(t, preview.NeedsMapping)
	assert.Len(t, preview.Columns, 3)
}

func TestImportService_PreviewRefusesWhatItCannotHold(t *testing.T) {
	t.Parallel()

	f := newImportFixture()
	var long strings.Builder
	long.WriteString("Tanggal,Keterangan,Jumlah\n")
	for i := range domain.MaxImportRows + 1 {
		fmt.Fprintf(&long, "01/09/2026,Row %d,1000 DB\n", i)
	}

	for content, code := range map[string]string{
		"\n\n":        domain.CodeImportUnreadable,
		long.String(): domain.CodeImportTooLarge,
	} {
		_, err := f.service.Preview(context.Background(), f.userID,
			domain.ImportPreviewInput{WalletID: f.wallet.ID, Content: content}, time.Now())
		failure, ok := domain.AsError(err)
		require.True(t, ok)
		assert.Equal(t, code, failure.Code)
	}
}

func TestImportService_Import(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.September, 1, 0, 0, 0, 0, domain.HomeLocation)

	t.Run("the sign decides the type and the wallet the currency", func(t *testing.T) {
		t.Parallel()

		f := newImportFixture()
		var saved []domain.Transaction
		f.transactions.On("CreateBatch", mock.Anything, mock.Anything).
			Run(func(args mock.Arguments) { saved = args.Get(1).([]domain.Transaction) }).Return(nil)

		imported, err := f.service.Import(context.Background(), f.userID, domain.ImportInput{
			WalletID: f.wallet.ID,
			Entries: []domain.ImportEntry{
				{CategoryID: f.food.ID, Name: " Kopi ", Amount: -25_000, OccurredAt: at},
				{CategoryID: f.salary.ID, Name: "Gaji", Note: "September", Amount: 8_500_000, OccurredAt: at},
			},
		})

		require.NoError(t, err)
		assert.Equal(t, 2, imported)
		require.Len(t, saved, 2)
		assert.Equal(t, "Kopi", saved[0].Name)
		assert.NotEmpty(t, saved[0].Note, "the table's note is required")
		assert.Equal(t, domain.TransactionTypeExpense, saved[0].Type)
		assert.Equal(t, domain.TransactionTypeIncome, saved[1].Type)
		assert.Equal(t, domain.CurrencyIDR, saved[1].Currency)
	})

	t.Run("one bad row saves nothing and is named", func(t *testing.T) {
		t.Parallel()

		f := newImportFixture()
		_, err := f.service.Import(context.Background(), f.userID, domain.ImportInput{
			WalletID: f.wallet.ID,
			Entries: []domain.ImportEntry{
				{CategoryID: f.food.ID, Name: "Kopi", Amount: -25_000, OccurredAt: at},
				{CategoryID: f.salary.ID, Name: "Teh", Amount: -9_000, OccurredAt: at},
			},
		})

		failure, ok := domain.AsError(err)
		require.True(t, ok)
		assert.Equal(t, domain.CodeImportInvalidRow, failure.Code)
		assert.Contains(t, failure.Message, "row 2")
		f.transactions.AssertNotCalled(t, "CreateBatch", mock.Anything, mock.Anything)
	})
}
