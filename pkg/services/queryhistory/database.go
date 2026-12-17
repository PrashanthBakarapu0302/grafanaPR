package queryhistory

import (
	"context"
	"strings"

	"github.com/grafana/grafana/pkg/infra/db"
	"github.com/grafana/grafana/pkg/services/user"
	"github.com/grafana/grafana/pkg/util"
)

type Datasource struct {
	UID string `json:"uid"`
}

type QueryHistoryDetails struct {
	ID                  int64  `xorm:"pk autoincr 'id'"`
	DatasourceUID       string `xorm:"datasource_uid"`
	QueryHistoryItemUID string `xorm:"query_history_item_uid"`
}

// createQuery adds a query into query history
func (s QueryHistoryService) createQuery(ctx context.Context, user *user.SignedInUser, cmd CreateQueryInQueryHistoryCommand) (QueryHistoryDTO, error) {
	queryHistory := QueryHistory{
		OrgID:         user.OrgID,
		UID:           util.GenerateShortUID(),
		Queries:       cmd.Queries,
		DatasourceUID: cmd.DatasourceUID,
		CreatedBy:     user.UserID,
		CreatedAt:     s.now().Unix(),
		Comment:       "",
	}

	err := s.store.WithDbSession(ctx, func(session *db.Session) error {
		_, err := session.Insert(&queryHistory)
		return err
	})
	if err != nil {
		return QueryHistoryDTO{}, err
	}

	dsUids, err := FindDataSourceUIDs(cmd.Queries)

	if err == nil {
		var queryHistoryDetailsItems []QueryHistoryDetails
		for _, uid := range dsUids {
			queryHistoryDetailsItems = append(queryHistoryDetailsItems, QueryHistoryDetails{
				QueryHistoryItemUID: queryHistory.UID,
				DatasourceUID:       uid,
			})
		}

		err = s.store.WithDbSession(ctx, func(session *db.Session) error {
			for _, queryHistoryDetailsItem := range queryHistoryDetailsItems {
				_, err = session.Insert(queryHistoryDetailsItem)
			}
			return nil
		})
	}

	dto := QueryHistoryDTO{
		UID:           queryHistory.UID,
		DatasourceUID: queryHistory.DatasourceUID,
		CreatedBy:     queryHistory.CreatedBy,
		CreatedAt:     queryHistory.CreatedAt,
		Comment:       queryHistory.Comment,
		Queries:       queryHistory.Queries,
		Starred:       false,
	}

	return dto, nil
}

// searchQueries searches for queries in query history based on provided parameters
func (s QueryHistoryService) searchQueries(ctx context.Context, user *user.SignedInUser, query SearchInQueryHistoryQuery) (QueryHistorySearchResult, error) {
	var dtos []QueryHistoryDTO
	var totalCount int

	if query.To <= 0 {
		query.To = s.now().Unix()
	}

	if query.Page <= 0 {
		query.Page = 1
	}

	if query.Limit <= 0 {
		query.Limit = 100
	}

	if query.Sort == "" {
		query.Sort = "time-desc"
	}

	err := s.store.WithDbSession(ctx, func(session *db.Session) error {
		dtosBuilder := db.SQLBuilder{}
		dtosBuilder.Write(`SELECT
			query_history.uid,
			query_history.datasource_uid,
			query_history.created_by,
			query_history.created_at AS created_at,
			query_history.comment,
			query_history.queries,
		`)
		writeStarredSQL(query, s.store, &dtosBuilder, false)
		writeFiltersSQL(query, user, s.store, &dtosBuilder)
		writeSortSQL(query, s.store, &dtosBuilder)
		writeLimitSQL(query, s.store, &dtosBuilder)
		writeOffsetSQL(query, s.store, &dtosBuilder)

		err := session.SQL(dtosBuilder.GetSQLString(), dtosBuilder.GetParams()...).Find(&dtos)
		if err != nil {
			return err
		}

		countBuilder := db.SQLBuilder{}
		countBuilder.Write(`SELECT
		`)
		writeStarredSQL(query, s.store, &countBuilder, true)
		writeFiltersSQL(query, user, s.store, &countBuilder)
		_, err = session.SQL(countBuilder.GetSQLString(), countBuilder.GetParams()...).Get(&totalCount)
		return err
	})

	if err != nil {
		return QueryHistorySearchResult{}, err
	}

	response := QueryHistorySearchResult{
		QueryHistory: dtos,
		TotalCount:   totalCount,
		Page:         query.Page,
		PerPage:      query.Limit,
	}

	return response, nil
}

func (s QueryHistoryService) deleteQuery(ctx context.Context, user *user.SignedInUser, UID string) (int64, error) {
	var queryID int64
	err := s.store.WithTransactionalDbSession(ctx, func(session *db.Session) error {
		// Try to unstar the query first
		_, err := session.Table("query_history_star").Where("user_id = ? AND query_uid = ?", user.UserID, UID).Delete(QueryHistoryStar{})
		if err != nil {
			s.log.Error("Failed to unstar query while deleting it from query history", "query", UID, "user", user.UserID, "error", err)
		}

		// remove the details
		_, err = session.Table("query_history_details").Where("query_history_item_uid = ?", UID).Delete(QueryHistoryDetails{})
		if err != nil {
			s.log.Error("Failed to remove the details for the query item", "query", UID, "user", user.UserID, "error", err)
		}

		// Then delete it
		id, err := session.Where("org_id = ? AND created_by = ? AND uid = ?", user.OrgID, user.UserID, UID).Delete(QueryHistory{})
		if err != nil {
			return err
		}
		if id == 0 {
			return ErrQueryNotFound
		}

		queryID = id
		return nil
	})

	return queryID, err
}

// patchQueryComment searches updates comment for query in query history
func (s QueryHistoryService) patchQueryComment(ctx context.Context, user *user.SignedInUser, UID string, cmd PatchQueryCommentInQueryHistoryCommand) (QueryHistoryDTO, error) {
	var queryHistory QueryHistory
	var isStarred bool

	err := s.store.WithDbSession(ctx, func(session *db.Session) error {
		exists, err := session.Where("org_id = ? AND created_by = ? AND uid = ?", user.OrgID, user.UserID, UID).Get(&queryHistory)
		if err != nil {
			return err
		}
		if !exists {
			return ErrQueryNotFound
		}

		queryHistory.Comment = cmd.Comment
		_, err = session.ID(queryHistory.ID).Update(queryHistory)
		if err != nil {
			return err
		}

		starred, err := session.Table("query_history_star").Where("user_id = ? AND query_uid = ?", user.UserID, UID).Exist()
		if err != nil {
			return err
		}
		isStarred = starred
		return nil
	})

	if err != nil {
		return QueryHistoryDTO{}, err
	}

	dto := QueryHistoryDTO{
		UID:           queryHistory.UID,
		DatasourceUID: queryHistory.DatasourceUID,
		CreatedBy:     queryHistory.CreatedBy,
		CreatedAt:     queryHistory.CreatedAt,
		Comment:       queryHistory.Comment,
		Queries:       queryHistory.Queries,
		Starred:       isStarred,
	}

	return dto, nil
}

// starQuery adds query into query_history_star table together with user_id and org_id
func (s QueryHistoryService) starQuery(ctx context.Context, user *user.SignedInUser, UID string) (QueryHistoryDTO, error) {
	var queryHistory QueryHistory
	var isStarred bool

	err := s.store.WithDbSession(ctx, func(session *db.Session) error {
		// Check if query exists as we want to star only existing queries
		exists, err := session.Table("query_history").Where("org_id = ? AND created_by = ? AND uid = ?", user.OrgID, user.UserID, UID).Get(&queryHistory)
		if err != nil {
			return err
		}
		if !exists {
			return ErrQueryNotFound
		}

		// If query exists then star it
		queryHistoryStar := QueryHistoryStar{
			UserID:   user.UserID,
			QueryUID: UID,
		}

		_, err = session.Insert(&queryHistoryStar)
		if err != nil {
			if s.store.GetDialect().IsUniqueConstraintViolation(err) {
				return ErrQueryAlreadyStarred
			}
			return err
		}

		isStarred = true
		return nil
	})

	if err != nil {
		return QueryHistoryDTO{}, err
	}

	dto := QueryHistoryDTO{
		UID:           queryHistory.UID,
		DatasourceUID: queryHistory.DatasourceUID,
		CreatedBy:     queryHistory.CreatedBy,
		CreatedAt:     queryHistory.CreatedAt,
		Comment:       queryHistory.Comment,
		Queries:       queryHistory.Queries,
		Starred:       isStarred,
	}

	return dto, nil
}

// unstarQuery deletes query with with user_id and org_id from query_history_star table
func (s QueryHistoryService) unstarQuery(ctx context.Context, user *user.SignedInUser, UID string) (QueryHistoryDTO, error) {
	var queryHistory QueryHistory
	var isStarred bool

	err := s.store.WithDbSession(ctx, func(session *db.Session) error {
		exists, err := session.Table("query_history").Where("org_id = ? AND created_by = ? AND uid = ?", user.OrgID, user.UserID, UID).Get(&queryHistory)
		if err != nil {
			return err
		}
		if !exists {
			return ErrQueryNotFound
		}

		id, err := session.Table("query_history_star").Where("user_id = ? AND query_uid = ?", user.UserID, UID).Delete(QueryHistoryStar{})
		if id == 0 {
			return ErrStarredQueryNotFound
		}
		if err != nil {
			return err
		}

		isStarred = false
		return nil
	})

	if err != nil {
		return QueryHistoryDTO{}, err
	}

	dto := QueryHistoryDTO{
		UID:           queryHistory.UID,
		DatasourceUID: queryHistory.DatasourceUID,
		CreatedBy:     queryHistory.CreatedBy,
		CreatedAt:     queryHistory.CreatedAt,
		Comment:       queryHistory.Comment,
		Queries:       queryHistory.Queries,
		Starred:       isStarred,
	}

	return dto, nil
}

func (s QueryHistoryService) deleteStaleQueries(ctx context.Context, olderThan int64) (int, error) {
	var rowsCount int64

	err := s.store.WithDbSession(ctx, func(session *db.Session) error {
		uids_sql := `SELECT uid FROM (
			SELECT uid FROM query_history
			LEFT JOIN query_history_star
			ON query_history_star.query_uid = query_history.uid
			WHERE query_history_star.query_uid IS NULL
			AND query_history.created_at <= ?
			ORDER BY query_history.id ASC
			LIMIT 10000
		) AS q`

		details_sql := `DELETE
			FROM query_history_details
			WHERE query_history_item_uid IN (` + uids_sql + `)`

		sql := `DELETE
			FROM query_history
			WHERE uid IN (` + uids_sql + `)`

		_, err := session.Exec(details_sql, olderThan)
		if err != nil {
			return err
		}

		res, err := session.Exec(sql, olderThan)
		if err != nil {
			return err
		}

		rowsCount, err = res.RowsAffected()
		if err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		return 0, err
	}

	return int(rowsCount), nil
}

// enforceQueryHistoryRowLimit is run in scheduled cleanup and it removes queries and stars that exceeded limit
func (s QueryHistoryService) enforceQueryHistoryRowLimit(ctx context.Context, limit int, starredQueries bool) (int, error) {
	var deletedRowsCount int64

	err := s.store.WithDbSession(ctx, func(session *db.Session) error {
		var rowsCount int64
		var err error
		if starredQueries {
			rowsCount, err = session.Table("query_history_star").Count(QueryHistoryStar{})
		} else {
			rowsCount, err = session.Table("query_history").Count(QueryHistory{})
		}

		if err != nil {
			return err
		}

		countRowsToDelete := rowsCount - int64(limit)
		if countRowsToDelete > 0 {
			var sql string
			if starredQueries {
				sql = `DELETE FROM query_history_star
					WHERE id IN (
						SELECT id FROM (
							SELECT id FROM query_history_star
							ORDER BY id ASC
							LIMIT ?
						) AS q
					)`
			} else {
				sql = `DELETE
					FROM query_history
					WHERE uid IN (
						SELECT uid FROM (
							SELECT uid FROM query_history
							LEFT JOIN query_history_star
							ON query_history_star.query_uid = query_history.uid
							WHERE query_history_star.query_uid IS NULL
							ORDER BY query_history.id ASC
							LIMIT ?
						) AS q
					)`
			}

			sqlLimit := min(countRowsToDelete, 10000)

			res, err := session.Exec(sql, sqlLimit)
			if err != nil {
				return err
			}

			deletedRowsCount, err = res.RowsAffected()
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}

	return int(deletedRowsCount), nil
}

// statsQueryHistory returns the summary of the query history of the signed-in user in the org
func (s QueryHistoryService) statsQueryHistory(ctx context.Context, user *user.SignedInUser, query QueryHistoryStatsQuery) (QueryHistoryStats, error) {
	stats := QueryHistoryStats{ByDatasource: []QueryHistoryDatasourceCount{}}

	err := s.store.WithDbSession(ctx, func(session *db.Session) error {
		var aggregate struct {
			Total           int64 `xorm:"total"`
			Starred         int64 `xorm:"starred"`
			OldestCreatedAt int64 `xorm:"oldest"`
			NewestCreatedAt int64 `xorm:"newest"`
		}
		aggregateBuilder := db.SQLBuilder{}
		aggregateBuilder.Write(`SELECT
			COUNT(query_history.uid) AS total,
			COUNT(query_history_star.query_uid) AS starred,
			MIN(query_history.created_at) AS oldest,
			MAX(query_history.created_at) AS newest
			FROM query_history
			LEFT JOIN query_history_star ON query_history_star.query_uid = query_history.uid AND query_history_star.user_id = ?
			WHERE query_history.org_id = ? AND query_history.created_by = ? AND query_history.created_at >= ? AND query_history.created_at <= ?`,
			user.UserID, user.OrgID, user.UserID, query.From, query.To)
		if _, err := session.SQL(aggregateBuilder.GetSQLString(), aggregateBuilder.GetParams()...).Get(&aggregate); err != nil {
			return err
		}

		var byDatasource []QueryHistoryDatasourceCount
		byDatasourceBuilder := db.SQLBuilder{}
		byDatasourceBuilder.Write(`SELECT
			query_history.datasource_uid AS datasource_uid,
			COUNT(query_history.uid) AS entry_count
			FROM query_history
			WHERE query_history.org_id = ? AND query_history.created_by = ? AND query_history.created_at >= ? AND query_history.created_at <= ?
			GROUP BY query_history.datasource_uid
			ORDER BY entry_count DESC, datasource_uid ASC`,
			user.OrgID, user.UserID, query.From, query.To)
		if err := session.SQL(byDatasourceBuilder.GetSQLString(), byDatasourceBuilder.GetParams()...).Find(&byDatasource); err != nil {
			return err
		}

		stats.Total = aggregate.Total
		stats.Starred = aggregate.Starred
		stats.OldestCreatedAt = aggregate.OldestCreatedAt
		stats.NewestCreatedAt = aggregate.NewestCreatedAt
		if byDatasource != nil {
			stats.ByDatasource = byDatasource
		}
		return nil
	})
	if err != nil {
		return QueryHistoryStats{}, err
	}

	return stats, nil
}

// bulkDeleteQueryHistory deletes the query history entries of the signed-in user that match all the given filters
// together with their star and details rows, in one transaction. It returns the number of deleted entries.
func (s QueryHistoryService) bulkDeleteQueryHistory(ctx context.Context, user *user.SignedInUser, cmd BulkDeleteQueryHistoryCommand) (int64, error) {
	var deleted int64

	err := s.store.WithTransactionalDbSession(ctx, func(session *db.Session) error {
		builder := db.SQLBuilder{}
		builder.Write(`SELECT query_history.uid FROM query_history WHERE query_history.org_id = ? AND query_history.created_by = ?`,
			user.OrgID, user.UserID)

		if len(cmd.UIDs) > 0 {
			builder.Write(" AND query_history.uid IN ("+sqlPlaceholders(len(cmd.UIDs))+")", stringsToAny(cmd.UIDs)...)
		}

		if len(cmd.DatasourceUIDs) > 0 {
			ph := sqlPlaceholders(len(cmd.DatasourceUIDs))
			builder.Write(" AND (query_history.datasource_uid IN ("+ph+") OR query_history.uid IN (SELECT i.query_history_item_uid FROM query_history_details i WHERE i.datasource_uid IN ("+ph+")))",
				append(stringsToAny(cmd.DatasourceUIDs), stringsToAny(cmd.DatasourceUIDs)...)...)
		}

		if cmd.OlderThan > 0 {
			builder.Write(" AND query_history.created_at <= ?", cmd.OlderThan)
		}

		if cmd.KeepStarred {
			builder.Write(` AND query_history.uid NOT IN (SELECT st.query_uid FROM query_history_star st WHERE st.user_id = ?)`, user.UserID)
		}

		var uids []string
		if err := session.SQL(builder.GetSQLString(), builder.GetParams()...).Find(&uids); err != nil {
			return err
		}
		if len(uids) == 0 {
			return nil
		}

		// Delete in chunks to stay within the bind parameter limits of every supported database.
		// The uids are already selected above, so the deletes do not depend on the filters again.
		const chunkSize = 500
		for start := 0; start < len(uids); start += chunkSize {
			end := min(start+chunkSize, len(uids))
			chunk := uids[start:end]
			ph := sqlPlaceholders(len(chunk))
			args := stringsToAny(chunk)

			if _, err := session.Exec(append([]any{"DELETE FROM query_history_star WHERE query_uid IN (" + ph + ")"}, args...)...); err != nil {
				return err
			}
			if _, err := session.Exec(append([]any{"DELETE FROM query_history_details WHERE query_history_item_uid IN (" + ph + ")"}, args...)...); err != nil {
				return err
			}
			res, err := session.Exec(append([]any{"DELETE FROM query_history WHERE org_id = ? AND created_by = ? AND uid IN (" + ph + ")", user.OrgID, user.UserID}, args...)...)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			deleted += n
		}
		return nil
	})
	if err != nil {
		return 0, err
	}

	return deleted, nil
}

func sqlPlaceholders(n int) string {
	return "?" + strings.Repeat(",?", n-1)
}

func stringsToAny(values []string) []any {
	out := make([]any, 0, len(values))
	for _, v := range values {
		out = append(out, v)
	}
	return out
}
