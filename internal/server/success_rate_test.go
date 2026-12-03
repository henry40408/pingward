package server_test

import (
	"testing"

	"github.com/henry40408/pingward/internal/models"
	"github.com/henry40408/pingward/internal/store"
)

func TestDashboardAndCheckPageShowTheSuccessRate(t *testing.T) {
	a, projectID := projectWith(t)
	checkID := a.addCheck(t, projectID, "backup", "cu-rate")
	// The start and log pings are not runs.
	for _, kind := range []models.PingKind{
		models.PingStart, models.PingSuccess, models.PingLog, models.PingFail, models.PingSuccess,
	} {
		a.insertPing(t, checkID, kind, "")
	}
	dashboard := a.dashboardBody(t, "")
	wantContains(t, dashboard, `<span class="pct">66.6%</span><small>2/3</small>`, "dashboard rate")
	page := a.checkBody(t, checkID)
	wantContains(t, page, "<b>66.6%</b><span>success rate</span>", "check page rate")
	wantContains(t, page, `<span>2 of 3 runs</span><span class="sep">·</span><span>1 failed</span>`, "check page counts")
}

// The batched loads follow the status filter, so a kept row must still get its own.
func TestStatusFilteredDashboardShowsTheKeptRowsRate(t *testing.T) {
	a, projectID := projectWith(t)
	failing := a.addCheck(t, projectID, "failing", "cu-failing")
	a.insertPing(t, failing, models.PingFail, "")
	a.markPing(t, failing, store.PingMark{Status: models.StatusDown})
	idle := a.addCheck(t, projectID, "idle", "cu-idle")
	a.insertPing(t, idle, models.PingSuccess, "")
	dashboard := a.dashboardBody(t, "?status=down")
	wantContains(t, dashboard, `<span class="pct">0.0%</span><small>0/1</small>`, "the down check's rate")
	wantAbsent(t, dashboard, "/checks/"+itoa(idle), "the filtered-out check")
}

func TestSuccessRateIsADashBeforeAnyRunFinishes(t *testing.T) {
	a, projectID := projectWith(t)
	checkID := a.addCheck(t, projectID, "backup", "cu-norate")
	a.insertPing(t, checkID, models.PingStart, "")
	dashboard := a.dashboardBody(t, "")
	wantContains(t, dashboard, `<span class="pct">—</span></div>`, "dashboard rate without a fraction")
	wantContains(t, a.checkBody(t, checkID), "<b>—</b><span>success rate</span></div>", "check page rate without counts")
}
