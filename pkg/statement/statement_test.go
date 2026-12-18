package statement

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var jakarta = time.FixedZone("WIB", 7*60*60)

func options() Options {
	return Options{Today: time.Date(2026, time.January, 10, 12, 0, 0, 0, jakarta), Location: jakarta}
}

func day(year int, month time.Month, date int) time.Time {
	return time.Date(year, month, date, 0, 0, 0, 0, jakarta)
}

func TestParseAmount(t *testing.T) {
	t.Parallel()

	cases := []struct {
		text     string
		decimals int
		want     int64
		signed   bool
	}{
		{"50000", 0, 50_000, false},
		{"50.000", 0, 50_000, false},
		{"50,000", 0, 50_000, false},
		{"1.234.567", 0, 1_234_567, false},
		{"1,234,567.00", 0, 1_234_567, false},
		{"1.234.567,00", 0, 1_234_567, false},
		{"50000.00", 0, 50_000, false},
		{"Rp 25.000", 0, 25_000, false},
		{"Rp25.000,00", 0, 25_000, false},
		{"-Rp25.000", 0, -25_000, true},
		{"Rp -25.000", 0, -25_000, true},
		{"+ 25.000", 0, 25_000, true},
		{"(25,000.00)", 0, -25_000, true},
		{"50,000.00 DB", 0, -50_000, true},
		{"50,000.00 CR", 0, 50_000, true},
		{"25.000-", 0, -25_000, true},
		{"12.5", 2, 1_250, false},
		{"$12.50", 2, 1_250, false},
		{"12,50", 2, 1_250, false},
		{"1,180.05", 2, 118_005, false},
		{"0.995", 2, 995_00, false},
		{"1234.56", 0, 1_235, false},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			t.Parallel()
			got, signed, ok := ParseAmount(tc.text, tc.decimals)
			require.True(t, ok)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.signed, signed)
		})
	}

	for _, text := range []string{"", "abc", "KCP 123", "12/08/2026", "Rp", "99999999999999999999"} {
		_, _, ok := ParseAmount(text, 0)
		assert.False(t, ok, "%q is not a figure", text)
	}
}

func TestParse_BCA(t *testing.T) {
	t.Parallel()

	const file = `No. rekening : ,'0123456789
Nama : ,BUDI SANTOSO
Periode : ,01/12/2025 - 31/12/2025
Kode Mata Uang : ,Rp

Tanggal Transaksi,Keterangan,Cabang,Jumlah,,Saldo
'01/12,"TRSF E-BANKING DB 0112/FTSCY/WS95031   25000.00 KOPI TUKU",'0000,"25,000.00",DB,"1,975,000.00"
'25/12,"KR OTOMATIS GAJI PT AKSA",'0998,"8,500,000.00",CR,"10,475,000.00"

Saldo Awal : ,"2,000,000.00"
Mutasi Debet : ,"25,000.00",1
`
	got, err := Parse(file, options())
	require.NoError(t, err)
	require.Len(t, got.Rows, 2)

	assert.Equal(t, day(2025, time.December, 1), got.Rows[0].Date, "the period supplies the year")
	assert.Equal(t, int64(-25_000), got.Rows[0].Amount)
	assert.Equal(t, "TRSF E-BANKING DB 0112/FTSCY/WS95031 25000.00 KOPI TUKU", got.Rows[0].Description)
	assert.Equal(t, int64(8_500_000), got.Rows[1].Amount)
	assert.Len(t, got.Skipped, 2, "the footer is skipped, not imported")
	assert.False(t, got.DirectionUnknown)
}

func TestParse_DebitAndCreditColumns(t *testing.T) {
	t.Parallel()

	const file = "Tanggal;Uraian;Debet;Kredit;Saldo\n" +
		"27 Agu 2025;Listrik PLN;350.000,00;;1.650.000,00\n" +
		"28 Agu 2025;Setoran;;500.000,00;2.150.000,00\n"

	got, err := Parse(file, options())
	require.NoError(t, err)
	require.Len(t, got.Rows, 2)
	assert.Equal(t, day(2025, time.August, 27), got.Rows[0].Date)
	assert.Equal(t, int64(-350_000), got.Rows[0].Amount)
	assert.Equal(t, int64(500_000), got.Rows[1].Amount)
}

func TestParse_OwnExport(t *testing.T) {
	t.Parallel()

	const file = "\ufeffdate,time,name,note,category,wallet,type,amount,currency\n" +
		"2026-01-05,08:30,Kopi Tuku,Pagi,Food & Drink,BCA,expense,-25000,IDR\n" +
		"2026-01-05,09:00,Gaji,Bulanan,Salary,BCA,income,8500000,IDR\n"

	got, err := Parse(file, options())
	require.NoError(t, err)
	require.Len(t, got.Rows, 2)
	assert.Equal(t, "Kopi Tuku", got.Rows[0].Description)
	assert.Equal(t, "Food & Drink", got.Rows[0].Category)
	assert.Equal(t, int64(-25_000), got.Rows[0].Amount)
	assert.Equal(t, int64(8_500_000), got.Rows[1].Amount)
}

func TestParse_MonthFirstIsReadFromTheWholeColumn(t *testing.T) {
	t.Parallel()

	const file = "Date,Description,Amount\n08/05/2025,Coffee,-4.50\n08/27/2025,Refund,12.00\n"
	opts := options()
	opts.Decimals = 2

	got, err := Parse(file, opts)
	require.NoError(t, err)
	require.Len(t, got.Rows, 2)
	assert.Equal(t, day(2025, time.August, 5), got.Rows[0].Date)
	assert.Equal(t, int64(-450), got.Rows[0].Amount)
	assert.Equal(t, int64(1_200), got.Rows[1].Amount, "a bare figure beside signed ones is money in")
}

func TestParse_UnsignedRowsBeforeASignedOneAreMoneyIn(t *testing.T) {
	t.Parallel()

	const file = "Date,Description,Amount\n2025-08-01,Salary,8500000\n2025-08-02,Coffee,-25000\n"
	got, err := Parse(file, options())
	require.NoError(t, err)
	require.Len(t, got.Rows, 2)
	assert.Equal(t, int64(8_500_000), got.Rows[0].Amount, "order in the file must not decide the direction")
}

func TestParse_SaysWhenNothingGivesTheDirection(t *testing.T) {
	t.Parallel()

	const file = "Tanggal,Keterangan,Nominal\n01/08/2025,Kopi,25000\n"
	got, err := Parse(file, options())
	require.NoError(t, err)
	assert.True(t, got.DirectionUnknown)
	assert.Equal(t, int64(-25_000), got.Rows[0].Amount)

	opts := options()
	opts.UnsignedIsIncome = true
	got, err = Parse(file, opts)
	require.NoError(t, err)
	assert.Equal(t, int64(25_000), got.Rows[0].Amount)
}

func TestParse_YearlessDatesNeverLandInTheFuture(t *testing.T) {
	t.Parallel()

	const file = "Tanggal,Keterangan,Jumlah\n30/12,Kopi,25000 DB\n05/01,Teh,10000 DB\n"
	got, err := Parse(file, options())
	require.NoError(t, err)
	require.Len(t, got.Rows, 2)
	assert.Equal(t, day(2025, time.December, 30), got.Rows[0].Date)
	assert.Equal(t, day(2026, time.January, 5), got.Rows[1].Date)
}

func TestParse_WithoutAHeader(t *testing.T) {
	t.Parallel()

	const file = "2025-08-01,Kopi Tuku,-25000\n2025-08-02,Gaji,8500000\n"
	got, err := Parse(file, options())
	require.NoError(t, err)
	require.Len(t, got.Rows, 2)
	assert.Equal(t, "Kopi Tuku", got.Rows[0].Description)
}

func TestParse_Failures(t *testing.T) {
	t.Parallel()

	_, err := Parse("  \n\n", options())
	require.ErrorIs(t, err, ErrEmpty)

	got, err := Parse("a,b,c\nfoo,bar,baz\n", options())
	require.ErrorIs(t, err, ErrUnmapped)
	assert.Len(t, got.Columns, 3, "the columns come back so a person can name them")
}

func TestParse_MappingOverridesDetection(t *testing.T) {
	t.Parallel()

	const file = "Foo,Bar,Baz\n01/08/2025,Kopi,25000\n"
	opts := options()
	mapping := emptyMapping()
	mapping.Date, mapping.Description, mapping.Debit = 0, 1, 2
	opts.Mapping = &mapping

	got, err := Parse(file, opts)
	require.NoError(t, err)
	require.Len(t, got.Rows, 1)
	assert.Equal(t, int64(-25_000), got.Rows[0].Amount)
}
