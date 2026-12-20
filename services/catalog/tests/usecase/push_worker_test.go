package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/tests/testutil"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/usecase"
)

type pushQueueStub struct {
	job                domain.PushJob
	delivered          bool
	cancelled          bool
	invalid            bool
	next               time.Time
	finished           bool
	refreshError       error
	refreshUnavailable bool
}

func (s *pushQueueStub) PendingPushRetries(context.Context, time.Time) (int64, error) {
	return 0, nil
}

func (s *pushQueueStub) ClaimPushJob(context.Context, time.Time) (domain.PushJob, bool, error) {
	return s.job, true, nil
}

func (s *pushQueueStub) RefreshPushJob(_ context.Context, job domain.PushJob, _ time.Time) (domain.PushJob, bool, error) {
	return job, !s.refreshUnavailable, s.refreshError
}

func TestPushWorkerSkipsInvalidatedOrUnreadableJob(t *testing.T) {
	for _, readError := range []error{nil, errors.New("refresh failed")} {
		queue := &pushQueueStub{
			job:                domain.PushJob{ValidUntil: time.Now().Add(time.Hour)},
			refreshUnavailable: true,
			refreshError:       readError,
		}
		sender := &pushSenderStub{}

		processed, err := usecase.NewPushWorker(queue, sender, testutil.DiscardLogger()).ProcessOne(t.Context())
		require.True(t, processed)
		require.ErrorIs(t, err, readError)
		require.False(t, sender.called)
		require.Equal(t, readError == nil, queue.finished)
	}
}

func (s *pushQueueStub) FinishPushJob(_ context.Context, _ domain.PushJob, _ int, delivered, cancelled, invalid bool, _ time.Time, next time.Time) error {
	s.delivered = delivered
	s.cancelled = cancelled
	s.invalid = invalid
	s.next = next
	s.finished = true

	return nil
}

type pushSenderStub struct {
	status     int
	retryAfter time.Duration
	err        error
	called     bool
	ttl        int
}

type pushMetricsStub struct {
	system    string
	operation string
	outcome   string
	duration  time.Duration
}

func (s *pushMetricsStub) ObserveExternal(system, operation, outcome string, duration time.Duration) {
	s.system = system
	s.operation = operation
	s.outcome = outcome
	s.duration = duration
}

func TestPushWorkerRecordsAcceptedOperation(t *testing.T) {
	queue := &pushQueueStub{job: domain.PushJob{ValidUntil: time.Now().Add(time.Hour)}}
	sender := &pushSenderStub{status: 201}
	metrics := &pushMetricsStub{}

	processed, err := usecase.NewPushWorker(queue, sender, testutil.DiscardLogger(), metrics).ProcessOne(t.Context())
	require.NoError(t, err)
	require.True(t, processed)
	require.Equal(t, "web_push", metrics.system)
	require.Equal(t, "send", metrics.operation)
	require.Equal(t, "accepted", metrics.outcome)
	require.GreaterOrEqual(t, metrics.duration, time.Duration(0))
}

func (s *pushSenderStub) Send(_ context.Context, _ domain.PushJob, ttl int) (int, time.Duration, error) {
	s.called = true
	s.ttl = ttl

	return s.status, s.retryAfter, s.err
}

func TestPushWorkerResponsePolicy(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		err        error
		attempts   int
		retryAfter time.Duration
		delivered  bool
		cancelled  bool
		invalid    bool
	}{
		{name: "accepted", status: 201, delivered: true},
		{name: "gone", status: 410, cancelled: true, invalid: true},
		{name: "not found", status: 404, cancelled: true, invalid: true},
		{name: "bad request", status: 400, cancelled: true},
		{name: "forbidden", status: 403, cancelled: true},
		{name: "rate limit", status: 429, retryAfter: 5 * time.Minute},
		{name: "provider error", status: 503},
		{name: "network error", err: errors.New("offline")},
		{name: "attempt limit", status: 503, attempts: 8, cancelled: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			queue := &pushQueueStub{job: domain.PushJob{ID: 1, Attempts: tc.attempts, ValidUntil: now.Add(24 * time.Hour)}}
			sender := &pushSenderStub{status: tc.status, err: tc.err, retryAfter: tc.retryAfter}

			processed, err := usecase.NewPushWorker(queue, sender, testutil.DiscardLogger()).ProcessOne(t.Context())
			require.NoError(t, err)
			require.True(t, processed)
			require.True(t, queue.finished)
			require.Equal(t, tc.delivered, queue.delivered)
			require.Equal(t, tc.cancelled, queue.cancelled)
			require.Equal(t, tc.invalid, queue.invalid)
			require.Equal(t, 36000, sender.ttl)

			if tc.retryAfter > 0 {
				require.False(t, queue.next.Before(now.Add(tc.retryAfter)))
			}
		})
	}
}

func TestPushWorkerDoesNotSendExpiredJob(t *testing.T) {
	queue := &pushQueueStub{job: domain.PushJob{ValidUntil: time.Now().Add(-time.Second)}}
	sender := &pushSenderStub{}

	processed, err := usecase.NewPushWorker(queue, sender, testutil.DiscardLogger()).ProcessOne(t.Context())
	require.NoError(t, err)
	require.True(t, processed)
	require.False(t, sender.called)
	require.True(t, queue.cancelled)
}
