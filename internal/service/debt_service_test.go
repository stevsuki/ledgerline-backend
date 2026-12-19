package service_test

import (
	"context"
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

type debtFixture struct {
	userID   uuid.UUID
	bca      *domain.Wallet
	cash     *domain.Wallet
	dollars  *domain.Wallet
	stranger uuid.UUID
	debts    *mocks.DebtRepository
	wallets  *mocks.WalletRepository
	svc      domain.DebtService
}

func newDebtFixture() *debtFixture {
	f := &debtFixture{
		userID:   uuid.New(),
		bca:      &domain.Wallet{ID: uuid.New(), Name: "BCA", Currency: domain.CurrencyIDR},
		cash:     &domain.Wallet{ID: uuid.New(), Name: "Cash", Currency: domain.CurrencyIDR},
		dollars:  &domain.Wallet{ID: uuid.New(), Name: "Wise", Currency: domain.CurrencyUSD},
		stranger: uuid.New(),
		debts:    new(mocks.DebtRepository),
		wallets:  new(mocks.WalletRepository),
	}
	for _, wallet := range []*domain.Wallet{f.bca, f.cash, f.dollars} {
		f.wallets.On("GetByID", mock.Anything, wallet.ID, f.userID).Return(wallet, nil)
	}
	f.wallets.On("GetByID", mock.Anything, f.stranger, f.userID).
		Return(nil, domain.NotFound(domain.CodeWalletNotFound, "wallet not found"))
	f.svc = service.NewDebtService(f.debts, f.wallets, new(mocks.TxManager), new(mocks.AuditLogRepository), new(mocks.UserRepository))
	return f
}

func assertDomainError(t *testing.T, err error, code, field string) {
	t.Helper()
	failure, ok := domain.AsError(err)
	require.True(t, ok, "want a domain error, got %v", err)
	assert.Equal(t, code, failure.Code)
	assert.Equal(t, field, failure.Field)
}

func TestDebtService_Create(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.December, 10, 9, 0, 0, 0, time.UTC)
	before := time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC)
	sameDay := time.Date(2026, time.December, 10, 0, 0, 0, 0, time.UTC)

	cases := []struct {
		name      string
		input     func(f *debtFixture) domain.CreateDebtInput
		wantCode  string
		wantField string
	}{
		{
			name: "a loan taken takes the wallet's currency",
			input: func(f *debtFixture) domain.CreateDebtInput {
				return domain.CreateDebtInput{
					Direction: domain.DebtPayable, Counterparty: " Budi ",
					WalletID: f.dollars.ID, Amount: 1_000, OccurredAt: at, DueDate: &sameDay,
				}
			},
		},
		{
			name: "the direction has to be one of the two",
			input: func(f *debtFixture) domain.CreateDebtInput {
				return domain.CreateDebtInput{Direction: "gift", Counterparty: "Budi", WalletID: f.bca.ID, Amount: 1}
			},
			wantCode: domain.CodeDebtInvalidDirection, wantField: "direction",
		},
		{
			name: "somebody has to be on the other side",
			input: func(f *debtFixture) domain.CreateDebtInput {
				return domain.CreateDebtInput{Direction: domain.DebtReceivable, Counterparty: "  ", WalletID: f.bca.ID, Amount: 1}
			},
			wantCode: domain.CodeDebtInvalidData, wantField: "counterparty",
		},
		{
			name: "a name longer than its column",
			input: func(f *debtFixture) domain.CreateDebtInput {
				return domain.CreateDebtInput{
					Direction: domain.DebtReceivable, WalletID: f.bca.ID, Amount: 1,
					Counterparty: strings.Repeat("a", domain.DebtCounterpartyMaxLength+1),
				}
			},
			wantCode: domain.CodeDebtInvalidData, wantField: "counterparty",
		},
		{
			name: "nothing owed is not a debt",
			input: func(f *debtFixture) domain.CreateDebtInput {
				return domain.CreateDebtInput{Direction: domain.DebtPayable, Counterparty: "Budi", WalletID: f.bca.ID}
			},
			wantCode: domain.CodeDebtInvalidAmount, wantField: "amount",
		},
		{
			name: "due before it was owed",
			input: func(f *debtFixture) domain.CreateDebtInput {
				return domain.CreateDebtInput{
					Direction: domain.DebtPayable, Counterparty: "Budi",
					WalletID: f.bca.ID, Amount: 1, OccurredAt: at, DueDate: &before,
				}
			},
			wantCode: domain.CodeDebtInvalidDate, wantField: "due_date",
		},
		{
			name: "somebody else's wallet is refused by field",
			input: func(f *debtFixture) domain.CreateDebtInput {
				return domain.CreateDebtInput{Direction: domain.DebtPayable, Counterparty: "Budi", WalletID: f.stranger, Amount: 1}
			},
			wantCode: domain.CodeDebtInvalidWallet, wantField: "wallet_id",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newDebtFixture()
			var saved *domain.Debt
			f.debts.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				saved = args.Get(1).(*domain.Debt)
			}).Return(nil)
			f.debts.On("GetByID", mock.Anything, mock.Anything, f.userID).Return(func(uuid.UUID) *domain.Debt { return saved }, nil).Maybe()

			_, err := f.svc.Create(context.Background(), f.userID, tc.input(f))

			if tc.wantCode != "" {
				assertDomainError(t, err, tc.wantCode, tc.wantField)
				f.debts.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, saved)
			assert.Equal(t, "Budi", saved.Counterparty)
			assert.Equal(t, domain.CurrencyUSD, saved.Currency)
			assert.Equal(t, f.dollars.ID, saved.WalletID)
		})
	}
}

func TestDebtService_AddPayment(t *testing.T) {
	t.Parallel()

	borrowed := time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC)
	paidAt := time.Date(2026, time.December, 18, 10, 0, 0, 0, time.UTC)

	cases := []struct {
		name       string
		input      func(f *debtFixture) domain.CreateDebtPaymentInput
		wantCode   string
		wantField  string
		wantWallet func(f *debtFixture) uuid.UUID
	}{
		{
			name: "a part payment goes through the debt's own wallet by default",
			input: func(*debtFixture) domain.CreateDebtPaymentInput {
				return domain.CreateDebtPaymentInput{Amount: 400_000, PaidAt: paidAt}
			},
			wantWallet: func(f *debtFixture) uuid.UUID { return f.bca.ID },
		},
		{
			name: "paying off exactly what is left, from another wallet",
			input: func(f *debtFixture) domain.CreateDebtPaymentInput {
				return domain.CreateDebtPaymentInput{Amount: 1_500_000, WalletID: &f.cash.ID, PaidAt: paidAt}
			},
			wantWallet: func(f *debtFixture) uuid.UUID { return f.cash.ID },
		},
		{
			name: "more than is owed",
			input: func(*debtFixture) domain.CreateDebtPaymentInput {
				return domain.CreateDebtPaymentInput{Amount: 1_500_001, PaidAt: paidAt}
			},
			wantCode: domain.CodeDebtOverpaid, wantField: "amount",
		},
		{
			name: "a wallet in another currency",
			input: func(f *debtFixture) domain.CreateDebtPaymentInput {
				return domain.CreateDebtPaymentInput{Amount: 1, WalletID: &f.dollars.ID, PaidAt: paidAt}
			},
			wantCode: domain.CodeDebtPaymentWrongMoney, wantField: "wallet_id",
		},
		{
			name: "paid before it was borrowed",
			input: func(*debtFixture) domain.CreateDebtPaymentInput {
				return domain.CreateDebtPaymentInput{Amount: 1, PaidAt: borrowed.AddDate(0, 0, -1)}
			},
			wantCode: domain.CodeDebtInvalidDate, wantField: "paid_at",
		},
		{
			name: "zero is not a payment",
			input: func(*debtFixture) domain.CreateDebtPaymentInput {
				return domain.CreateDebtPaymentInput{PaidAt: paidAt}
			},
			wantCode: domain.CodeDebtInvalidAmount, wantField: "amount",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newDebtFixture()
			debt := &domain.Debt{
				ID: uuid.New(), UserID: f.userID, Direction: domain.DebtPayable, Counterparty: "Budi",
				WalletID: f.bca.ID, Amount: 2_000_000, Paid: 500_000, Currency: domain.CurrencyIDR, OccurredAt: borrowed,
			}
			f.debts.On("Lock", mock.Anything, debt.ID, f.userID).Return(nil)
			f.debts.On("GetByID", mock.Anything, debt.ID, f.userID).Return(debt, nil)
			var saved *domain.DebtPayment
			f.debts.On("CreatePayment", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				saved = args.Get(1).(*domain.DebtPayment)
			}).Return(nil)

			_, err := f.svc.AddPayment(context.Background(), f.userID, debt.ID, tc.input(f))

			if tc.wantCode != "" {
				assertDomainError(t, err, tc.wantCode, tc.wantField)
				f.debts.AssertNotCalled(t, "CreatePayment", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, saved)
			assert.Equal(t, tc.wantWallet(f), saved.WalletID)
			assert.Equal(t, domain.CurrencyIDR, saved.Currency)
			assert.Equal(t, debt.ID, saved.DebtID)
		})
	}
}

func TestDebtService_Update(t *testing.T) {
	t.Parallel()

	amount := func(n int64) *int64 { return &n }

	cases := []struct {
		name      string
		payments  int
		input     func(f *debtFixture) domain.UpdateDebtInput
		wantCode  string
		wantField string
	}{
		{
			name:  "raising the amount is fine",
			input: func(*debtFixture) domain.UpdateDebtInput { return domain.UpdateDebtInput{Amount: amount(3_000_000)} },
		},
		{
			name:     "not below what is already paid",
			input:    func(*debtFixture) domain.UpdateDebtInput { return domain.UpdateDebtInput{Amount: amount(499_999)} },
			wantCode: domain.CodeDebtAmountBelowPaid, wantField: "amount",
		},
		{
			name:     "a debt with payments keeps its currency",
			payments: 1,
			input: func(f *debtFixture) domain.UpdateDebtInput {
				return domain.UpdateDebtInput{WalletID: &f.dollars.ID}
			},
			wantCode: domain.CodeDebtCurrencyLocked, wantField: "wallet_id",
		},
		{
			name: "one without payments may change currency",
			input: func(f *debtFixture) domain.UpdateDebtInput {
				return domain.UpdateDebtInput{WalletID: &f.dollars.ID, Amount: amount(600_000)}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newDebtFixture()
			debt := &domain.Debt{
				ID: uuid.New(), UserID: f.userID, Direction: domain.DebtReceivable, Counterparty: "Sari",
				WalletID: f.bca.ID, Amount: 2_000_000, Paid: 500_000, PaymentCount: tc.payments,
				Currency: domain.CurrencyIDR, OccurredAt: time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC),
			}
			f.debts.On("Lock", mock.Anything, debt.ID, f.userID).Return(nil)
			f.debts.On("GetByID", mock.Anything, debt.ID, f.userID).Return(debt, nil)
			f.debts.On("Update", mock.Anything, mock.Anything).Return(nil)

			_, err := f.svc.Update(context.Background(), f.userID, debt.ID, tc.input(f))

			if tc.wantCode != "" {
				assertDomainError(t, err, tc.wantCode, tc.wantField)
				f.debts.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			f.debts.AssertCalled(t, "Update", mock.Anything, mock.Anything)
		})
	}
}
