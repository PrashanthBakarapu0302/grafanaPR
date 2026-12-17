package queryhistory

import (
	"errors"

	"github.com/grafana/grafana/pkg/components/simplejson"
)

var (
	ErrQueryNotFound        = errors.New("query in query history not found")
	ErrStarredQueryNotFound = errors.New("starred query not found")
	ErrQueryAlreadyStarred  = errors.New("query was already starred")
)

// QueryHistory is the model for query history definitions
type QueryHistory struct {
	ID            int64  `xorm:"pk autoincr 'id'"`
	UID           string `xorm:"uid"`
	DatasourceUID string `xorm:"datasource_uid"`
	OrgID         int64  `xorm:"org_id"`
	CreatedBy     int64
	CreatedAt     int64
	Comment       string
	Queries       *simplejson.Json
}

// QueryHistory is the model for query history star definitions
type QueryHistoryStar struct {
	ID       int64  `xorm:"pk autoincr 'id'"`
	QueryUID string `xorm:"query_uid"`
	UserID   int64  `xorm:"user_id"`
}

type SearchInQueryHistoryQuery struct {
	DatasourceUIDs []string `json:"datasourceUids"`
	SearchString   string   `json:"searchString"`
	OnlyStarred    bool     `json:"onlyStarred"`
	Sort           string   `json:"sort"`
	Page           int      `json:"page"`
	Limit          int      `json:"limit"`
	From           int64    `json:"from"`
	To             int64    `json:"to"`
}

// QueryHistoryStatsQuery is the filter for the query history stats
type QueryHistoryStatsQuery struct {
	From int64
	To   int64
}

// QueryHistoryDatasourceCount is the number of query history entries for one data source
type QueryHistoryDatasourceCount struct {
	DatasourceUID string `json:"datasourceUid" xorm:"datasource_uid"`
	Count         int64  `json:"count" xorm:"entry_count"`
}

// QueryHistoryStats is the summary of the query history of the signed-in user
type QueryHistoryStats struct {
	Total           int64                         `json:"total"`
	Starred         int64                         `json:"starred"`
	OldestCreatedAt int64                         `json:"oldestCreatedAt"`
	NewestCreatedAt int64                         `json:"newestCreatedAt"`
	ByDatasource    []QueryHistoryDatasourceCount `json:"byDatasource"`
}

// QueryHistoryStatsResponse is the response struct for the query history stats
type QueryHistoryStatsResponse struct {
	Result QueryHistoryStats `json:"result"`
}

// BulkDeleteQueryHistoryCommand is the command for deleting multiple query history entries at once.
// At least one of UIDs, DatasourceUIDs or OlderThan must be set. Filters are combined with AND.
// swagger:model
type BulkDeleteQueryHistoryCommand struct {
	// UIDs of the query history entries to delete. Maximum 1000 items.
	// example: ["P8zM2I1nz"]
	UIDs []string `json:"uids"`
	// Data source UIDs; entries that query these data sources are deleted.
	// example: ["PE1C5CBDA0504A6A3"]
	DatasourceUIDs []string `json:"datasourceUids"`
	// Delete entries created at or before this Unix timestamp in seconds. Must be greater than 0 to apply.
	// example: 1643630762
	OlderThan int64 `json:"olderThan"`
	// Skip entries that the signed-in user has starred.
	KeepStarred bool `json:"keepStarred"`
}

// BulkDeleteQueryHistoryResponse is the response struct for the bulk delete of query history
type BulkDeleteQueryHistoryResponse struct {
	Deleted int64 `json:"deleted"`
}

type QueryHistoryDTO struct {
	UID           string           `json:"uid" xorm:"uid"`
	DatasourceUID string           `json:"datasourceUid" xorm:"datasource_uid"`
	CreatedBy     int64            `json:"createdBy"`
	CreatedAt     int64            `json:"createdAt"`
	Comment       string           `json:"comment"`
	Queries       *simplejson.Json `json:"queries"`
	Starred       bool             `json:"starred"`
}

// QueryHistoryResponse is a response struct for QueryHistoryDTO
type QueryHistoryResponse struct {
	Result QueryHistoryDTO `json:"result"`
}

type QueryHistorySearchResult struct {
	TotalCount   int               `json:"totalCount"`
	QueryHistory []QueryHistoryDTO `json:"queryHistory"`
	Page         int               `json:"page"`
	PerPage      int               `json:"perPage"`
}

type QueryHistorySearchResponse struct {
	Result QueryHistorySearchResult `json:"result"`
}

// QueryHistoryDeleteQueryResponse is the response struct for deleting a query from query history
type QueryHistoryDeleteQueryResponse struct {
	ID      int64  `json:"id"`
	Message string `json:"message"`
}

// CreateQueryInQueryHistoryCommand is the command for adding query history
// swagger:model
type CreateQueryInQueryHistoryCommand struct {
	// UID of the data source for which are queries stored.
	// example: PE1C5CBDA0504A6A3
	DatasourceUID string `json:"datasourceUid"`
	// The JSON model of queries.
	// required: true
	Queries *simplejson.Json `json:"queries"`
}

// PatchQueryCommentInQueryHistoryCommand is the command for updating comment for query in query history
// swagger:model
type PatchQueryCommentInQueryHistoryCommand struct {
	// Updated comment
	Comment string `json:"comment"`
}
