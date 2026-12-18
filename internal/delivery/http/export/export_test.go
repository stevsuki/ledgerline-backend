package export

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/pkg/statement"
)

func sample() []domain.Transaction {
	// 18:30 UTC is already the next day in Jakarta, which is the day the ledger shows.
	at := time.Date(2026, time.September, 9, 18, 30, 0, 0, time.UTC)
	return []domain.Transaction{
		{
			Name: "Kopi Tuku", Note: "Pagi", CategoryName: "Food & Drink", WalletName: "BCA",
			Type: domain.TransactionTypeExpense, Amount: -25_000, Currency: domain.CurrencyIDR, OccurredAt: at,
		},
		{
			Name: "=HYPERLINK(1)", Note: "Invoice", CategoryName: "Side income", WalletName: "Paypal",
			Type: domain.TransactionTypeIncome, Amount: 1_205, Currency: domain.CurrencyUSD, OccurredAt: at,
		},
	}
}

func write(t *testing.T, format domain.ExportFormat, rows []domain.Transaction) []byte {
	t.Helper()
	var out bytes.Buffer
	writer, err := New(format, &out, Period{})
	require.NoError(t, err)
	require.NoError(t, writer.Write(rows))
	require.NoError(t, writer.Close())
	return out.Bytes()
}

func TestCSV(t *testing.T) {
	t.Parallel()

	got := string(write(t, domain.ExportFormatCSV, sample()))
	assert.Equal(t, "\ufeffdate,time,name,note,category,wallet,type,amount,currency\n"+
		"2026-09-10,01:30,Kopi Tuku,Pagi,Food & Drink,BCA,expense,-25000,IDR\n"+
		"2026-09-10,01:30,'=HYPERLINK(1),Invoice,Side income,Paypal,income,12.05,USD\n", got)
}

func TestCSV_ReadsBackAsAnImport(t *testing.T) {
	t.Parallel()

	parsed, err := statement.Parse(string(write(t, domain.ExportFormatCSV, sample()[1:])),
		statement.Options{Decimals: 2, Location: domain.HomeLocation})
	require.NoError(t, err)
	require.Len(t, parsed.Rows, 1)
	assert.Equal(t, int64(1_205), parsed.Rows[0].Amount)
	assert.Equal(t, "=HYPERLINK(1)", parsed.Rows[0].Description)
}

func TestXLSX(t *testing.T) {
	t.Parallel()

	book, err := excelize.OpenReader(bytes.NewReader(write(t, domain.ExportFormatXLSX, sample())))
	require.NoError(t, err)
	t.Cleanup(func() { _ = book.Close() })

	rows, err := book.GetRows(sheetName)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.Equal(t, []string{"2026-09-10", "01:30", "Kopi Tuku", "Pagi", "Food & Drink", "BCA", "expense", "-25,000", "IDR"}, rows[1])
	assert.Equal(t, "12.05", rows[2][7])

	formula, err := book.GetCellFormula(sheetName, "C3")
	require.NoError(t, err)
	assert.Empty(t, formula, "a name that looks like a formula stays text")
}

func TestPDF(t *testing.T) {
	t.Parallel()

	many := make([]domain.Transaction, 0, 200)
	for range 100 {
		many = append(many, sample()...)
	}
	got := write(t, domain.ExportFormatPDF, many)
	assert.True(t, bytes.HasPrefix(got, []byte("%PDF-")))
	assert.NotEmpty(t, write(t, domain.ExportFormatPDF, nil), "an empty period still makes a file")
}

func TestNew_UnknownFormat(t *testing.T) {
	t.Parallel()

	_, err := New("docx", &bytes.Buffer{}, Period{})
	assert.Error(t, err)
}
