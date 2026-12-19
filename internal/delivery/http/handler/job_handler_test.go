package handler_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/handler"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

type recordDueStub struct {
	domain.RecurringService
	err   error
	calls int
}

func (s *recordDueStub) RecordDue(context.Context, time.Time) (int, error) {
	s.calls++
	return 2, s.err
}

func TestJobHandler_RecordRecurring(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, secret, header string
		err                  error
		wantStatus           int
		wantCalls            int
	}{
		{"the right secret runs the job", "s3cret", "Bearer s3cret", nil, http.StatusOK, 1},
		{"a wrong secret is refused", "s3cret", "Bearer nope", nil, http.StatusUnauthorized, 0},
		{"no header is refused", "s3cret", "", nil, http.StatusUnauthorized, 0},
		{"an unset secret keeps it closed", "", "Bearer ", nil, http.StatusUnauthorized, 0},
		{"a failed round is reported", "s3cret", "Bearer s3cret", errors.New("db down"), http.StatusInternalServerError, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc := &recordDueStub{err: tt.err}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/jobs/recurring", nil)
			req.Header.Set("Authorization", tt.header)
			setup(http.MethodGet, "/jobs/recurring", handler.NewJobHandler(svc, tt.secret).RecordRecurring).ServeHTTP(rec, req)

			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, tt.wantCalls, svc.calls)
		})
	}
}
