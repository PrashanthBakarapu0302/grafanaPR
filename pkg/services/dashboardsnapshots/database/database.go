package database

import (
	"context"
	"time"

	claims "github.com/grafana/authlib/types"
	"github.com/grafana/grafana/pkg/components/simplejson"
	"github.com/grafana/grafana/pkg/infra/db"
	"github.com/grafana/grafana/pkg/services/dashboardsnapshots"
	"github.com/grafana/grafana/pkg/services/org"
	"github.com/grafana/grafana/pkg/setting"
)

type DashboardSnapshotStore struct {
	store db.DB
}

// DashboardStore implements the Store interface
var _ dashboardsnapshots.Store = (*DashboardSnapshotStore)(nil)

func ProvideStore(db db.DB, cfg *setting.Cfg) *DashboardSnapshotStore {
	// nolint:staticcheck
	return NewStore(db)
}

func NewStore(db db.DB) *DashboardSnapshotStore {
	return &DashboardSnapshotStore{store: db}
}

// DeleteExpiredSnapshots removes snapshots with old expiry dates.
// SnapShotRemoveExpired is deprecated and should be removed in the future.
// Snapshot expiry is decided by the user when they share the snapshot.
func (d *DashboardSnapshotStore) DeleteExpiredSnapshots(ctx context.Context, cmd *dashboardsnapshots.DeleteExpiredSnapshotsCommand) error {
	return d.store.WithDbSession(ctx, func(sess *db.Session) error {
		deleteExpiredSQL := "DELETE FROM dashboard_snapshot WHERE expires < ?"
		expiredResponse, err := sess.Exec(deleteExpiredSQL, time.Now())
		if err != nil {
			return err
		}
		cmd.DeletedRows, _ = expiredResponse.RowsAffected()

		return nil
	})
}

func (d *DashboardSnapshotStore) CreateDashboardSnapshot(ctx context.Context, cmd *dashboardsnapshots.CreateDashboardSnapshotCommand) (*dashboardsnapshots.DashboardSnapshot, error) {
	var result *dashboardsnapshots.DashboardSnapshot
	err := d.store.WithDbSession(ctx, func(sess *db.Session) error {
		var expires = time.Now().Add(time.Hour * 24 * 365 * 50)
		if cmd.Expires > 0 {
			expires = time.Now().Add(time.Second * time.Duration(cmd.Expires))
		}

		snapshot := &dashboardsnapshots.DashboardSnapshot{
			Name:               cmd.Name,
			Key:                cmd.Key,
			DeleteKey:          cmd.DeleteKey,
			OrgID:              cmd.OrgID,
			UserID:             cmd.UserID,
			External:           cmd.External,
			ExternalURL:        cmd.ExternalURL,
			ExternalDeleteURL:  cmd.ExternalDeleteURL,
			Dashboard:          simplejson.New(),
			DashboardEncrypted: cmd.DashboardEncrypted,
			Expires:            expires,
			Created:            time.Now(),
			Updated:            time.Now(),
		}
		if _, err := sess.Insert(snapshot); err != nil {
			if d.store.GetDialect().IsUniqueConstraintViolation(err) {
				return dashboardsnapshots.ErrDashboardSnapshotAlreadyExists.Errorf("snapshot with the same key already exists")
			}
			return err
		}

		result = snapshot
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (d *DashboardSnapshotStore) DeleteDashboardSnapshot(ctx context.Context, cmd *dashboardsnapshots.DeleteDashboardSnapshotCommand) error {
	return d.store.WithDbSession(ctx, func(sess *db.Session) error {
		var rawSQL = "DELETE FROM dashboard_snapshot WHERE delete_key=?"
		_, err := sess.Exec(rawSQL, cmd.DeleteKey)
		return err
	})
}

func (d *DashboardSnapshotStore) GetDashboardSnapshot(ctx context.Context, query *dashboardsnapshots.GetDashboardSnapshotQuery) (*dashboardsnapshots.DashboardSnapshot, error) {
	var queryResult *dashboardsnapshots.DashboardSnapshot
	err := d.store.WithDbSession(ctx, func(sess *db.Session) error {
		snapshot := dashboardsnapshots.DashboardSnapshot{Key: query.Key, DeleteKey: query.DeleteKey}
		has, err := sess.Get(&snapshot)

		if err != nil {
			return err
		} else if !has {
			return dashboardsnapshots.ErrBaseNotFound.Errorf("dashboard snapshot not found")
		}

		queryResult = &snapshot
		return nil
	})
	if err != nil {
		return nil, err
	}
	return queryResult, nil
}

// SearchDashboardSnapshots returns a list of all snapshots for admins
// for other roles, it returns snapshots created by the user
func (d *DashboardSnapshotStore) SearchDashboardSnapshots(ctx context.Context, query *dashboardsnapshots.GetDashboardSnapshotsQuery) (dashboardsnapshots.DashboardSnapshotsList, error) {
	var queryResult dashboardsnapshots.DashboardSnapshotsList
	err := d.store.WithDbSession(ctx, func(sess *db.Session) error {
		var snapshots = make(dashboardsnapshots.DashboardSnapshotsList, 0)

		if !dashboardsnapshots.IsValidSnapshotSort(query.Sort) {
			return dashboardsnapshots.ErrInvalidSort.Errorf("invalid sort %q", query.Sort)
		}

		// Total is counted with the same visibility and name filter as the page, before paging.
		visible, err := d.applySearchFilter(sess, query)
		if err != nil {
			return err
		}
		if !visible {
			queryResult = snapshots
			return nil
		}
		total, err := sess.Count(&dashboardsnapshots.DashboardSnapshot{})
		if err != nil {
			return err
		}
		query.Total = total

		if _, err := d.applySearchFilter(sess, query); err != nil {
			return err
		}
		if query.Limit > 0 {
			page := max(query.Page, 1)
			sess.Limit(query.Limit, query.Limit*(page-1))
		}
		applySnapshotSort(sess, query.Sort)

		err = sess.Find(&snapshots)
		queryResult = snapshots
		return err
	})
	if err != nil {
		return dashboardsnapshots.DashboardSnapshotsList{}, err
	}
	return queryResult, nil
}

// applySearchFilter applies the name and visibility conditions shared by the page query and the total count.
// It returns false when the caller may see no snapshots at all.
func (d *DashboardSnapshotStore) applySearchFilter(sess *db.Session, query *dashboardsnapshots.GetDashboardSnapshotsQuery) (bool, error) {
	sess.Table("dashboard_snapshot")

	if query.Name != "" {
		sess.Where("name LIKE ?", query.Name)
	}

	var userID int64
	if query.SignedInUser.IsIdentityType(claims.TypeUser, claims.TypeServiceAccount) {
		var err error
		userID, err = query.SignedInUser.GetInternalID()
		if err != nil {
			return false, err
		}
	}

	// admins can see all snapshots, everyone else can only see their own snapshots
	switch {
	case query.SignedInUser.GetOrgRole() == org.RoleAdmin:
		sess.Where("org_id = ?", query.SignedInUser.GetOrgID())
	case userID != 0:
		sess.Where("org_id = ? AND user_id = ?", query.OrgID, userID)
	default:
		return false, nil
	}

	return true, nil
}

// applySnapshotSort adds a unique tiebreaker (id) so paging stays stable when sort keys repeat.
func applySnapshotSort(sess *db.Session, sort string) {
	switch sort {
	case dashboardsnapshots.SnapshotSortCreatedDesc:
		sess.OrderBy("created DESC, id DESC")
	case dashboardsnapshots.SnapshotSortCreatedAsc:
		sess.OrderBy("created ASC, id ASC")
	case dashboardsnapshots.SnapshotSortNameAsc:
		sess.OrderBy("name ASC, id ASC")
	case dashboardsnapshots.SnapshotSortNameDesc:
		sess.OrderBy("name DESC, id DESC")
	case dashboardsnapshots.SnapshotSortExpiresAsc:
		sess.OrderBy("expires ASC, id ASC")
	default:
		sess.OrderBy("id ASC")
	}
}
