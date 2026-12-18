package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

// ImportMappingDTO: which column, by index, each part of a row comes from; -1 means none.
type ImportMappingDTO struct {
	Date        int `json:"date" binding:"min=-1" example:"0"`
	Description int `json:"description" binding:"min=-1" example:"1"`
	Amount      int `json:"amount" binding:"min=-1" example:"3"`
	Debit       int `json:"debit" binding:"min=-1" example:"-1"`
	Credit      int `json:"credit" binding:"min=-1" example:"-1"`
	Direction   int `json:"direction" binding:"min=-1" example:"4"`
	Category    int `json:"category" binding:"min=-1" example:"-1"`
}

type PreviewImportRequestDTO struct {
	WalletID uuid.UUID `json:"wallet_id" binding:"required"`
	// Content: the CSV file's text.
	Content string `json:"content" binding:"required,max=2000000"`
	// Mapping: leave it out to have the columns recognised.
	Mapping *ImportMappingDTO `json:"mapping" binding:"omitempty"`
	// UnsignedIsIncome: how to read a file that never says which way money ran.
	UnsignedIsIncome bool `json:"unsigned_is_income"`
}

func (r PreviewImportRequestDTO) ToInput() domain.ImportPreviewInput {
	return domain.ImportPreviewInput{
		WalletID:         r.WalletID,
		Content:          r.Content,
		Mapping:          (*domain.ImportMapping)(r.Mapping),
		UnsignedIsIncome: r.UnsignedIsIncome,
	}
}

type ImportColumnDTO struct {
	Index  int    `json:"index" example:"0"`
	Header string `json:"header" example:"Tanggal Transaksi"`
	Sample string `json:"sample" example:"01/12"`
}

type ImportRowDTO struct {
	Line       int       `json:"line" example:"7"`
	Name       string    `json:"name" example:"KOPI TUKU"`
	Note       string    `json:"note" example:"Imported from a statement"`
	Type       string    `json:"type" example:"expense"`
	Amount     int64     `json:"amount" example:"-25000"`
	OccurredAt time.Time `json:"occurred_at" example:"2026-09-10T00:00:00+07:00"`
	// CategoryID: a guess, null when nothing suggests one.
	CategoryID *uuid.UUID `json:"category_id"`
	// Match: what is already on record for the same day and amount.
	Match     string `json:"match" example:"transaction" enums:",transaction,transfer"`
	MatchName string `json:"match_name" example:"Kopi Tuku"`
}

type ImportPreviewResponseDTO struct {
	WalletName       string            `json:"wallet_name" example:"BCA"`
	Currency         string            `json:"currency" example:"IDR"`
	BalanceStatedAt  time.Time         `json:"balance_stated_at" example:"2026-09-01T09:00:00+07:00"`
	Columns          []ImportColumnDTO `json:"columns"`
	Mapping          ImportMappingDTO  `json:"mapping"`
	NeedsMapping     bool              `json:"needs_mapping" example:"false"`
	DirectionUnknown bool              `json:"direction_unknown" example:"false"`
	Rows             []ImportRowDTO    `json:"rows"`
	SkippedLines     int               `json:"skipped_lines" example:"4"`
}

func NewImportPreviewResponseDTO(p *domain.ImportPreview) ImportPreviewResponseDTO {
	columns := make([]ImportColumnDTO, 0, len(p.Columns))
	for _, column := range p.Columns {
		columns = append(columns, ImportColumnDTO(column))
	}
	rows := make([]ImportRowDTO, 0, len(p.Rows))
	for _, row := range p.Rows {
		rows = append(rows, ImportRowDTO{
			Line:       row.Line,
			Name:       row.Name,
			Note:       row.Note,
			Type:       string(row.Type),
			Amount:     row.Amount,
			OccurredAt: row.OccurredAt,
			CategoryID: row.CategoryID,
			Match:      string(row.Match),
			MatchName:  row.MatchName,
		})
	}
	return ImportPreviewResponseDTO{
		WalletName:       p.WalletName,
		Currency:         string(p.Currency),
		BalanceStatedAt:  p.BalanceStatedAt,
		Columns:          columns,
		Mapping:          ImportMappingDTO(p.Mapping),
		NeedsMapping:     p.NeedsMapping,
		DirectionUnknown: p.DirectionUnknown,
		Rows:             rows,
		SkippedLines:     p.SkippedLines,
	}
}

type ImportEntryDTO struct {
	CategoryID uuid.UUID `json:"category_id"`
	Name       string    `json:"name" example:"Kopi Tuku"`
	Note       string    `json:"note" example:"Imported from a statement"`
	Amount     int64     `json:"amount" example:"-25000"`
	OccurredAt time.Time `json:"occurred_at" example:"2026-09-10T00:00:00+07:00"`
}

type ImportTransactionsRequestDTO struct {
	WalletID uuid.UUID        `json:"wallet_id" binding:"required"`
	Rows     []ImportEntryDTO `json:"rows" binding:"required,min=1"`
}

func (r ImportTransactionsRequestDTO) ToInput() domain.ImportInput {
	entries := make([]domain.ImportEntry, 0, len(r.Rows))
	for _, row := range r.Rows {
		entries = append(entries, domain.ImportEntry(row))
	}
	return domain.ImportInput{WalletID: r.WalletID, Entries: entries}
}

type ImportResultResponseDTO struct {
	Imported int `json:"imported" example:"42"`
}
