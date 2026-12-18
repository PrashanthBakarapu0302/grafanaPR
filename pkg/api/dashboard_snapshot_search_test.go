package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/grafana/grafana/pkg/infra/log"
	contextmodel "github.com/grafana/grafana/pkg/services/contexthandler/model"
	"github.com/grafana/grafana/pkg/services/dashboardsnapshots"
	"github.com/grafana/grafana/pkg/services/featuremgmt"
	"github.com/grafana/grafana/pkg/services/user"
	"github.com/grafana/grafana/pkg/web"
)

// legacySnapshotSearchContext builds a request for the legacy list (snapshots flag off).
func legacySnapshotSearchContext(t *testing.T, path string) (*HTTPServer, *contextmodel.ReqContext) {
	t.Helper()
	featuremgmt.WithEnabledFlags(t)
	req := httptest.NewRequest(http.MethodGet, path, nil)
	ctx := &contextmodel.ReqContext{
		Context:      &web.Context{Req: req, Resp: web.NewResponseWriter(req.Method, httptest.NewRecorder())},
		SignedInUser: &user.SignedInUser{UserID: 1, OrgID: 1},
		IsSignedIn:   true,
		Logger:       log.New("snapshot-search-test"),
	}
	hs := buildHttpServer(dashboardsnapshots.NewMockService(t), true)
	return hs, ctx
}

func TestSearchDashboardSnapshotsLegacyValidation(t *testing.T) {
	tests := []struct {
		name string
		path string
	}{
		{name: "page zero", path: "/api/dashboard/snapshots?page=0"},
		{name: "page negative", path: "/api/dashboard/snapshots?page=-2"},
		{name: "page not a number", path: "/api/dashboard/snapshots?page=abc"},
		{name: "unknown sort", path: "/api/dashboard/snapshots?sort=random"},
		{name: "sort is case sensitive", path: "/api/dashboard/snapshots?sort=Created-Desc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// No service expectations: a rejected request must not reach the store.
			hs, c := legacySnapshotSearchContext(t, tt.path)
			result := hs.SearchDashboardSnapshots(c)
			require.Equal(t, http.StatusBadRequest, result.Status(), string(result.Body()))
		})
	}
}

func TestSearchDashboardSnapshotsLegacyForwardsParamsAndSetsTotal(t *testing.T) {
	hs, c := legacySnapshotSearchContext(t, "/api/dashboard/snapshots?query=sales%25&limit=20&page=3&sort=name-desc")

	svc := dashboardsnapshots.NewMockService(t)
	hs.dashboardsnapshotsService = svc
	svc.On("SearchDashboardSnapshots", mock.Anything, mock.MatchedBy(func(q *dashboardsnapshots.GetDashboardSnapshotsQuery) bool {
		return q.Name == "sales%" && q.Limit == 20 && q.Page == 3 && q.Sort == dashboardsnapshots.SnapshotSortNameDesc && q.OrgID == 1
	})).Run(func(args mock.Arguments) {
		q := args.Get(1).(*dashboardsnapshots.GetDashboardSnapshotsQuery)
		q.Total = 42
	}).Return(dashboardsnapshots.DashboardSnapshotsList{}, nil).Once()

	result := hs.SearchDashboardSnapshots(c)
	require.Equal(t, http.StatusOK, result.Status(), string(result.Body()))
	svc.AssertExpectations(t)

	assert.Equal(t, "42", c.Resp.Header().Get("X-Total-Count"))
}

func TestSearchDashboardSnapshotsLegacyDefaults(t *testing.T) {
	hs, c := legacySnapshotSearchContext(t, "/api/dashboard/snapshots")

	svc := dashboardsnapshots.NewMockService(t)
	hs.dashboardsnapshotsService = svc
	svc.On("SearchDashboardSnapshots", mock.Anything, mock.MatchedBy(func(q *dashboardsnapshots.GetDashboardSnapshotsQuery) bool {
		return q.Limit == 1000 && q.Page == 1 && q.Sort == dashboardsnapshots.SnapshotSortDefault && q.Name == ""
	})).Return(dashboardsnapshots.DashboardSnapshotsList{}, nil).Once()

	result := hs.SearchDashboardSnapshots(c)
	require.Equal(t, http.StatusOK, result.Status(), string(result.Body()))
	svc.AssertExpectations(t)
}

func TestSearchDashboardSnapshotsLegacyPageAfterEndReturnsEmptyList(t *testing.T) {
	hs, c := legacySnapshotSearchContext(t, "/api/dashboard/snapshots?page=99&limit=10")

	svc := dashboardsnapshots.NewMockService(t)
	hs.dashboardsnapshotsService = svc
	svc.On("SearchDashboardSnapshots", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		q := args.Get(1).(*dashboardsnapshots.GetDashboardSnapshotsQuery)
		q.Total = 7
	}).Return(dashboardsnapshots.DashboardSnapshotsList{}, nil).Once()

	result := hs.SearchDashboardSnapshots(c)
	require.Equal(t, http.StatusOK, result.Status())
	assert.JSONEq(t, "[]", string(result.Body()))
	assert.Equal(t, "7", c.Resp.Header().Get("X-Total-Count"))
}
