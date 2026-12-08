package handlers

import (
	"net/http"
	"testing"
	"time"

	"github.com/Umar-iht654/Cloud-DevOps-Monitoring-Dashboard/backend/internal/models"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

var timelineTestNow = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func setupTimelineTest(t *testing.T) (*gorm.DB, *gin.Engine) {
	t.Helper()

	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}
	if err := db.AutoMigrate(&models.Service{}, &models.Incident{}); err != nil {
		t.Fatalf("failed to migrate test database: %v", err)
	}

	handler := NewIncidentHandler(db)
	handler.Now = func() time.Time { return timelineTestNow }

	router := gin.New()
	router.Use(func(context *gin.Context) {
		context.Set("userID", uint(1))
		context.Next()
	})
	// Registered like main.go, so the static /timeline route must win over /:id.
	router.GET("/api/incidents/timeline", handler.GetIncidentTimeline)
	router.GET("/api/incidents/:id", handler.GetIncident)

	return db, router
}

func createTimelineService(t *testing.T, db *gorm.DB, userID uint, name string) models.Service {
	t.Helper()

	service := models.Service{UserID: userID, Name: name, URL: "https://" + name + ".example", CurrentStatus: "online"}
	if err := db.Create(&service).Error; err != nil {
		t.Fatalf("failed to create service: %v", err)
	}
	return service
}

func resolvedIncident(service models.Service, startedAt time.Time, duration time.Duration, cause string) models.Incident {
	resolvedAt := startedAt.Add(duration)
	return models.Incident{
		UserID:     service.UserID,
		ServiceID:  service.ID,
		Status:     models.IncidentStatusResolved,
		Cause:      cause,
		StartedAt:  startedAt,
		ResolvedAt: &resolvedAt,
	}
}

func insertIncidents(t *testing.T, db *gorm.DB, incidents []models.Incident) {
	t.Helper()

	if err := db.CreateInBatches(incidents, 100).Error; err != nil {
		t.Fatalf("failed to create incidents: %v", err)
	}
}

func getTimeline(t *testing.T, router *gin.Engine, query string) IncidentTimeline {
	t.Helper()

	var timeline IncidentTimeline
	getIncidentJSON(t, router, "/api/incidents/timeline"+query, http.StatusOK, &timeline)
	return timeline
}

func timelineRow(t *testing.T, timeline IncidentTimeline, serviceID uint) TimelineServiceRow {
	t.Helper()

	for _, row := range timeline.Services {
		if row.ServiceID == serviceID {
			return row
		}
	}
	t.Fatalf("service %d missing from timeline", serviceID)
	return TimelineServiceRow{}
}

// assertSegmentsMatchTotals checks that merging bars never changed the numbers.
func assertSegmentsMatchTotals(t *testing.T, row TimelineServiceRow) {
	t.Helper()

	incidents, downtime := 0, int64(0)
	for _, segment := range row.Segments {
		incidents += segment.IncidentCount
		downtime += segment.DowntimeSeconds
		if segment.End.Before(segment.Start) {
			t.Fatalf("segment ends before it starts: %+v", segment)
		}
	}
	if incidents != row.IncidentCount {
		t.Fatalf("%s: segments cover %d incidents, row says %d", row.ServiceName, incidents, row.IncidentCount)
	}
	if downtime != row.DowntimeSeconds {
		t.Fatalf("%s: segments add up to %ds of downtime, row says %ds", row.ServiceName, downtime, row.DowntimeSeconds)
	}
}

func TestTimelineStaysExactWithMoreThan200IncidentsIn24Hours(t *testing.T) {
	db, router := setupTimelineTest(t)
	flapping := createTimelineService(t, db, 1, "Flapping API")
	quiet := createTimelineService(t, db, 1, "Quiet API")
	healthy := createTimelineService(t, db, 1, "Healthy API")

	// 300 recent 30-second outages, 90 seconds apart, the pattern of a service failing every other check.
	// These are the newest incidents, so a "200 most recent" query would have dropped everything else.
	var incidents []models.Incident
	for index := 0; index < 300; index++ {
		startedAt := timelineTestNow.Add(-time.Duration(index+1) * 90 * time.Second)
		incidents = append(incidents, resolvedIncident(flapping, startedAt, 30*time.Second, "timeout"))
	}
	// One older 10-minute outage for another service, 23 hours ago.
	incidents = append(incidents, resolvedIncident(quiet, timelineTestNow.Add(-23*time.Hour), 10*time.Minute, "502"))
	insertIncidents(t, db, incidents)

	timeline := getTimeline(t, router, "?range=24h")

	if timeline.Range != "24h" || !timeline.WindowEnd.Equal(timelineTestNow) || !timeline.WindowStart.Equal(timelineTestNow.Add(-24*time.Hour)) {
		t.Fatalf("unexpected window %s %v-%v", timeline.Range, timeline.WindowStart, timeline.WindowEnd)
	}
	if len(timeline.Services) != 3 {
		t.Fatalf("expected a row for each of the 3 services, got %d", len(timeline.Services))
	}

	flappingRow := timelineRow(t, timeline, flapping.ID)
	if flappingRow.IncidentCount != 300 || flappingRow.DowntimeSeconds != 300*30 {
		t.Fatalf("expected 300 incidents and 9000s downtime, got %d and %ds", flappingRow.IncidentCount, flappingRow.DowntimeSeconds)
	}
	// The 60-second gaps are below the 2-minute merge gap, so the bars are merged for drawing...
	if timeline.MergeGapSeconds != 120 || len(flappingRow.Segments) >= 300 {
		t.Fatalf("expected merged bars with a 120s gap, got %d segments and %ds gap", len(flappingRow.Segments), timeline.MergeGapSeconds)
	}
	// ...without changing any number.
	assertSegmentsMatchTotals(t, flappingRow)
	if merged := flappingRow.Segments[0]; merged.IncidentCount < 2 || merged.Cause != "" {
		t.Fatalf("expected a merged segment to drop the single-incident cause, got %+v", merged)
	}

	// The older outage is still there: this is the case the old 200-incident cap got wrong.
	quietRow := timelineRow(t, timeline, quiet.ID)
	if quietRow.IncidentCount != 1 || quietRow.DowntimeSeconds != 600 || len(quietRow.Segments) != 1 || quietRow.Segments[0].Cause != "502" {
		t.Fatalf("expected the older outage to be kept with its cause, got %+v", quietRow)
	}

	healthyRow := timelineRow(t, timeline, healthy.ID)
	if healthyRow.IncidentCount != 0 || healthyRow.DowntimeSeconds != 0 || len(healthyRow.Segments) != 0 {
		t.Fatalf("expected the healthy service to have no downtime, got %+v", healthyRow)
	}

	if timeline.IncidentCount != 301 || timeline.DowntimeSeconds != 300*30+600 {
		t.Fatalf("expected overall totals of 301 incidents and 9600s, got %d and %ds", timeline.IncidentCount, timeline.DowntimeSeconds)
	}
}

func TestTimelineKeepsVisibleGapsAsSeparateBarsOver7Days(t *testing.T) {
	db, router := setupTimelineTest(t)
	service := createTimelineService(t, db, 1, "Unstable API")

	// 250 two-minute outages, 30 minutes apart: gaps far wider than the 14-minute merge gap for 7 days.
	var incidents []models.Incident
	for index := 0; index < 250; index++ {
		startedAt := timelineTestNow.Add(-time.Duration(index+1) * 30 * time.Minute)
		incidents = append(incidents, resolvedIncident(service, startedAt, 2*time.Minute, "timeout"))
	}
	insertIncidents(t, db, incidents)

	row := timelineRow(t, getTimeline(t, router, "?range=7d"), service.ID)
	if row.IncidentCount != 250 || row.DowntimeSeconds != 250*120 {
		t.Fatalf("expected 250 incidents and 30000s downtime, got %d and %ds", row.IncidentCount, row.DowntimeSeconds)
	}
	if len(row.Segments) != 250 {
		t.Fatalf("expected each visibly separate outage to keep its own bar, got %d segments", len(row.Segments))
	}
	assertSegmentsMatchTotals(t, row)

	// The 24-hour view of the same data only counts what falls inside the last day.
	dayRow := timelineRow(t, getTimeline(t, router, "?range=24h"), service.ID)
	if dayRow.IncidentCount != 48 || dayRow.DowntimeSeconds != 48*120 {
		t.Fatalf("expected 48 incidents and 5760s in the last 24h, got %d and %ds", dayRow.IncidentCount, dayRow.DowntimeSeconds)
	}
	assertSegmentsMatchTotals(t, dayRow)
}

func TestTimelineClipsToTheWindowAndOnlyShowsOwnServices(t *testing.T) {
	db, router := setupTimelineTest(t)
	service := createTimelineService(t, db, 1, "Own API")
	other := createTimelineService(t, db, 2, "Other User API")

	insertIncidents(t, db, []models.Incident{
		// Started 25h ago and resolved 23h ago: only the last hour of it is inside the 24h window.
		resolvedIncident(service, timelineTestNow.Add(-25*time.Hour), 2*time.Hour, "old"),
		// Resolved before the window began: excluded entirely.
		resolvedIncident(service, timelineTestNow.Add(-30*time.Hour), time.Hour, "too old"),
		// Another user's incident must never appear.
		resolvedIncident(other, timelineTestNow.Add(-time.Hour), 10*time.Minute, "private"),
	})
	active := models.Incident{
		UserID:    service.UserID,
		ServiceID: service.ID,
		Status:    models.IncidentStatusActive,
		Cause:     "ongoing",
		StartedAt: timelineTestNow.Add(-5 * time.Minute),
	}
	insertIncidents(t, db, []models.Incident{active})

	timeline := getTimeline(t, router, "")
	if timeline.Range != "24h" {
		t.Fatalf("expected the default range to be 24h, got %q", timeline.Range)
	}
	if len(timeline.Services) != 1 || timeline.Services[0].ServiceID != service.ID {
		t.Fatalf("expected only the user's own service, got %+v", timeline.Services)
	}

	row := timeline.Services[0]
	if !row.HasActive || row.IncidentCount != 2 {
		t.Fatalf("expected 2 incidents including an active one, got %+v", row)
	}
	// One hour clipped from the old incident plus five minutes of the ongoing one.
	if row.DowntimeSeconds != int64((time.Hour + 5*time.Minute).Seconds()) {
		t.Fatalf("expected 3900s of clipped downtime, got %ds", row.DowntimeSeconds)
	}
	first, last := row.Segments[0], row.Segments[len(row.Segments)-1]
	if !first.Start.Equal(timeline.WindowStart) {
		t.Fatalf("expected the old incident to be clipped to the window start, got %v", first.Start)
	}
	if !last.Active || !last.End.Equal(timelineTestNow) || last.Cause != "ongoing" {
		t.Fatalf("expected the ongoing incident to run until now, got %+v", last)
	}
	assertSegmentsMatchTotals(t, row)
}

func TestTimelineRejectsUnknownRange(t *testing.T) {
	_, router := setupTimelineTest(t)
	getIncidentJSON(t, router, "/api/incidents/timeline?range=30d", http.StatusBadRequest, nil)
}

func TestTimelineTotalsAgreeWithBarsForFractionalSeconds(t *testing.T) {
	db, router := setupTimelineTest(t)
	service := createTimelineService(t, db, 1, "Real Timings API")

	// Real incidents rarely last whole seconds. These two 1.6s outages are hours apart, so they are separate
	// bars; rounding each bar and the row separately would give 1+1=2 for the bars but 3 for the row.
	insertIncidents(t, db, []models.Incident{
		resolvedIncident(service, timelineTestNow.Add(-5*time.Hour), 1600*time.Millisecond, "timeout"),
		resolvedIncident(service, timelineTestNow.Add(-2*time.Hour), 1600*time.Millisecond, "timeout"),
	})

	timeline := getTimeline(t, router, "?range=24h")
	row := timelineRow(t, timeline, service.ID)
	if len(row.Segments) != 2 {
		t.Fatalf("expected two separate bars, got %d", len(row.Segments))
	}
	assertSegmentsMatchTotals(t, row)
	// Each incident counts as 1s, the same truncation as an incident's duration_seconds in the lists.
	if row.DowntimeSeconds != 2 || timeline.DowntimeSeconds != 2 {
		t.Fatalf("expected 2s of downtime, got row %ds and total %ds", row.DowntimeSeconds, timeline.DowntimeSeconds)
	}
}
