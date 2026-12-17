package queryhistory

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/grafana/grafana/pkg/components/simplejson"
	"github.com/grafana/grafana/pkg/infra/db"
	"github.com/grafana/grafana/pkg/util/testutil"
	"github.com/grafana/grafana/pkg/web"
)

func TestIntegrationStatsQueryHistory(t *testing.T) {
	testutil.SkipIntegrationTestInShortMode(t)

	testScenario(t, "When history is empty, stats should return zeros and an empty array", false, false,
		func(t *testing.T, sc scenarioContext) {
			resp := sc.service.statsHandler(sc.reqContext)
			require.Equal(t, 200, resp.Status())

			var body map[string]map[string]any
			require.NoError(t, json.Unmarshal(resp.Body(), &body))
			result := body["result"]
			require.Equal(t, float64(0), result["total"])
			require.Equal(t, float64(0), result["starred"])
			require.Equal(t, float64(0), result["oldestCreatedAt"])
			require.Equal(t, float64(0), result["newestCreatedAt"])
			require.NotNil(t, result["byDatasource"])
			require.Empty(t, result["byDatasource"])
		})

	testScenarioWithMultipleQueriesInQueryHistory(t, "When history has entries, stats should count total, starred and time bounds",
		func(t *testing.T, sc scenarioContext) {
			resp := sc.service.statsHandler(sc.reqContext)
			require.Equal(t, 200, resp.Status())

			var response QueryHistoryStatsResponse
			require.NoError(t, json.Unmarshal(resp.Body(), &response))
			require.Equal(t, int64(3), response.Result.Total)
			require.Equal(t, int64(2), response.Result.Starred)
			require.Less(t, response.Result.OldestCreatedAt, response.Result.NewestCreatedAt)
		})

	testScenarioWithMixedQueriesInQueryHistory(t, "When entries span data sources, byDatasource should be sorted by count desc then uid asc",
		func(t *testing.T, sc scenarioContext) {
			resp := sc.service.statsHandler(sc.reqContext)
			var response QueryHistoryStatsResponse
			require.NoError(t, json.Unmarshal(resp.Body(), &response))
			require.Equal(t, int64(2), response.Result.Total)
			require.Len(t, response.Result.ByDatasource, 2)
			require.Equal(t, testDsUID2, response.Result.ByDatasource[0].DatasourceUID)
			require.Equal(t, int64(2), response.Result.ByDatasource[0].Count)
			require.Equal(t, testDsUID1, response.Result.ByDatasource[1].DatasourceUID)
			require.Equal(t, int64(1), response.Result.ByDatasource[1].Count)
		})

	testScenarioWithQueryInQueryHistory(t, "When from and to are given, stats should only count entries inside the range",
		func(t *testing.T, sc scenarioContext) {
			now := sc.service.now()
			// entry created now; a range that ends in the past must not count it. Numeric times are epoch milliseconds.
			sc.reqContext.Req.Form.Add("from", strconv.FormatInt(now.Add(-time.Hour).UnixMilli(), 10))
			sc.reqContext.Req.Form.Add("to", strconv.FormatInt(now.Add(-30*time.Minute).UnixMilli(), 10))
			resp := sc.service.statsHandler(sc.reqContext)
			require.Equal(t, 200, resp.Status())

			var response QueryHistoryStatsResponse
			require.NoError(t, json.Unmarshal(resp.Body(), &response))
			require.Equal(t, int64(0), response.Result.Total)
			require.Empty(t, response.Result.ByDatasource)
		})

	testScenarioWithQueryInQueryHistory(t, "When from and to use relative times, stats should accept them",
		func(t *testing.T, sc scenarioContext) {
			sc.reqContext.Req.Form.Add("from", "now-1h")
			sc.reqContext.Req.Form.Add("to", "now")
			resp := sc.service.statsHandler(sc.reqContext)
			require.Equal(t, 200, resp.Status())

			var response QueryHistoryStatsResponse
			require.NoError(t, json.Unmarshal(resp.Body(), &response))
			require.Equal(t, int64(1), response.Result.Total)
		})

	testScenario(t, "When another user has entries in the org, stats should not count them", false, false,
		func(t *testing.T, sc scenarioContext) {
			// Another user's entry in the same org
			_, err := sc.sqlStore.WithDbSession(t.Context(), func(dbSession *db.Session) error {
				return nil
			}), error(nil)
			require.NoError(t, err)
			insertRawQueryHistory(t, sc, testUserID+100, testOrgID, testDsUID1, "other-user-uid")

			resp := sc.service.statsHandler(sc.reqContext)
			var response QueryHistoryStatsResponse
			require.NoError(t, json.Unmarshal(resp.Body(), &response))
			require.Equal(t, int64(0), response.Result.Total)
		})

	testScenario(t, "When another org has entries for the same user, stats should not count them", false, false,
		func(t *testing.T, sc scenarioContext) {
			insertRawQueryHistory(t, sc, testUserID, testOrgID+1, testDsUID1, "other-org-uid")

			resp := sc.service.statsHandler(sc.reqContext)
			var response QueryHistoryStatsResponse
			require.NoError(t, json.Unmarshal(resp.Body(), &response))
			require.Equal(t, int64(0), response.Result.Total)
		})

	testScenarioWithMultipleQueriesInQueryHistory(t, "When another user stars an entry, starred should only count the caller's stars",
		func(t *testing.T, sc scenarioContext) {
			// Another user stars the first entry; the caller's starred count must not change
			err := sc.sqlStore.WithDbSession(t.Context(), func(dbSession *db.Session) error {
				_, err := dbSession.Insert(&QueryHistoryStar{UserID: testUserID + 100, QueryUID: sc.initialResult.Result.UID})
				return err
			})
			require.NoError(t, err)

			resp := sc.service.statsHandler(sc.reqContext)
			var response QueryHistoryStatsResponse
			require.NoError(t, json.Unmarshal(resp.Body(), &response))
			require.Equal(t, int64(2), response.Result.Starred)
		})

	testScenario(t, "When user is viewer and has no RBAC permissions, stats should return 401", true, false,
		func(t *testing.T, sc scenarioContext) {
			permissionsMiddlewareCallback := sc.service.permissionsMiddleware(sc.service.statsHandler, "Failed to get query history stats")
			resp := permissionsMiddlewareCallback(sc.reqContext)
			require.Equal(t, 401, resp.Status())
		})
}

func TestIntegrationBulkDeleteQueryHistory(t *testing.T) {
	testutil.SkipIntegrationTestInShortMode(t)

	testScenarioWithQueryInQueryHistory(t, "When no filter is given, bulk delete should return 400 and delete nothing",
		func(t *testing.T, sc scenarioContext) {
			sc.reqContext.Req.Body = mockRequestBody(BulkDeleteQueryHistoryCommand{})
			resp := sc.service.bulkDeleteHandler(sc.reqContext)
			require.Equal(t, 400, resp.Status())
			require.Equal(t, 1, countQueryHistory(t, sc))
		})

	testScenarioWithQueryInQueryHistory(t, "When olderThan is zero and nothing else is set, bulk delete should return 400",
		func(t *testing.T, sc scenarioContext) {
			sc.reqContext.Req.Body = mockRequestBody(BulkDeleteQueryHistoryCommand{OlderThan: 0, KeepStarred: true})
			resp := sc.service.bulkDeleteHandler(sc.reqContext)
			require.Equal(t, 400, resp.Status())
			require.Equal(t, 1, countQueryHistory(t, sc))
		})

	testScenarioWithQueryInQueryHistory(t, "When uids has more than 1000 items, bulk delete should return 400",
		func(t *testing.T, sc scenarioContext) {
			uids := make([]string, 1001)
			for i := range uids {
				uids[i] = "abc"
			}
			sc.reqContext.Req.Body = mockRequestBody(BulkDeleteQueryHistoryCommand{UIDs: uids})
			resp := sc.service.bulkDeleteHandler(sc.reqContext)
			require.Equal(t, 400, resp.Status())
			require.Equal(t, 1, countQueryHistory(t, sc))
		})

	testScenarioWithQueryInQueryHistory(t, "When a uid is not a valid short uid, bulk delete should return 400",
		func(t *testing.T, sc scenarioContext) {
			sc.reqContext.Req.Body = mockRequestBody(BulkDeleteQueryHistoryCommand{UIDs: []string{"not valid!"}})
			resp := sc.service.bulkDeleteHandler(sc.reqContext)
			require.Equal(t, 400, resp.Status())
		})

	testScenarioWithQueryInQueryHistory(t, "When a uid is an empty string, bulk delete should return 400",
		func(t *testing.T, sc scenarioContext) {
			sc.reqContext.Req.Body = mockRequestBody(BulkDeleteQueryHistoryCommand{UIDs: []string{""}})
			resp := sc.service.bulkDeleteHandler(sc.reqContext)
			require.Equal(t, 400, resp.Status())
			require.Equal(t, 1, countQueryHistory(t, sc))
		})

	testScenarioWithQueryInQueryHistory(t, "When the body is not valid JSON, bulk delete should return 400",
		func(t *testing.T, sc scenarioContext) {
			sc.reqContext.Req.Body = mockRequestBody("not an object")
			resp := sc.service.bulkDeleteHandler(sc.reqContext)
			require.Equal(t, 400, resp.Status())
		})

	testScenarioWithQueryInQueryHistory(t, "When uids match an entry, bulk delete should delete it and return the count",
		func(t *testing.T, sc scenarioContext) {
			sc.reqContext.Req.Body = mockRequestBody(BulkDeleteQueryHistoryCommand{UIDs: []string{sc.initialResult.Result.UID}})
			resp := sc.service.bulkDeleteHandler(sc.reqContext)
			require.Equal(t, 200, resp.Status())

			var response BulkDeleteQueryHistoryResponse
			require.NoError(t, json.Unmarshal(resp.Body(), &response))
			require.Equal(t, int64(1), response.Deleted)
			require.Equal(t, 0, countQueryHistory(t, sc))
		})

	testScenarioWithQueryInQueryHistory(t, "When an entry is deleted in bulk, its star and details rows are removed too",
		func(t *testing.T, sc scenarioContext) {
			uid := sc.initialResult.Result.UID
			sc.ctx.Req = web.SetURLParams(sc.ctx.Req, map[string]string{":uid": uid})
			sc.service.starHandler(sc.reqContext)

			sc.reqContext.Req.Body = mockRequestBody(BulkDeleteQueryHistoryCommand{UIDs: []string{uid}})
			resp := sc.service.bulkDeleteHandler(sc.reqContext)
			require.Equal(t, 200, resp.Status())

			err := sc.sqlStore.WithDbSession(t.Context(), func(dbSession *db.Session) error {
				starExists, err := dbSession.Table("query_history_star").Where("query_uid = ?", uid).Exist()
				require.NoError(t, err)
				require.False(t, starExists)

				detailsExists, err := dbSession.Table("query_history_details").Where("query_history_item_uid = ?", uid).Exist()
				require.NoError(t, err)
				require.False(t, detailsExists)
				return nil
			})
			require.NoError(t, err)
		})

	testScenarioWithMixedQueriesInQueryHistory(t, "When datasourceUids are given, bulk delete should match entries and details",
		func(t *testing.T, sc scenarioContext) {
			// The mixed entry references ds1 via details; the second references only ds2.
			sc.reqContext.Req.Body = mockRequestBody(BulkDeleteQueryHistoryCommand{DatasourceUIDs: []string{testDsUID1}})
			resp := sc.service.bulkDeleteHandler(sc.reqContext)
			require.Equal(t, 200, resp.Status())

			var response BulkDeleteQueryHistoryResponse
			require.NoError(t, json.Unmarshal(resp.Body(), &response))
			require.Equal(t, int64(1), response.Deleted)
			require.Equal(t, 1, countQueryHistory(t, sc))
		})

	testScenarioWithMultipleQueriesInQueryHistory(t, "When olderThan is given, bulk delete should delete only older entries",
		func(t *testing.T, sc scenarioContext) {
			// entries were created at start, start+1s and start+2s; olderThan start+1 deletes the first two
			olderThan := sc.service.now().Add(time.Second).Unix()
			sc.reqContext.Req.Body = mockRequestBody(BulkDeleteQueryHistoryCommand{OlderThan: olderThan})
			resp := sc.service.bulkDeleteHandler(sc.reqContext)
			require.Equal(t, 200, resp.Status())

			var response BulkDeleteQueryHistoryResponse
			require.NoError(t, json.Unmarshal(resp.Body(), &response))
			require.Equal(t, int64(2), response.Deleted)
			require.Equal(t, 1, countQueryHistory(t, sc))
		})

	testScenarioWithMultipleQueriesInQueryHistory(t, "When keepStarred is true, bulk delete should skip starred entries",
		func(t *testing.T, sc scenarioContext) {
			sc.reqContext.Req.Body = mockRequestBody(BulkDeleteQueryHistoryCommand{
				OlderThan:   sc.service.now().Add(10 * time.Second).Unix(),
				KeepStarred: true,
			})
			resp := sc.service.bulkDeleteHandler(sc.reqContext)
			require.Equal(t, 200, resp.Status())

			var response BulkDeleteQueryHistoryResponse
			require.NoError(t, json.Unmarshal(resp.Body(), &response))
			require.Equal(t, int64(1), response.Deleted)
			require.Equal(t, 2, countQueryHistory(t, sc))
		})

	testScenarioWithMultipleQueriesInQueryHistory(t, "When filters are combined, bulk delete should apply them with AND",
		func(t *testing.T, sc scenarioContext) {
			// uids matches the first two entries, but olderThan only covers the first one
			uids := []string{sc.initialResult.Result.UID}
			sc.reqContext.Req.Body = mockRequestBody(BulkDeleteQueryHistoryCommand{
				UIDs:      uids,
				OlderThan: sc.service.now().Unix() + 60,
				// an unrelated datasource that matches nothing, which must make the whole set match nothing
				DatasourceUIDs: []string{"does-not-exist"},
			})
			resp := sc.service.bulkDeleteHandler(sc.reqContext)
			require.Equal(t, 200, resp.Status())

			var response BulkDeleteQueryHistoryResponse
			require.NoError(t, json.Unmarshal(resp.Body(), &response))
			require.Equal(t, int64(0), response.Deleted)
			require.Equal(t, 3, countQueryHistory(t, sc))
		})

	testScenario(t, "When another user's entry uid is given, bulk delete should not touch it", false, false,
		func(t *testing.T, sc scenarioContext) {
			insertRawQueryHistory(t, sc, testUserID+100, testOrgID, testDsUID1, "foreign-uid")

			sc.reqContext.Req.Body = mockRequestBody(BulkDeleteQueryHistoryCommand{UIDs: []string{"foreign-uid"}})
			resp := sc.service.bulkDeleteHandler(sc.reqContext)
			require.Equal(t, 200, resp.Status())

			var response BulkDeleteQueryHistoryResponse
			require.NoError(t, json.Unmarshal(resp.Body(), &response))
			require.Equal(t, int64(0), response.Deleted)
			require.Equal(t, 1, countQueryHistoryAnyUser(t, sc, "foreign-uid"))
		})

	testScenarioWithQueryInQueryHistory(t, "When user is viewer and has no RBAC permissions, bulk delete should return 401",
		func(t *testing.T, sc scenarioContext) {
			sc.reqContext.SignedInUser.OrgRole = "Viewer"
			sc.reqContext.Req.Body = mockRequestBody(BulkDeleteQueryHistoryCommand{UIDs: []string{sc.initialResult.Result.UID}})
			permissionsMiddlewareCallback := sc.service.permissionsMiddleware(sc.service.bulkDeleteHandler, "Failed to bulk delete query history")
			resp := permissionsMiddlewareCallback(sc.reqContext)
			require.Equal(t, 401, resp.Status())
		})
}

// countQueryHistory counts the caller's query history rows in the org
func countQueryHistory(t *testing.T, sc scenarioContext) int {
	t.Helper()
	count, err := sc.sqlStore.GetDialect().Count(t.Context())
	_ = count
	_ = err
	var n int64
	err = sc.sqlStore.WithDbSession(t.Context(), func(dbSession *db.Session) error {
		c, err := dbSession.Table("query_history").Where("org_id = ? AND created_by = ?", testOrgID, testUserID).Count()
		n = c
		return err
	})
	require.NoError(t, err)
	return int(n)
}

// countQueryHistoryAnyUser counts rows with the given uid regardless of owner
func countQueryHistoryAnyUser(t *testing.T, sc scenarioContext, uid string) int {
	t.Helper()
	var n int64
	err := sc.sqlStore.WithDbSession(t.Context(), func(dbSession *db.Session) error {
		c, err := dbSession.Table("query_history").Where("uid = ?", uid).Count()
		n = c
		return err
	})
	require.NoError(t, err)
	return int(n)
}

// insertRawQueryHistory inserts a row owned by another user or org for isolation tests
func insertRawQueryHistory(t *testing.T, sc scenarioContext, userID, orgID int64, dsUID, uid string) {
	t.Helper()
	err := sc.sqlStore.WithDbSession(t.Context(), func(dbSession *db.Session) error {
		_, err := dbSession.Insert(&QueryHistory{
			UID:           uid,
			DatasourceUID: dsUID,
			OrgID:         orgID,
			CreatedBy:     userID,
			CreatedAt:     sc.service.now().Unix(),
			Queries:       simplejson.NewFromAny([]any{map[string]any{"expr": "other"}}),
		})
		return err
	})
	require.NoError(t, err)
}
