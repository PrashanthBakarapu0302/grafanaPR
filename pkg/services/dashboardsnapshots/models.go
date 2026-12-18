package dashboardsnapshots

import (
	"time"

	snapshot "github.com/grafana/grafana/apps/dashboard/pkg/apis/dashboard/v0alpha1"
	"github.com/grafana/grafana/pkg/apimachinery/identity"
	"github.com/grafana/grafana/pkg/components/simplejson"
)

const (
	ActionSnapshotsCreate = "snapshots:create"
	ActionSnapshotsDelete = "snapshots:delete"
	ActionSnapshotsRead   = "snapshots:read"
)

// DashboardSnapshot model
type DashboardSnapshot struct {
	ID                int64 `xorm:"pk autoincr 'id'"`
	Name              string
	Key               string
	DeleteKey         string
	OrgID             int64 `xorm:"org_id"`
	UserID            int64 `xorm:"user_id"`
	External          bool
	ExternalURL       string `xorm:"external_url"`
	ExternalDeleteURL string `xorm:"external_delete_url"`

	Expires time.Time
	Created time.Time
	Updated time.Time

	Dashboard          *simplejson.Json
	DashboardEncrypted []byte
}

// DashboardSnapshotDTO without dashboard map
type DashboardSnapshotDTO struct {
	ID          int64  `json:"-" xorm:"id"`
	Name        string `json:"name"`
	Key         string `json:"key"`
	OrgID       int64  `json:"-" xorm:"org_id"`
	UserID      int64  `json:"-" xorm:"user_id"`
	External    bool   `json:"external"`
	ExternalURL string `json:"externalUrl" xorm:"external_url"`

	Expires time.Time `json:"expires"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

// -----------------
// COMMANDS

// swagger:model
type CreateDashboardSnapshotCommand struct {
	// The "public" fields are defined in this struct while the private/SQL/response params are
	// defied in the rest of this command
	snapshot.DashboardCreateCommand

	ExternalURL       string `json:"-"`
	ExternalDeleteURL string `json:"-"`

	// Define the unique key. Required if `external` is `true`.
	// required:false
	Key string `json:"key"`

	// Unique key used to delete the snapshot. It is different from the `key` so that only the creator can delete the snapshot. Required if `external` is `true`.
	// required:false
	DeleteKey string `json:"deleteKey"`

	OrgID  int64 `json:"-"`
	UserID int64 `json:"-"`

	DashboardEncrypted []byte `json:"-"`
}

type DeleteDashboardSnapshotCommand struct {
	DeleteKey string `json:"-"`
}

type DeleteExpiredSnapshotsCommand struct {
	DeletedRows int64
}

type GetDashboardSnapshotQuery struct {
	Key       string
	DeleteKey string
}

type DashboardSnapshotsList []*DashboardSnapshotDTO

// Sort values accepted by the legacy snapshot list. The empty value keeps the default order (id ascending).
const (
	SnapshotSortDefault     = ""
	SnapshotSortCreatedDesc = "created-desc"
	SnapshotSortCreatedAsc  = "created-asc"
	SnapshotSortNameAsc     = "name-asc"
	SnapshotSortNameDesc    = "name-desc"
	SnapshotSortExpiresAsc  = "expires-asc"
)

// IsValidSnapshotSort reports whether sort is one of the SnapshotSort* values.
func IsValidSnapshotSort(sort string) bool {
	switch sort {
	case SnapshotSortDefault, SnapshotSortCreatedDesc, SnapshotSortCreatedAsc,
		SnapshotSortNameAsc, SnapshotSortNameDesc, SnapshotSortExpiresAsc:
		return true
	}
	return false
}

type GetDashboardSnapshotsQuery struct {
	Name         string
	Limit        int
	// Page is 1-based; values below 1 are treated as 1. Only applied when Limit > 0.
	Page         int
	// Sort is one of the SnapshotSort* values; the empty value means id ascending.
	Sort         string
	OrgID        int64
	SignedInUser identity.Requester

	// Total is set by the store to the number of snapshots visible to the caller that match Name, before paging.
	Total int64
}

type CreateExternalSnapshotResponse struct {
	Key       string `json:"key"`
	DeleteKey string `json:"deleteKey"`
	Url       string `json:"url"`
	DeleteUrl string `json:"deleteUrl"`
}
