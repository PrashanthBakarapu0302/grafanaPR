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

func TestDeleteStaleQueryHistory_Defaults(t *testing.T) {
	// Loads the shipped conf/defaults.ini. The defaults must reproduce the previous
	// hard-coded behaviour: 14 days, 200000 rows and 150000 starred rows.
	cfg := setting.NewCfg()
	require.NoError(t, cfg.Load(setting.CommandLineArgs{HomePath: "../../../"}))
	require.Equal(t, 14, cfg.QueryHistoryRetentionDays)
	require.Equal(t, 200000, cfg.QueryHistoryMaxRows)
	require.Equal(t, 150000, cfg.QueryHistoryMaxStarredRows)

	fake := &fakeQueryHistoryService{}
	svc := newQueryHistoryCleanupService(cfg, fake)
	before := time.Now().Add(-14 * 24 * time.Hour).Unix()
	svc.deleteStaleQueryHistory(context.Background())
	after := time.Now().Add(-14 * 24 * time.Hour).Unix()

	require.Len(t, fake.deleteCalls, 1)
	require.GreaterOrEqual(t, fake.deleteCalls[0], before)
	require.LessOrEqual(t, fake.deleteCalls[0], after)
	require.Equal(t, []limitCall{{limit: 200000, starred: false}, {limit: 150000, starred: true}}, fake.limitCalls)
}

func TestDeleteStaleQueryHistory_RetentionCutoff(t *testing.T) {
	fake := &fakeQueryHistoryService{}
	cfg := &setting.Cfg{QueryHistoryRetentionDays: 7}
	svc := newQueryHistoryCleanupService(cfg, fake)

	// The cutoff must be now-7d, measured between two timestamps taken around the call.
	before := time.Now().Add(-7 * 24 * time.Hour).Unix()
	svc.deleteStaleQueryHistory(context.Background())
	after := time.Now().Add(-7 * 24 * time.Hour).Unix()

	require.Len(t, fake.deleteCalls, 1)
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

func TestCleanUpJobs_QueryHistoryGatedByEnabled(t *testing.T) {
	jobNames := func(enabled bool) []string {
		svc := newQueryHistoryCleanupService(&setting.Cfg{QueryHistoryEnabled: enabled}, &fakeQueryHistoryService{})
		var names []string
		for _, j := range svc.cleanUpJobs() {
			names = append(names, j.name)
		}
		return names
	}

	require.Contains(t, jobNames(true), "delete stale query history")
	require.NotContains(t, jobNames(false), "delete stale query history")
}
