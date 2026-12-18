package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// HomeLocation: the zone a ledger day is counted in, the one the client stamps entries with.
var HomeLocation = time.FixedZone("WIB", 7*60*60)

// MaxImportRows: one file's worth; a longer statement is brought in by the month.
const MaxImportRows = 1000

// ImportMapping names the column each part of a row is read from, by index, -1 when absent.
type ImportMapping struct {
	Date        int
	Description int
	Amount      int
	Debit       int
	Credit      int
	Direction   int
	Category    int
}

type ImportColumn struct {
	Index  int
	Header string
	Sample string
}

// ImportMatch: what is already on record that a row looks like.
type ImportMatch string

const (
	ImportMatchNone        ImportMatch = ""
	ImportMatchTransaction ImportMatch = "transaction"
	ImportMatchTransfer    ImportMatch = "transfer"
)

// ImportRow: one proposed transaction; nothing is saved until it is sent back.
type ImportRow struct {
	Line       int
	Name       string
	Note       string
	Type       TransactionType
	Amount     int64
	OccurredAt time.Time
	// CategoryID is a guess, nil when nothing in the history or the wording suggests one.
	CategoryID *uuid.UUID
	Match      ImportMatch
	MatchName  string
}

type ImportPreview struct {
	WalletName string
	Currency   Currency
	// BalanceStatedAt: rows dated before it are already inside the stated balance.
	BalanceStatedAt time.Time
	Columns         []ImportColumn
	Mapping         ImportMapping
	// NeedsMapping: the columns could not be told apart, so Rows is empty until someone names them.
	NeedsMapping bool
	// DirectionUnknown: the file never says in or out, so every row was read one way.
	DirectionUnknown bool
	Rows             []ImportRow
	SkippedLines     int
}

type ImportPreviewInput struct {
	WalletID         uuid.UUID
	Content          string
	Mapping          *ImportMapping
	UnsignedIsIncome bool
}

type ImportEntry struct {
	CategoryID uuid.UUID
	Name       string
	Note       string
	Amount     int64
	OccurredAt time.Time
}

type ImportInput struct {
	WalletID uuid.UUID
	Entries  []ImportEntry
}

type ImportService interface {
	Preview(ctx context.Context, userID uuid.UUID, input ImportPreviewInput, now time.Time) (*ImportPreview, error)
	// Import saves every entry or none of them.
	Import(ctx context.Context, userID uuid.UUID, input ImportInput) (int, error)
}
