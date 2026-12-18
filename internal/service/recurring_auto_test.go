package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/internal/mocks"
)

// paymentLog is the transaction service as the schedule sees it: payments go in.
type paymentLog struct {
	domain.TransactionService
	written []domain.CreateTransactionInput
	refuse  uuid.UUID // a wallet that can no longer be paid from
}

func (p *paymentLog) Create(
	_ context.Context, _ uuid.UUID, input domain.CreateTransactionInput,
) (*domain.Transaction, error) {
	if input.WalletID == p.refuse {
		return nil, errors.New("wallet is gone")
	}
	p.written = append(p.written, input)
	return &domain.Transaction{}, nil
}

func autoItem(due time.Time) *domain.Recurring {
	return &domain.Recurring{
		ID: uuid.New(), UserID: uuid.New(), WalletID: uuid.New(), CategoryID: uuid.New(),
		Name: "Biznet Home", Amount: 425_000, Currency: domain.CurrencyIDR,
		Frequency: domain.RecurringMonthly, NextDueDate: due, AnchorDay: due.Day(), AutoRecord: true,
	}
}

// scheduleOver wires the service to a repository that stores what Update writes.
func scheduleOver(payments *paymentLog, now time.Time, items ...*domain.Recurring) (*RecurringService, *mocks.RecurringRepository) {
	repo := &mocks.RecurringRepository{}
	refs := make([]domain.RecurringRef, 0, len(items))
	for _, item := range items {
		refs = append(refs, domain.RecurringRef{ID: item.ID, UserID: item.UserID})
		repo.On("GetByID", mock.Anything, item.ID, item.UserID).Return(item, nil)
		repo.On("Update", mock.Anything, mock.MatchedBy(func(r *domain.Recurring) bool { return r.ID == item.ID })).
			Run(func(args mock.Arguments) { *item = *args.Get(1).(*domain.Recurring) }).Return(nil)
	}
	repo.On("Lock", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	repo.On("ListAutoDue", mock.Anything, homeDay(now)).Return(refs, nil)

	return &RecurringService{
		recurringRepo: repo, transactionService: payments, txManager: &mocks.TxManager{},
		auditLogRepo: &mocks.AuditLogRepository{}, now: func() time.Time { return now },
	}, repo
}

func TestRecordDue(t *testing.T) {
	t.Parallel()

	// 18:30 UTC on the 14th is already the 15th in the ledger's own zone.
	now := time.Date(2026, time.December, 14, 18, 30, 0, 0, time.UTC)

	t.Run("a payment due today is recorded once and moves on", func(t *testing.T) {
		t.Parallel()
		item, payments := autoItem(day(2026, time.December, 15)), &paymentLog{}
		service, _ := scheduleOver(payments, now, item)

		count, err := service.RecordDue(t.Context(), now)
		require.NoError(t, err)
		assert.Equal(t, 1, count)
		require.Len(t, payments.written, 1)
		assert.Equal(t, int64(-425_000), payments.written[0].Amount)
		assert.Equal(t, autoRecurringNote, payments.written[0].Note)
		assert.Equal(t, now, payments.written[0].OccurredAt)
		assert.Equal(t, day(2027, time.January, 15), item.NextDueDate)

		count, err = service.RecordDue(t.Context(), now)
		require.NoError(t, err)
		assert.Zero(t, count, "a second round finds nothing left to do")
	})

	t.Run("what was missed is dated on its own day", func(t *testing.T) {
		t.Parallel()
		item, payments := autoItem(day(2026, time.October, 31)), &paymentLog{}
		service, _ := scheduleOver(payments, now, item)

		count, err := service.RecordDue(t.Context(), now)
		require.NoError(t, err)
		assert.Equal(t, 2, count)
		assert.Equal(t, time.Date(2026, time.October, 31, 9, 0, 0, 0, domain.HomeLocation), payments.written[0].OccurredAt)
		assert.Equal(t, time.Date(2026, time.November, 30, 9, 0, 0, 0, domain.HomeLocation), payments.written[1].OccurredAt)
		assert.Equal(t, day(2026, time.December, 31), item.NextDueDate)
	})

	t.Run("one that fails stays due and does not stop the next", func(t *testing.T) {
		t.Parallel()
		broken, fine := autoItem(day(2026, time.December, 15)), autoItem(day(2026, time.December, 15))
		payments := &paymentLog{refuse: broken.WalletID}
		service, _ := scheduleOver(payments, now, broken, fine)

		count, err := service.RecordDue(t.Context(), now)
		require.Error(t, err)
		assert.Equal(t, 1, count)
		assert.Equal(t, day(2026, time.December, 15), broken.NextDueDate)
		assert.Equal(t, day(2027, time.January, 15), fine.NextDueDate)
	})

	t.Run("switched back to manual before its turn", func(t *testing.T) {
		t.Parallel()
		item, payments := autoItem(day(2026, time.December, 15)), &paymentLog{}
		item.AutoRecord = false
		service, _ := scheduleOver(payments, now, item)

		count, err := service.RecordDue(t.Context(), now)
		require.NoError(t, err)
		assert.Zero(t, count)
		assert.Empty(t, payments.written)
	})
}

func TestUpdateSwitchesAutoRecord(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 15, 3, 0, 0, 0, time.UTC)
	yes := true

	cases := []struct {
		name     string
		due      time.Time
		wasAuto  bool
		wantCode string
		written  int
	}{
		{name: "an overdue item is refused", due: day(2026, time.November, 15), wantCode: domain.CodeRecurringAutoOverdue},
		{name: "due today is recorded with the save", due: day(2026, time.December, 15), written: 1},
		{name: "due later waits for its day", due: day(2026, time.December, 20)},
		{name: "one already running may be edited while behind", due: day(2026, time.December, 14), wasAuto: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			item, payments := autoItem(tc.due), &paymentLog{}
			item.AutoRecord = tc.wasAuto
			service, _ := scheduleOver(payments, now, item)

			_, err := service.Update(t.Context(), item.UserID, item.ID, domain.UpdateRecurringInput{AutoRecord: &yes})
			assert.Len(t, payments.written, tc.written)
			if tc.wantCode == "" {
				require.NoError(t, err)
				return
			}
			var refused *domain.Error
			require.ErrorAs(t, err, &refused)
			assert.Equal(t, tc.wantCode, refused.Code)
		})
	}
}
