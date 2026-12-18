package service

import (
	"sort"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

// statementNoise: words a bank prints on every line, which say nothing about the merchant.
var statementNoise = map[string]struct{}{
	"trsf": {}, "transfer": {}, "banking": {}, "ebanking": {}, "mbanking": {}, "qris": {}, "debit": {}, "debet": {},
	"kredit": {}, "credit": {}, "kartu": {}, "pembayaran": {}, "payment": {}, "transaksi": {}, "transaction": {},
	"tanggal": {}, "otomatis": {}, "biaya": {}, "dari": {}, "from": {}, "the": {}, "idr": {}, "ftscy": {},
}

// categoryKeywords point a merchant word at one of the template's category names.
var categoryKeywords = []struct {
	category string
	words    []string
}{
	{"Food & Drink", []string{
		"kopi", "coffee", "cafe", "resto", "restoran", "restaurant", "warung", "makan", "bakso", "kfc", "mcd", "mcdonalds",
		"starbucks", "gofood", "grabfood", "shopeefood", "indomaret", "alfamart", "supermarket", "bakery", "roti",
	}},
	{"Transport", []string{
		"gojek", "grab", "goride", "gocar", "grabcar", "bluebird", "maxim", "pertamina", "spbu", "shell", "bensin",
		"parkir", "parking", "tol", "etoll", "kereta", "kai", "mrt", "lrt", "transjakarta",
	}},
	{"Subscription", []string{
		"netflix", "spotify", "youtube", "disney", "icloud", "chatgpt", "openai", "claude", "anthropic", "adobe", "canva", "vidio",
	}},
	{"Utilities", []string{
		"pln", "listrik", "pdam", "indihome", "telkomsel", "indosat", "biznet", "internet", "wifi", "pulsa", "token",
	}},
	{"Health", []string{"apotek", "farma", "halodoc", "klinik", "dokter", "rumahsakit", "bpjs", "pharmacy", "gym"}},
	{"Housing", []string{"kos", "kost", "kontrakan", "sewa", "rent", "ipl", "apartemen", "kpr"}},
	{"Salary", []string{"gaji", "salary", "payroll"}},
	{"Bonus", []string{"bonus", "thr"}},
	{"Investment", []string{"dividen", "dividend", "bunga", "interest", "reksadana", "kupon"}},
	{"Side income", []string{"freelance", "honor", "honorarium"}},
}

type learnedName struct {
	words    []string
	category uuid.UUID
	uses     int
}

// categoryGuesser proposes a category from what this account filed before, then from common merchants.
type categoryGuesser struct {
	byName   map[domain.TransactionType]map[string]uuid.UUID
	learned  map[domain.TransactionType][]learnedName
	keywords map[domain.TransactionType]map[string]uuid.UUID
}

func newCategoryGuesser(options []domain.OptionCategoryType, usage []domain.CategoryUsage) categoryGuesser {
	guesser := categoryGuesser{
		byName:   map[domain.TransactionType]map[string]uuid.UUID{},
		learned:  map[domain.TransactionType][]learnedName{},
		keywords: map[domain.TransactionType]map[string]uuid.UUID{},
	}

	offered := make(map[uuid.UUID]struct{}, len(options))
	for _, option := range options {
		kind := domain.TransactionType(option.Type)
		if guesser.byName[kind] == nil {
			guesser.byName[kind] = map[string]uuid.UUID{}
			guesser.keywords[kind] = map[string]uuid.UUID{}
		}
		guesser.byName[kind][strings.ToLower(option.Name)] = option.ID
		offered[option.ID] = struct{}{}
	}

	for _, entry := range categoryKeywords {
		for kind, names := range guesser.byName {
			if id, ok := names[strings.ToLower(entry.category)]; ok {
				for _, word := range entry.words {
					guesser.keywords[kind][word] = id
				}
			}
		}
	}

	for _, row := range usage {
		words := merchantWords(row.Name)
		if _, ok := offered[row.CategoryID]; !ok || len(words) == 0 {
			continue
		}
		guesser.learned[row.Type] = append(guesser.learned[row.Type],
			learnedName{words: words, category: row.CategoryID, uses: row.Uses})
	}
	for _, names := range guesser.learned {
		// The most specific name wins, then the most used one.
		sort.SliceStable(names, func(i, j int) bool {
			if len(names[i].words) != len(names[j].words) {
				return len(names[i].words) > len(names[j].words)
			}
			return names[i].uses > names[j].uses
		})
	}
	return guesser
}

func (g categoryGuesser) guess(kind domain.TransactionType, description, stated string) *uuid.UUID {
	if id, ok := g.byName[kind][strings.ToLower(strings.TrimSpace(stated))]; ok {
		return &id
	}

	words := merchantWords(description)
	present := make(map[string]struct{}, len(words))
	for _, word := range words {
		present[word] = struct{}{}
	}
	for _, name := range g.learned[kind] {
		if containsAll(present, name.words) {
			id := name.category
			return &id
		}
	}
	for _, word := range words {
		if id, ok := g.keywords[kind][word]; ok {
			return &id
		}
	}
	return nil
}

func containsAll(present map[string]struct{}, words []string) bool {
	for _, word := range words {
		if _, ok := present[word]; !ok {
			return false
		}
	}
	return true
}

// shortestMerchantWord keeps "kfc" and drops the two-letter codes banks scatter about.
const shortestMerchantWord = 3

// merchantWords: the distinct words of a description that could name who was paid.
func merchantWords(text string) []string {
	fields := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})

	seen := map[string]struct{}{}
	words := []string{}
	for _, field := range fields {
		if len(field) < shortestMerchantWord || strings.ContainsAny(field, "0123456789") {
			continue
		}
		if _, noise := statementNoise[field]; noise {
			continue
		}
		if _, dup := seen[field]; dup {
			continue
		}
		seen[field] = struct{}{}
		words = append(words, field)
	}
	return words
}
