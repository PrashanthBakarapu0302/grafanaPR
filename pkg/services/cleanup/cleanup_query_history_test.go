package cleanup

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/grafana/grafana/pkg/infra/log"
	"github.com/grafana/grafana/pkg/infra/tracing"
	"github.com/grafana/grafana/pkg/services/queryhistory"
	"github.com/grafana/grafana/pkg/services/user"
	"github.com/grafana/grafana/pkg/setting"
)

// fakeQueryHistoryService records the cleanup calls. Only the two methods used by
// deleteStaleQueryHistory are implemented; the rest comes from the embedded interface.
type fakeQueryHistoryService struct {
	queryhistory.Service

	deleteCalls []int64
	deleteErr   error
	limitCalls  []limitCall
	limitErr    error
}

type limitCall struct {
	limit   int
	starred bool
}

func (f *fakeQueryHistoryService) DeleteStaleQueriesInQueryHistory(_ context.Context, olderThan int64) (int, error) {
	f.deleteCalls = append(f.deleteCalls, olderThan)
	return 0, f.deleteErr
}

func (f *fakeQueryHistoryService) EnforceRowLimitInQueryHistory(_ context.Context, limit int, starred bool) (int, error) {
	f.limitCalls = append(f.limitCalls, limitCall{limit: limit, starred: starred})
	return 0, f.limitErr
}

func newQueryHistoryCleanupService(cfg *setting.Cfg, qh queryhistory.Service) *CleanUpService {
	return &CleanUpService{
		Cfg:                 cfg,
		log:                 log.New("cleanup"),
		QueryHistoryService: qh,
		tracer:              tracing.NewNoopTracerService(),
	}
}

var _ = user.SignedInUser{}

func TestDeleteStaleQueryHistory_Defaults(t *testing.T) {
	// Defaults must reproduce the previous hard-coded behaviour: 14 days, 200000 and 150000 rows.
	cfg, err := setting.NewCfgFromINIFile(loadDefaultsINI(t))
	require.NoError(t, err)
	require.Equal(t, 14, cfg.QueryHistoryRetentionDays)
	require.Equal(t, 200000, cfg.QueryHistoryMaxRows)
	require.Equal(t, 150000, cfg.QueryHistoryMaxStarredRows)
}

func TestDeleteStaleQueryHistory_RetentionCutoff(t *testing.T) {
	fake := &fakeQueryHistoryService{}
	cfg := &setting.Cfg{QueryHistoryRetentionDays: 7}
	svc := newQueryHistoryCleanupService(cfg, fake)

	before := time.Now().Add(-7 * 24 * time.Hour).Unix()
	svc.deleteStaleQueryHistory(context.Background())
	after := time.Now().Add(-7 * 24 * time.Hour).Unix()

	require.Len(t, fake.deleteCalls, 1)
	// The cutoff must be now-7d, measured between the two timestamps around the call.
	require.GreaterOrEqual(t, fake.deleteCalls[0], before)
	require.LessOrEqual(t, fake.deleteCalls[0], after)
}

func TestDeleteStaleQueryHistory_ZeroRetentionKeepsForever(t *testing.T) {
	fake := &fakeQueryHistoryService{}
	svc := newQueryHistoryCleanupService(&setting.Cfg{QueryHistoryRetentionDays: 0}, fake)

	svc.deleteStaleQueryHistory(context.Background())

	require.Empty(t, fake.deleteCalls)
}

func TestDeleteStaleQueryHistory_RowLimits(t *testing.T) {
	t.Run("both limits enforced with configured values", func(t *testing.T) {
		fake := &fakeQueryHistoryService{}
		svc := newQueryHistoryCleanupService(&setting.Cfg{QueryHistoryMaxRows: 5000, QueryHistoryMaxStarredRows: 1000}, fake)

		svc.deleteStaleQueryHistory(context.Background())

		require.Equal(t, []limitCall{{limit: 5000, starred: false}, {limit: 1000, starred: true}}, fake.limitCalls)
	})

	t.Run("max_rows zero skips query_history", func(t *testing.T) {
		fake := &fakeQueryHistoryService{}
		svc := newQueryHistoryCleanupService(&setting.Cfg{QueryHistoryMaxRows: 0, QueryHistoryMaxStarredRows: 1000}, fake)

		svc.deleteStaleQueryHistory(context.Background())

		require.Equal(t, []limitCall{{limit: 1000, starred: true}}, fake.limitCalls)
	})

	t.Run("max_starred_rows zero skips query_history_star", func(t *testing.T) {
		fake := &fakeQueryHistoryService{}
		svc := newQueryHistoryCleanupService(&setting.Cfg{QueryHistoryMaxRows: 5000, QueryHistoryMaxStarredRows: 0}, fake)

		svc.deleteStaleQueryHistory(context.Background())

		require.Equal(t, []limitCall{{limit: 5000, starred: false}}, fake.limitCalls)
	})
}

func TestDeleteStaleQueryHistory_ErrorsDoNotStopOtherSteps(t *testing.T) {
	fake := &fakeQueryHistoryService{deleteErr: errors.New("db down"), limitErr: errors.New("db down")}
	svc := newQueryHistoryCleanupService(&setting.Cfg{
		QueryHistoryRetentionDays:  14,
		QueryHistoryMaxRows:        200000,
		QueryHistoryMaxStarredRows: 150000,
	}, fake)

	svc.deleteStaleQueryHistory(context.Background())

	require.Len(t, fake.deleteCalls, 1)
	require.Len(t, fake.limitCalls, 2)
}

func TestClean_QueryHistoryJobGatedByEnabled(t *testing.T) {
	jobNames := func(t *testing.T, enabled bool) []string {
		t.Helper()
		cfg := &setting.Cfg{QueryHistoryEnabled: enabled}
		svc := newQueryHistoryCleanupService(cfg, &fakeQueryHistoryService{})
		return svc.cleanupJobNames(context.Background())
	}

	require.Contains(t, jobNames(t, true), "delete stale query history")
	require.NotContains(t, jobNames(t, false), "delete stale query history")
}
