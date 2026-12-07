package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Umar-iht654/Cloud-DevOps-Monitoring-Dashboard/backend/internal/models"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// incidentTestNow is a fixed clock so calculated durations are predictable.
var incidentTestNow = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

type incidentListResponse struct {
	ServiceID     uint              `json:"service_id"`
	Incidents     []models.Incident `json:"incidents"`
	ActiveCount   int64             `json:"active_count"`
	ReturnedCount int               `json:"returned_count"`
}

type incidentFixture struct {
	db             *gorm.DB
	router         *gin.Engine
	ownService     models.Service
	otherService   models.Service
	activeIncident models.Incident
	resolved       models.Incident
	otherIncident  models.Incident
}

// setupIncidentHandlerTest creates two users' services and incidents, and a router authenticated as user 1.
func setupIncidentHandlerTest(t *testing.T) incidentFixture {
	t.Helper()

	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}
	if err := db.AutoMigrate(&models.Service{}, &models.Incident{}); err != nil {
		t.Fatalf("failed to migrate test database: %v", err)
	}

	fixture := incidentFixture{db: db}

	fixture.ownService = models.Service{UserID: 1, Name: "Own API", URL: "https://own.example", CurrentStatus: "down"}
	fixture.otherService = models.Service{UserID: 2, Name: "Other API", URL: "https://other.example", CurrentStatus: "down"}
	for _, service := range []*models.Service{&fixture.ownService, &fixture.otherService} {
		if err := db.Create(service).Error; err != nil {
			t.Fatalf("failed to create service: %v", err)
		}
	}

	resolvedAt := incidentTestNow.Add(-90 * time.Minute)
	fixture.resolved = models.Incident{
		UserID:     1,
		ServiceID:  fixture.ownService.ID,
		Status:     models.IncidentStatusResolved,
		Cause:      "timeout",
		StartedAt:  incidentTestNow.Add(-2 * time.Hour),
		ResolvedAt: &resolvedAt,
	}
	fixture.activeIncident = models.Incident{
		UserID:    1,
		ServiceID: fixture.ownService.ID,
		Status:    models.IncidentStatusActive,
		Cause:     "502",
		StartedAt: incidentTestNow.Add(-12 * time.Minute),
	}
	fixture.otherIncident = models.Incident{
		UserID:    2,
		ServiceID: fixture.otherService.ID,
		Status:    models.IncidentStatusActive,
		StartedAt: incidentTestNow.Add(-5 * time.Minute),
	}
	for _, incident := range []*models.Incident{&fixture.resolved, &fixture.activeIncident, &fixture.otherIncident} {
		if err := db.Create(incident).Error; err != nil {
			t.Fatalf("failed to create incident: %v", err)
		}
	}

	handler := NewIncidentHandler(db)
	handler.Now = func() time.Time { return incidentTestNow }

	router := gin.New()
	router.Use(func(context *gin.Context) {
		context.Set("userID", uint(1))
		context.Next()
	})
	router.GET("/api/incidents", handler.GetIncidents)
	router.GET("/api/incidents/:id", handler.GetIncident)
	router.GET("/api/services/:id/incidents", handler.GetServiceIncidents)
	fixture.router = router

	return fixture
}

func getIncidentJSON(t *testing.T, router *gin.Engine, path string, wantStatus int, target interface{}) {
	t.Helper()

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	if response.Code != wantStatus {
		t.Fatalf("GET %s: expected status %d, got %d: %s", path, wantStatus, response.Code, response.Body.String())
	}
	if target != nil {
		if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
	}
}

func TestGetIncidentsReturnsOnlyOwnIncidentsNewestFirst(t *testing.T) {
	fixture := setupIncidentHandlerTest(t)

	var body incidentListResponse
	getIncidentJSON(t, fixture.router, "/api/incidents", http.StatusOK, &body)

	if body.ReturnedCount != 2 || len(body.Incidents) != 2 {
		t.Fatalf("expected 2 incidents for user 1, got %d", len(body.Incidents))
	}
	if body.Incidents[0].ID != fixture.activeIncident.ID || body.Incidents[1].ID != fixture.resolved.ID {
		t.Fatalf("expected newest incident first, got %d then %d", body.Incidents[0].ID, body.Incidents[1].ID)
	}
	if body.ActiveCount != 1 {
		t.Fatalf("expected active count 1, got %d", body.ActiveCount)
	}
	if body.Incidents[0].Service.Name != "Own API" {
		t.Fatalf("expected service details to be included, got %+v", body.Incidents[0].Service)
	}
}

func TestGetIncidentsCalculatesDurations(t *testing.T) {
	fixture := setupIncidentHandlerTest(t)

	var body incidentListResponse
	getIncidentJSON(t, fixture.router, "/api/incidents", http.StatusOK, &body)

	durations := map[uint]int64{}
	for _, incident := range body.Incidents {
		durations[incident.ID] = incident.DurationSeconds
	}
	if got := durations[fixture.activeIncident.ID]; got != int64((12 * time.Minute).Seconds()) {
		t.Fatalf("expected active incident to be 12 minutes old, got %ds", got)
	}
	if got := durations[fixture.resolved.ID]; got != int64((30 * time.Minute).Seconds()) {
		t.Fatalf("expected resolved incident to have lasted 30 minutes, got %ds", got)
	}
}

func TestGetIncidentsFiltersByStatus(t *testing.T) {
	fixture := setupIncidentHandlerTest(t)

	tests := []struct {
		status string
		wantID uint
	}{
		{status: models.IncidentStatusActive, wantID: fixture.activeIncident.ID},
		{status: models.IncidentStatusResolved, wantID: fixture.resolved.ID},
	}

	for _, test := range tests {
		var body incidentListResponse
		getIncidentJSON(t, fixture.router, "/api/incidents?status="+test.status, http.StatusOK, &body)

		if len(body.Incidents) != 1 || body.Incidents[0].ID != test.wantID {
			t.Fatalf("status=%s: expected only incident %d, got %+v", test.status, test.wantID, body.Incidents)
		}
		if body.ActiveCount != 1 {
			t.Fatalf("status=%s: expected active count to ignore the filter, got %d", test.status, body.ActiveCount)
		}
	}

	getIncidentJSON(t, fixture.router, "/api/incidents?status=bogus", http.StatusBadRequest, nil)
}

func TestGetIncidentsRespectsLimit(t *testing.T) {
	fixture := setupIncidentHandlerTest(t)

	var body incidentListResponse
	getIncidentJSON(t, fixture.router, "/api/incidents?limit=1", http.StatusOK, &body)

	if len(body.Incidents) != 1 || body.Incidents[0].ID != fixture.activeIncident.ID {
		t.Fatalf("expected only the newest incident, got %+v", body.Incidents)
	}
}

func TestGetIncidentEnforcesOwnership(t *testing.T) {
	fixture := setupIncidentHandlerTest(t)

	var body struct {
		Incident models.Incident `json:"incident"`
	}
	getIncidentJSON(t, fixture.router, fmt.Sprintf("/api/incidents/%d", fixture.resolved.ID), http.StatusOK, &body)
	if body.Incident.ID != fixture.resolved.ID || body.Incident.DurationSeconds != int64((30*time.Minute).Seconds()) {
		t.Fatalf("unexpected incident response %+v", body.Incident)
	}

	getIncidentJSON(t, fixture.router, fmt.Sprintf("/api/incidents/%d", fixture.otherIncident.ID), http.StatusNotFound, nil)
	getIncidentJSON(t, fixture.router, "/api/incidents/not-a-number", http.StatusBadRequest, nil)
}

func TestGetServiceIncidents(t *testing.T) {
	fixture := setupIncidentHandlerTest(t)

	var body incidentListResponse
	getIncidentJSON(t, fixture.router, fmt.Sprintf("/api/services/%d/incidents", fixture.ownService.ID), http.StatusOK, &body)
	if body.ServiceID != fixture.ownService.ID || len(body.Incidents) != 2 || body.ActiveCount != 1 {
		t.Fatalf("unexpected service incidents response %+v", body)
	}

	getIncidentJSON(t, fixture.router, fmt.Sprintf("/api/services/%d/incidents", fixture.otherService.ID), http.StatusNotFound, nil)
	getIncidentJSON(t, fixture.router, "/api/services/abc/incidents", http.StatusBadRequest, nil)
}

func TestDashboardSummaryIncludesActiveIncidents(t *testing.T) {
	fixture := setupIncidentHandlerTest(t)
	if err := fixture.db.AutoMigrate(&models.HealthCheck{}); err != nil {
		t.Fatalf("failed to migrate health checks: %v", err)
	}

	router := gin.New()
	router.Use(func(context *gin.Context) {
		context.Set("userID", uint(1))
		context.Next()
	})
	router.GET("/api/dashboard/summary", NewDashboardHandler(fixture.db).GetSummary)

	var body struct {
		Summary DashboardSummaryResponse `json:"summary"`
	}
	getIncidentJSON(t, router, "/api/dashboard/summary", http.StatusOK, &body)

	if body.Summary.ActiveIncidents != 1 {
		t.Fatalf("expected 1 active incident for user 1, got %d", body.Summary.ActiveIncidents)
	}
}
