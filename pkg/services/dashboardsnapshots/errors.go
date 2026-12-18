package dashboardsnapshots

import (
	"github.com/grafana/grafana/pkg/apimachinery/errutil"
)

var ErrBaseNotFound = errutil.NotFound("dashboardsnapshots.not-found", errutil.WithPublicMessage("Snapshot not found"))

var ErrDashboardSnapshotAlreadyExists = errutil.Conflict("dashboardsnapshots.keyAlreadyExists", errutil.WithPublicMessage("Snapshot key already exists"))

var ErrInvalidSort = errutil.BadRequest("dashboardsnapshots.invalidSort", errutil.WithPublicMessage("Invalid sort. Use one of: created-desc, created-asc, name-asc, name-desc, expires-asc"))
