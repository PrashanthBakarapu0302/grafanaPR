package database

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grafana/grafana/pkg/infra/db"
	"github.com/grafana/grafana/pkg/services/dashboardsnapshots"
	"github.com/grafana/grafana/pkg/services/org"
	"github.com/grafana/grafana/pkg/services/user"
	"github.com/grafana/grafana/pkg/util/testutil"
)

type searchSnapshotFixture struct {
	Key     string
	Name    string
	UserID  int64
	OrgID   int64
	Created time.Time
	Expires time.Time
}

// insertSearchSnapshots writes snapshots with explicit name, owner, created and expires values,
// so the sort and visibility tests do not depend on insert timing.
func insertSearchSnapshots(t *testing.T, dashStore *DashboardSnapshotStore, fixtures []searchSnapshotFixture) {
	t.Helper()
	err := dashStore.store.WithDbSession(t.Context(), func(sess *db.Session) error {
		for _, f := range fixtures {
			_, err := sess.Exec(
				"INSERT INTO dashboard_snapshot (name, key, delete_key, org_id, user_id, external, external_url, external_delete_url, expires, created, updated, dashboard, dashboard_encrypted) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
				f.Name, f.Key, "del-"+f.Key, f.OrgID, f.UserID, false, "", "", f.Expires, f.Created, f.Created, "{}", []byte{},
			)
			if err != nil {
				return err
			}
		}
		return nil
	})
	require.NoError(t, err)
}

func searchKeys(list dashboardsnapshots.DashboardSnapshotsList) []string {
	keys := make([]string, 0, len(list))
	for _, s := range list {
		keys = append(keys, s.Key)
	}
	return keys
}

func TestIntegrationSearchDashboardSnapshotsSortAndPage(t *testing.T) {
	testutil.SkipIntegrationTestInShortMode(t)

	sqlstore := db.InitTestDB(t) //nolint:staticcheck // legacy shared-DB test setup; migrate to NewTestStore
	dashStore := NewStore(sqlstore)

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	insertSearchSnapshots(t, dashStore, []searchSnapshotFixture{
		{Key: "k1", Name: "charlie", UserID: 1000, OrgID: 1, Created: base.Add(1 * time.Hour), Expires: base.Add(40 * time.Hour)},
		{Key: "k2", Name: "alpha", UserID: 1000, OrgID: 1, Created: base.Add(3 * time.Hour), Expires: base.Add(10 * time.Hour)},
		{Key: "k3", Name: "bravo", UserID: 1000, OrgID: 1, Created: base.Add(2 * time.Hour), Expires: base.Add(30 * time.Hour)},
		{Key: "k4", Name: "delta", UserID: 1000, OrgID: 1, Created: base.Add(4 * time.Hour), Expires: base.Add(20 * time.Hour)},
		// Same name as k5 so name sorts need the id tiebreaker to stay deterministic.
		{Key: "k5", Name: "alpha", UserID: 1000, OrgID: 1, Created: base.Add(5 * time.Hour), Expires: base.Add(50 * time.Hour)},
	})

	admin := &user.SignedInUser{OrgRole: org.RoleAdmin, UserID: 1000, OrgID: 1}

	tests := []struct {
		name     string
		sort     string
		expected []string
	}{
		{name: "default is id ascending", sort: "", expected: []string{"k1", "k2", "k3", "k4", "k5"}},
		{name: "created-desc", sort: dashboardsnapshots.SnapshotSortCreatedDesc, expected: []string{"k5", "k4", "k2", "k3", "k1"}},
		{name: "created-asc", sort: dashboardsnapshots.SnapshotSortCreatedAsc, expected: []string{"k1", "k3", "k2", "k4", "k5"}},
		{name: "name-asc breaks ties by id", sort: dashboardsnapshots.SnapshotSortNameAsc, expected: []string{"k2", "k5", "k3", "k1", "k4"}},
		{name: "name-desc breaks ties by id", sort: dashboardsnapshots.SnapshotSortNameDesc, expected: []string{"k4", "k1", "k3", "k5", "k2"}},
		{name: "expires-asc", sort: dashboardsnapshots.SnapshotSortExpiresAsc, expected: []string{"k2", "k4", "k3", "k1", "k5"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query := dashboardsnapshots.GetDashboardSnapshotsQuery{OrgID: 1, SignedInUser: admin, Sort: tt.sort}
			result, err := dashStore.SearchDashboardSnapshots(t.Context(), &query)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, searchKeys(result))
			assert.Equal(t, int64(5), query.Total)
		})
	}

	t.Run("rejects an unknown sort", func(t *testing.T) {
		query := dashboardsnapshots.GetDashboardSnapshotsQuery{OrgID: 1, SignedInUser: admin, Sort: "bogus"}
		_, err := dashStore.SearchDashboardSnapshots(t.Context(), &query)
		require.ErrorIs(t, err, dashboardsnapshots.ErrInvalidSort)
	})

	t.Run("pages through the full list in order without repeats", func(t *testing.T) {
		var seen []string
		for page := 1; page <= 3; page++ {
			query := dashboardsnapshots.GetDashboardSnapshotsQuery{
				OrgID: 1, SignedInUser: admin, Limit: 2, Page: page,
				Sort: dashboardsnapshots.SnapshotSortCreatedDesc,
			}
			result, err := dashStore.SearchDashboardSnapshots(t.Context(), &query)
			require.NoError(t, err)
			assert.Equal(t, int64(5), query.Total, "total must not depend on the page")
			seen = append(seen, searchKeys(result)...)
		}
		assert.Equal(t, []string{"k5", "k4", "k2", "k3", "k1"}, seen)
	})

	t.Run("a page past the end returns an empty list and still reports the total", func(t *testing.T) {
		query := dashboardsnapshots.GetDashboardSnapshotsQuery{OrgID: 1, SignedInUser: admin, Limit: 2, Page: 10}
		result, err := dashStore.SearchDashboardSnapshots(t.Context(), &query)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Empty(t, result)
		assert.Equal(t, int64(5), query.Total)
	})

	t.Run("page below 1 is treated as the first page", func(t *testing.T) {
		query := dashboardsnapshots.GetDashboardSnapshotsQuery{OrgID: 1, SignedInUser: admin, Limit: 2, Page: 0}
		result, err := dashStore.SearchDashboardSnapshots(t.Context(), &query)
		require.NoError(t, err)
		assert.Equal(t, []string{"k1", "k2"}, searchKeys(result))
	})
}

func TestIntegrationSearchDashboardSnapshotsVisibilityAndQuery(t *testing.T) {
	testutil.SkipIntegrationTestInShortMode(t)

	sqlstore := db.InitTestDB(t) //nolint:staticcheck // legacy shared-DB test setup; migrate to NewTestStore
	dashStore := NewStore(sqlstore)

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	future := base.Add(100 * 24 * time.Hour)
	insertSearchSnapshots(t, dashStore, []searchSnapshotFixture{
		{Key: "mine-1", Name: "Sales dashboard", UserID: 1000, OrgID: 1, Created: base, Expires: future},
		{Key: "mine-2", Name: "Ops overview", UserID: 1000, OrgID: 1, Created: base, Expires: future},
		{Key: "theirs", Name: "Sales review", UserID: 2000, OrgID: 1, Created: base, Expires: future},
		{Key: "other-org", Name: "Sales other org", UserID: 2000, OrgID: 2, Created: base, Expires: future},
	})

	t.Run("an admin sees every snapshot in their org, not other orgs", func(t *testing.T) {
		query := dashboardsnapshots.GetDashboardSnapshotsQuery{
			OrgID: 1, SignedInUser: &user.SignedInUser{OrgRole: org.RoleAdmin, UserID: 1000, OrgID: 1},
		}
		result, err := dashStore.SearchDashboardSnapshots(t.Context(), &query)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"mine-1", "mine-2", "theirs"}, searchKeys(result))
		assert.Equal(t, int64(3), query.Total)
	})

	t.Run("a non-admin sees only their own snapshots and the total matches", func(t *testing.T) {
		query := dashboardsnapshots.GetDashboardSnapshotsQuery{
			OrgID: 1, SignedInUser: &user.SignedInUser{OrgRole: org.RoleEditor, UserID: 1000, OrgID: 1},
		}
		result, err := dashStore.SearchDashboardSnapshots(t.Context(), &query)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"mine-1", "mine-2"}, searchKeys(result))
		assert.Equal(t, int64(2), query.Total)
	})

	t.Run("the total counts only visible snapshots that match the query", func(t *testing.T) {
		query := dashboardsnapshots.GetDashboardSnapshotsQuery{
			OrgID: 1, SignedInUser: &user.SignedInUser{OrgRole: org.RoleEditor, UserID: 1000, OrgID: 1},
			Name: "%sales%", Limit: 1, Page: 1,
		}
		result, err := dashStore.SearchDashboardSnapshots(t.Context(), &query)
		require.NoError(t, err)
		assert.Equal(t, []string{"mine-1"}, searchKeys(result))
		assert.Equal(t, int64(1), query.Total, "a snapshot owned by another user must not be counted")
	})

	t.Run("the query filter applies to both the page and the total", func(t *testing.T) {
		query := dashboardsnapshots.GetDashboardSnapshotsQuery{
			OrgID: 1, SignedInUser: &user.SignedInUser{OrgRole: org.RoleAdmin, UserID: 1000, OrgID: 1},
			Name: "%sales%",
		}
		result, err := dashStore.SearchDashboardSnapshots(t.Context(), &query)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"mine-1", "theirs"}, searchKeys(result))
		assert.Equal(t, int64(2), query.Total)
	})

	t.Run("an anonymous caller sees nothing and the total is zero", func(t *testing.T) {
		query := dashboardsnapshots.GetDashboardSnapshotsQuery{
			OrgID: 1, SignedInUser: &user.SignedInUser{OrgRole: org.RoleEditor, IsAnonymous: true, UserID: 0},
		}
		result, err := dashStore.SearchDashboardSnapshots(t.Context(), &query)
		require.NoError(t, err)
		assert.Empty(t, result)
		assert.Equal(t, int64(0), query.Total)
	})
}
