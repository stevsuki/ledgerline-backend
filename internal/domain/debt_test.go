package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

func TestDebt_Status(t *testing.T) {
	t.Parallel()

	today := time.Date(2026, time.December, 18, 15, 0, 0, 0, time.UTC)
	date := func(y int, m time.Month, d int) *time.Time {
		day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		return &day
	}

	cases := []struct {
		name     string
		debt     domain.Debt
		want     domain.DebtStatus
		wantLeft *int
	}{
		{
			name: "paid off is settled, even past its date",
			debt: domain.Debt{Amount: 100, Paid: 100, DueDate: date(2026, time.December, 1)},
			want: domain.DebtSettled, wantLeft: ptr(-17),
		},
		{
			name: "no date and something left is open",
			debt: domain.Debt{Amount: 100, Paid: 40},
			want: domain.DebtOpen,
		},
		{
			name: "past its date is overdue",
			debt: domain.Debt{Amount: 100, DueDate: date(2026, time.December, 17)},
			want: domain.DebtOverdue, wantLeft: ptr(-1),
		},
		{
			name: "due today is due soon, not overdue",
			debt: domain.Debt{Amount: 100, DueDate: date(2026, time.December, 18)},
			want: domain.DebtDueSoon, wantLeft: ptr(0),
		},
		{
			name: "a week out is still due soon",
			debt: domain.Debt{Amount: 100, DueDate: date(2026, time.December, 25)},
			want: domain.DebtDueSoon, wantLeft: ptr(7),
		},
		{
			name: "eight days out is open",
			debt: domain.Debt{Amount: 100, DueDate: date(2026, time.December, 26)},
			want: domain.DebtOpen, wantLeft: ptr(8),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, tc.debt.Status(today))
			assert.Equal(t, tc.wantLeft, tc.debt.DaysLeft(today))
		})
	}
}

func TestDebt_Figures(t *testing.T) {
	t.Parallel()

	debt := domain.Debt{Direction: domain.DebtPayable, Amount: 3, Paid: 2}
	assert.Equal(t, int64(1), debt.Outstanding())
	assert.Equal(t, 66, debt.Percent(), "floored, so one short never reads 100")
	assert.Equal(t, int64(-1), debt.Signed(debt.Outstanding()))

	debt.Direction = domain.DebtReceivable
	assert.Equal(t, int64(1), debt.Signed(debt.Outstanding()))
}

func ptr[T any](v T) *T { return &v }
