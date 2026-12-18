package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Transaction struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	CategoryID   uuid.UUID
	WalletID     uuid.UUID
	CategoryName string
	WalletName   string
	Name         string
	Note         string
	Type         TransactionType
	Amount       int64
	Currency     Currency
	OccurredAt   time.Time
	CreatedAt    time.Time
	CreatedBy    *uuid.UUID
	UpdatedAt    time.Time
	UpdatedBy    *uuid.UUID
	DeletedBy    *uuid.UUID
}

type TransactionFilter struct {
	Search       string
	Limit        int
	Offset       int
	OrderBy      string // ORDER BY clause, may only be filled via pagination.Sortable
	CategoryID   *uuid.UUID
	WalletID     *uuid.UUID
	Type         *TransactionType
	OccurredFrom *time.Time
	OccurredTo   *time.Time
}

// NoLimit reads every row a filter matches; only for callers that bound the filter themselves.
const NoLimit = -1

// CategoryUsage: how often a name was filed under a category, what an import learns from.
type CategoryUsage struct {
	Name       string
	Type       TransactionType
	CategoryID uuid.UUID
	Uses       int
}

// What counts as a habit: recorded this often, inside this many days, the likeliest few of them.
const (
	FrequentEntryMinUses = 2
	FrequentEntryDays    = 90
	FrequentEntryLimit   = 6
)

// ExportFormat: the files a ledger can be downloaded as.
type ExportFormat string

const (
	ExportFormatCSV  ExportFormat = "csv"
	ExportFormatXLSX ExportFormat = "xlsx"
	ExportFormatPDF  ExportFormat = "pdf"
)

// exportRowLimits: a CSV is streamed; the other two are built in memory first.
var exportRowLimits = map[ExportFormat]int{
	ExportFormatCSV:  200_000,
	ExportFormatXLSX: 50_000,
	ExportFormatPDF:  5_000,
}

// RowLimit is zero for a format that does not exist.
func (f ExportFormat) RowLimit() int { return exportRowLimits[f] }

type TransactionType string

const (
	TransactionTypeExpense TransactionType = "expense"
	TransactionTypeIncome  TransactionType = "income"
)

func (t TransactionType) Valid() bool {
	switch t {
	case TransactionTypeExpense, TransactionTypeIncome:
		return true
	}
	return false
}

// MatchesCategoryType: a row has to agree with the category it is filed under.
func (t TransactionType) MatchesCategoryType(categoryType string) bool {
	return string(t) == categoryType
}

// TransactionCurrencyTotal: one currency's totals, for the currencies the headline cannot state.
type TransactionCurrencyTotal struct {
	Currency Currency
	MoneyIn  int64
	MoneyOut int64
	Net      int64
	Entries  int
}

// TransactionSummary: totals over everything the filter matches, base currency headline only.
type TransactionSummary struct {
	BaseCurrency Currency
	MoneyIn      int64
	MoneyOut     int64
	Net          int64
	OtherEntries int
	ByCurrency   []TransactionCurrencyTotal
}

// TimeRange: half-open, [From, To), so a boundary falls in exactly one period.
type TimeRange struct {
	From time.Time
	To   time.Time
}

// CategorySpend: one category's expense inside a period, stated positive.
type CategorySpend struct {
	CategoryID uuid.UUID
	Name       string
	Icon       string
	Color      string
	Spent      int64
}

// TransactionPeriodTotals: one period, base currency only; MoneyOut stays negative.
type TransactionPeriodTotals struct {
	MoneyIn        int64
	MoneyOut       int64
	Net            int64
	IncomeEntries  int
	ExpenseEntries int
	ByCategory     []CategorySpend
}

// TransactionOverview: the reported month beside the month its deltas are measured against.
type TransactionOverview struct {
	BaseCurrency Currency
	PeriodStart  time.Time
	Current      TransactionPeriodTotals
	Previous     TransactionPeriodTotals
	OtherEntries int
	// TransferNet: what transfers this month did to the counted base-currency wallets.
	TransferNet int64
}

// TransactionTrendBucket: how the trend chart divides its window.
type TransactionTrendBucket string

const (
	TrendBucketWeek  TransactionTrendBucket = "week"
	TrendBucketMonth TransactionTrendBucket = "month"
)

// TransactionTrendRange: the two windows the chart offers, and what each one buckets by.
type TransactionTrendRange string

const (
	TrendRangeWeekly  TransactionTrendRange = "weekly"
	TrendRangeMonthly TransactionTrendRange = "monthly"
)

func (r TransactionTrendRange) Valid() bool {
	switch r {
	case TrendRangeWeekly, TrendRangeMonthly:
		return true
	}
	return false
}

// TrendMonths: how many months the monthly range covers, the current one included.
const TrendMonths = 6

// TransactionTrendPoint: one bar; empty periods are points too.
type TransactionTrendPoint struct {
	Start    time.Time
	MoneyIn  int64
	MoneyOut int64
}

// TransactionTrend: the chart's points and the one currency they count.
type TransactionTrend struct {
	BaseCurrency Currency
	Points       []TransactionTrendPoint
}

type TransactionRepository interface {
	List(ctx context.Context, userID uuid.UUID, filter TransactionFilter) ([]Transaction, int, error)
	// ListRows: the same rows without the count, for an export or a lookup.
	ListRows(ctx context.Context, userID uuid.UUID, filter TransactionFilter) ([]Transaction, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*Transaction, error)
	Create(ctx context.Context, transaction *Transaction) error
	CreateBatch(ctx context.Context, transactions []Transaction) error
	CategoryUsage(ctx context.Context, userID uuid.UUID) ([]CategoryUsage, error)
	// Frequent: the latest entry of each thing recorded repeatedly since then, most used first.
	Frequent(ctx context.Context, userID uuid.UUID, since time.Time) ([]Transaction, error)
	Update(ctx context.Context, transaction *Transaction) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	Summary(ctx context.Context, userID uuid.UUID, filter TransactionFilter) (TransactionSummary, error)
	ExistsByCategory(ctx context.Context, categoryID, userID uuid.UUID) (bool, error)
	Overview(ctx context.Context, userID uuid.UUID, current, previous TimeRange) (TransactionOverview, error)
	Trend(ctx context.Context, userID uuid.UUID, window TimeRange, bucket TransactionTrendBucket) ([]TransactionTrendPoint, error)
	// MonthlyCategorySpend: base-currency expense per category per month, spenders only.
	MonthlyCategorySpend(ctx context.Context, userID uuid.UUID, window TimeRange) ([]MonthCategorySpend, error)
}

type CreateTransactionInput struct {
	CategoryID uuid.UUID
	WalletID   uuid.UUID
	Name       string
	Note       string
	Type       TransactionType
	Amount     int64
	Currency   Currency
	OccurredAt time.Time
}

type UpdateTransactionInput struct {
	CategoryID *uuid.UUID
	WalletID   *uuid.UUID
	Name       *string
	Note       *string
	Type       *TransactionType
	Amount     *int64
	Currency   *Currency
	OccurredAt *time.Time
}

type TransactionService interface {
	List(ctx context.Context, userID uuid.UUID, filter TransactionFilter) ([]Transaction, int, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*Transaction, error)
	Create(ctx context.Context, userID uuid.UUID, input CreateTransactionInput) (*Transaction, error)
	Update(ctx context.Context, id, userID uuid.UUID, input UpdateTransactionInput) (*Transaction, error)
	Delete(ctx context.Context, id, userID uuid.UUID) error
	Summary(ctx context.Context, userID uuid.UUID, filter TransactionFilter) (TransactionSummary, error)
	Overview(ctx context.Context, userID uuid.UUID, month time.Time) (TransactionOverview, error)
	Frequent(ctx context.Context, userID uuid.UUID, now time.Time) ([]Transaction, error)
	// Export yields every matching row batch by batch, after refusing a set the format cannot hold.
	Export(ctx context.Context, userID uuid.UUID, filter TransactionFilter, format ExportFormat, yield func([]Transaction) error) error
	Trend(ctx context.Context, userID uuid.UUID, trendRange TransactionTrendRange, now time.Time) (TransactionTrend, error)
}
