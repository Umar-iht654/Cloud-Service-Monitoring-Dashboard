package worker

import (
	"errors"
	"testing"
	"time"

	"github.com/Umar-iht654/Cloud-DevOps-Monitoring-Dashboard/backend/internal/models"
	"gorm.io/gorm"
)

// newIncidentTestService creates a service that starts in a healthy state, so the first failure is a real transition.
func newIncidentTestService(t *testing.T, db *gorm.DB) models.Service {
	t.Helper()

	service := createHealthCheckerTestService(t, db, "https://public.example/health", 1000)
	if err := db.Model(&service).Update("current_status", "online").Error; err != nil {
		t.Fatalf("failed to reset service status: %v", err)
	}

	return service
}

// recordCheck saves a health check result through the real worker code path, reloading the service first
// the same way the scan loop does.
func recordCheck(t *testing.T, checker *HealthChecker, db *gorm.DB, serviceID uint, status string, errorMessage string) {
	t.Helper()

	var service models.Service
	if err := db.First(&service, serviceID).Error; err != nil {
		t.Fatalf("failed to reload service: %v", err)
	}

	checker.saveHealthCheck(service, status, nil, nil, errorMessage)
}

func loadIncidents(t *testing.T, db *gorm.DB, serviceID uint) []models.Incident {
	t.Helper()

	var incidents []models.Incident
	if err := db.Where("service_id = ?", serviceID).Order("id ASC").Find(&incidents).Error; err != nil {
		t.Fatalf("failed to load incidents: %v", err)
	}

	return incidents
}

func TestDownCheckOpensIncidentAndLinksAlert(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := newIncidentTestService(t, db)
	checker := &HealthChecker{DB: db}

	recordCheck(t, checker, db, service.ID, "down", "expected status 200 but got 502")

	incidents := loadIncidents(t, db, service.ID)
	if len(incidents) != 1 {
		t.Fatalf("expected 1 incident, got %d", len(incidents))
	}

	incident := incidents[0]
	if incident.Status != models.IncidentStatusActive {
		t.Fatalf("expected active incident, got %q", incident.Status)
	}
	if incident.Cause != "expected status 200 but got 502" || incident.LastError != incident.Cause {
		t.Fatalf("unexpected cause %q / last error %q", incident.Cause, incident.LastError)
	}
	if incident.FailedCheckCount != 1 {
		t.Fatalf("expected failed check count 1, got %d", incident.FailedCheckCount)
	}
	if incident.ResolvedAt != nil {
		t.Fatalf("expected active incident to have no resolved time")
	}
	if incident.UserID != service.UserID {
		t.Fatalf("expected incident user %d, got %d", service.UserID, incident.UserID)
	}

	var check models.HealthCheck
	if err := db.Where("service_id = ?", service.ID).First(&check).Error; err != nil {
		t.Fatalf("failed to load health check: %v", err)
	}
	if incident.StartHealthCheckID == nil || *incident.StartHealthCheckID != check.ID {
		t.Fatalf("expected incident to link start check %d, got %v", check.ID, incident.StartHealthCheckID)
	}
	if !incident.StartedAt.Equal(check.CheckedAt) {
		t.Fatalf("expected incident to start at %v, got %v", check.CheckedAt, incident.StartedAt)
	}

	var alert models.Alert
	if err := db.Where("service_id = ?", service.ID).First(&alert).Error; err != nil {
		t.Fatalf("expected downtime alert: %v", err)
	}
	if alert.IncidentID == nil || *alert.IncidentID != incident.ID {
		t.Fatalf("expected alert to link incident %d, got %v", incident.ID, alert.IncidentID)
	}
}

func TestDownCheckWithoutMessageUsesDefaultCause(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := newIncidentTestService(t, db)
	checker := &HealthChecker{DB: db}

	recordCheck(t, checker, db, service.ID, "down", "")

	incidents := loadIncidents(t, db, service.ID)
	if len(incidents) != 1 || incidents[0].Cause != defaultIncidentCause {
		t.Fatalf("expected one incident with default cause, got %+v", incidents)
	}
}

func TestRepeatedDownChecksKeepSingleIncident(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := newIncidentTestService(t, db)
	checker := &HealthChecker{DB: db}

	recordCheck(t, checker, db, service.ID, "down", "first failure")
	recordCheck(t, checker, db, service.ID, "down", "second failure")
	recordCheck(t, checker, db, service.ID, "down", "third failure")

	incidents := loadIncidents(t, db, service.ID)
	if len(incidents) != 1 {
		t.Fatalf("expected 1 incident, got %d", len(incidents))
	}
	if incidents[0].FailedCheckCount != 3 {
		t.Fatalf("expected failed check count 3, got %d", incidents[0].FailedCheckCount)
	}
	if incidents[0].Cause != "first failure" {
		t.Fatalf("expected cause to stay as the first failure, got %q", incidents[0].Cause)
	}
	if incidents[0].LastError != "third failure" {
		t.Fatalf("expected last error to be the latest failure, got %q", incidents[0].LastError)
	}

	var alertCount int64
	if err := db.Model(&models.Alert{}).Where("service_id = ?", service.ID).Count(&alertCount).Error; err != nil {
		t.Fatalf("failed to count alerts: %v", err)
	}
	if alertCount != 1 {
		t.Fatalf("expected 1 downtime alert, got %d", alertCount)
	}
}

func TestRecoveryResolvesIncident(t *testing.T) {
	for _, recoveredStatus := range []string{"online", "slow"} {
		t.Run(recoveredStatus, func(t *testing.T) {
			db := newHealthCheckerTestDB(t)
			service := newIncidentTestService(t, db)
			checker := &HealthChecker{DB: db}

			recordCheck(t, checker, db, service.ID, "down", "timeout")
			recordCheck(t, checker, db, service.ID, recoveredStatus, "")

			incidents := loadIncidents(t, db, service.ID)
			if len(incidents) != 1 {
				t.Fatalf("expected 1 incident, got %d", len(incidents))
			}

			incident := incidents[0]
			if incident.Status != models.IncidentStatusResolved {
				t.Fatalf("expected resolved incident, got %q", incident.Status)
			}
			if incident.ResolvedAt == nil {
				t.Fatalf("expected resolved time to be set")
			}

			var recoveryCheck models.HealthCheck
			if err := db.Where("service_id = ? AND status = ?", service.ID, recoveredStatus).First(&recoveryCheck).Error; err != nil {
				t.Fatalf("failed to load recovery check: %v", err)
			}
			if incident.ResolveHealthCheckID == nil || *incident.ResolveHealthCheckID != recoveryCheck.ID {
				t.Fatalf("expected incident to link resolve check %d, got %v", recoveryCheck.ID, incident.ResolveHealthCheckID)
			}
			if !incident.ResolvedAt.Equal(recoveryCheck.CheckedAt) {
				t.Fatalf("expected resolved time %v, got %v", recoveryCheck.CheckedAt, *incident.ResolvedAt)
			}
		})
	}
}

func TestHealthyChecksDoNotCreateIncidents(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := newIncidentTestService(t, db)
	checker := &HealthChecker{DB: db}

	recordCheck(t, checker, db, service.ID, "online", "")
	recordCheck(t, checker, db, service.ID, "slow", "")
	recordCheck(t, checker, db, service.ID, "online", "")

	if incidents := loadIncidents(t, db, service.ID); len(incidents) != 0 {
		t.Fatalf("expected no incidents, got %d", len(incidents))
	}
}

func TestNewOutageAfterRecoveryOpensNewIncident(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := newIncidentTestService(t, db)
	checker := &HealthChecker{DB: db}

	recordCheck(t, checker, db, service.ID, "down", "first outage")
	recordCheck(t, checker, db, service.ID, "online", "")
	recordCheck(t, checker, db, service.ID, "down", "second outage")

	incidents := loadIncidents(t, db, service.ID)
	if len(incidents) != 2 {
		t.Fatalf("expected 2 incidents, got %d", len(incidents))
	}
	if incidents[0].Status != models.IncidentStatusResolved || incidents[0].Cause != "first outage" {
		t.Fatalf("expected first incident to be resolved, got %+v", incidents[0])
	}
	if incidents[1].Status != models.IncidentStatusActive || incidents[1].Cause != "second outage" {
		t.Fatalf("expected second incident to be active, got %+v", incidents[1])
	}
}

func TestSyncIncidentReportsChanges(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := newIncidentTestService(t, db)

	run := func(status string) incidentChange {
		t.Helper()

		check := models.HealthCheck{ServiceID: service.ID, Status: status, CheckedAt: time.Now()}
		if err := db.Create(&check).Error; err != nil {
			t.Fatalf("failed to create check: %v", err)
		}

		change, err := syncIncident(db, service, check)
		if err != nil {
			t.Fatalf("syncIncident failed: %v", err)
		}
		return change
	}

	if change := run("down"); !change.Opened || change.Active == nil || change.Resolved != nil {
		t.Fatalf("expected first down check to open an incident, got %+v", change)
	}
	if change := run("down"); change.Opened || change.Active == nil || change.Active.FailedCheckCount != 2 {
		t.Fatalf("expected second down check to continue the incident, got %+v", change)
	}

	// The resolved incident is what triggers the recovery email after the transaction commits.
	change := run("online")
	if change.Resolved == nil || change.Active != nil {
		t.Fatalf("expected online check to resolve the incident, got %+v", change)
	}
	if change.Resolved.ResolvedAt == nil || change.Resolved.Status != models.IncidentStatusResolved {
		t.Fatalf("expected resolved incident details to be filled in, got %+v", change.Resolved)
	}

	if change := run("online"); change.Resolved != nil || change.Active != nil || change.Opened {
		t.Fatalf("expected healthy check with no incident to do nothing, got %+v", change)
	}
}

func TestOnlyOneActiveIncidentPerServiceIsAllowed(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := newIncidentTestService(t, db)

	newIncident := func(status string) models.Incident {
		return models.Incident{
			UserID:    service.UserID,
			ServiceID: service.ID,
			Status:    status,
			StartedAt: time.Now(),
		}
	}

	first := newIncident(models.IncidentStatusActive)
	if err := db.Create(&first).Error; err != nil {
		t.Fatalf("failed to create first active incident: %v", err)
	}

	duplicate := newIncident(models.IncidentStatusActive)
	if err := db.Create(&duplicate).Error; err == nil {
		t.Fatalf("expected a second active incident for the same service to be rejected")
	}

	resolved := newIncident(models.IncidentStatusResolved)
	if err := db.Create(&resolved).Error; err != nil {
		t.Fatalf("expected resolved incidents to be allowed alongside an active one: %v", err)
	}
}

func TestBackfillOpensIncidentForServiceAlreadyDown(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := createHealthCheckerTestService(t, db, "https://public.example/health", 1000)
	now := time.Now()

	checks := []models.HealthCheck{
		{ServiceID: service.ID, Status: "down", ErrorMessage: "older outage", CheckedAt: now.Add(-20 * time.Minute)},
		{ServiceID: service.ID, Status: "online", CheckedAt: now.Add(-10 * time.Minute)},
		{ServiceID: service.ID, Status: "down", ErrorMessage: "first failure", CheckedAt: now.Add(-8 * time.Minute)},
		{ServiceID: service.ID, Status: "down", ErrorMessage: "latest failure", CheckedAt: now.Add(-6 * time.Minute)},
	}
	if err := db.Create(&checks).Error; err != nil {
		t.Fatalf("failed to create checks: %v", err)
	}

	if err := BackfillActiveIncidents(db); err != nil {
		t.Fatalf("backfill failed: %v", err)
	}

	incidents := loadIncidents(t, db, service.ID)
	if len(incidents) != 1 {
		t.Fatalf("expected 1 backfilled incident, got %d", len(incidents))
	}

	incident := incidents[0]
	if incident.Status != models.IncidentStatusActive {
		t.Fatalf("expected active incident, got %q", incident.Status)
	}
	if !incident.StartedAt.Equal(checks[2].CheckedAt) {
		t.Fatalf("expected incident to start at the first failure after recovery %v, got %v", checks[2].CheckedAt, incident.StartedAt)
	}
	if incident.FailedCheckCount != 2 {
		t.Fatalf("expected 2 failed checks, got %d", incident.FailedCheckCount)
	}
	if incident.Cause != "first failure" || incident.LastError != "latest failure" {
		t.Fatalf("unexpected cause %q / last error %q", incident.Cause, incident.LastError)
	}
	if incident.StartHealthCheckID == nil || *incident.StartHealthCheckID != checks[2].ID {
		t.Fatalf("expected start check %d, got %v", checks[2].ID, incident.StartHealthCheckID)
	}

	// Running the backfill again must not create a duplicate.
	if err := BackfillActiveIncidents(db); err != nil {
		t.Fatalf("second backfill failed: %v", err)
	}
	if incidents := loadIncidents(t, db, service.ID); len(incidents) != 1 {
		t.Fatalf("expected backfill to be idempotent, got %d incidents", len(incidents))
	}

	// The next healthy check from the worker resolves the backfilled incident.
	recordCheck(t, &HealthChecker{DB: db}, db, service.ID, "online", "")
	if incidents := loadIncidents(t, db, service.ID); incidents[0].Status != models.IncidentStatusResolved {
		t.Fatalf("expected backfilled incident to resolve, got %q", incidents[0].Status)
	}
}

func TestBackfillHandlesDownServiceWithNoChecks(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := createHealthCheckerTestService(t, db, "https://public.example/health", 1000)
	healthy := models.Service{
		UserID:        service.UserID,
		Name:          "Healthy Service",
		URL:           "https://healthy.example/health",
		CurrentStatus: "online",
	}
	if err := db.Create(&healthy).Error; err != nil {
		t.Fatalf("failed to create healthy service: %v", err)
	}

	if err := BackfillActiveIncidents(db); err != nil {
		t.Fatalf("backfill failed: %v", err)
	}

	incidents := loadIncidents(t, db, service.ID)
	if len(incidents) != 1 || incidents[0].FailedCheckCount != 1 || incidents[0].StartHealthCheckID != nil {
		t.Fatalf("expected one incident with no linked check, got %+v", incidents)
	}
	if incidents := loadIncidents(t, db, healthy.ID); len(incidents) != 0 {
		t.Fatalf("expected no incident for a healthy service, got %d", len(incidents))
	}
}

func TestRetentionCleanupKeepsIncidentsAndUnlinksOldChecks(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := newIncidentTestService(t, db)
	old := time.Now().AddDate(0, 0, -40)

	startCheck := models.HealthCheck{ServiceID: service.ID, Status: "down", CheckedAt: old}
	resolveCheck := models.HealthCheck{ServiceID: service.ID, Status: "online", CheckedAt: old.Add(5 * time.Minute)}
	if err := db.Create(&startCheck).Error; err != nil {
		t.Fatalf("failed to create start check: %v", err)
	}
	if err := db.Create(&resolveCheck).Error; err != nil {
		t.Fatalf("failed to create resolve check: %v", err)
	}

	resolvedAt := resolveCheck.CheckedAt
	incident := models.Incident{
		UserID:               service.UserID,
		ServiceID:            service.ID,
		Status:               models.IncidentStatusResolved,
		StartedAt:            startCheck.CheckedAt,
		ResolvedAt:           &resolvedAt,
		StartHealthCheckID:   &startCheck.ID,
		ResolveHealthCheckID: &resolveCheck.ID,
	}
	if err := db.Create(&incident).Error; err != nil {
		t.Fatalf("failed to create incident: %v", err)
	}
	updatedBefore := incident.UpdatedAt

	NewHealthCheckRetentionCleaner(db, 30, 24).RunOnce()

	var remainingChecks int64
	if err := db.Model(&models.HealthCheck{}).Count(&remainingChecks).Error; err != nil {
		t.Fatalf("failed to count checks: %v", err)
	}
	if remainingChecks != 0 {
		t.Fatalf("expected old checks to be deleted, got %d", remainingChecks)
	}

	var kept models.Incident
	if err := db.First(&kept, incident.ID).Error; err != nil {
		t.Fatalf("expected incident history to survive retention cleanup: %v", err)
	}
	if kept.StartHealthCheckID != nil || kept.ResolveHealthCheckID != nil {
		t.Fatalf("expected old check references to be cleared, got start=%v resolve=%v", kept.StartHealthCheckID, kept.ResolveHealthCheckID)
	}
	if !kept.UpdatedAt.Equal(updatedBefore) {
		t.Fatalf("expected retention cleanup not to touch updated_at, was %v now %v", updatedBefore, kept.UpdatedAt)
	}
	if kept.Duration(time.Now()) != 5*time.Minute {
		t.Fatalf("expected duration to be preserved, got %v", kept.Duration(time.Now()))
	}
}

func TestAlertFollowsIncidentEvenWhenCachedStatusIsAlreadyDown(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	// The service is cached as down but has no incident, e.g. after a failed startup backfill.
	service := createHealthCheckerTestService(t, db, "https://public.example/health", 1000)
	checker, sender := newNotificationTestChecker(db)

	recordCheck(t, checker, db, service.ID, "down", "timeout")

	incidents := loadIncidents(t, db, service.ID)
	if len(incidents) != 1 {
		t.Fatalf("expected the down check to open an incident, got %d", len(incidents))
	}

	var alerts []models.Alert
	if err := db.Where("service_id = ?", service.ID).Find(&alerts).Error; err != nil {
		t.Fatalf("failed to load alerts: %v", err)
	}
	if len(alerts) != 1 || alerts[0].IncidentID == nil || *alerts[0].IncidentID != incidents[0].ID {
		t.Fatalf("expected one alert linked to incident %d, got %+v", incidents[0].ID, alerts)
	}

	recordCheck(t, checker, db, service.ID, "online", "")
	if downtimeCount, recoveries := sender.snapshot(checker); downtimeCount != 1 || len(recoveries) != 1 {
		t.Fatalf("expected the recovery email to follow a downtime email, got %d downtime and %d recovery", downtimeCount, len(recoveries))
	}
}

func TestBackfillContinuesAfterOneServiceFails(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	failing := createHealthCheckerTestService(t, db, "https://failing.example/health", 1000)
	other := models.Service{
		UserID:        failing.UserID,
		Name:          "Other Down Service",
		URL:           "https://other.example/health",
		CurrentStatus: "down",
	}
	if err := db.Create(&other).Error; err != nil {
		t.Fatalf("failed to create second service: %v", err)
	}

	// This makes creating an incident fail for the first service only.
	injected := errors.New("injected failure")
	if err := db.Callback().Create().Before("gorm:create").Register("fail_one_incident", func(tx *gorm.DB) {
		if incident, ok := tx.Statement.Dest.(*models.Incident); ok && incident.ServiceID == failing.ID {
			_ = tx.AddError(injected)
		}
	}); err != nil {
		t.Fatalf("failed to register callback: %v", err)
	}

	err := BackfillActiveIncidents(db)
	if !errors.Is(err, injected) {
		t.Fatalf("expected the injected failure to be reported, got %v", err)
	}
	if incidents := loadIncidents(t, db, other.ID); len(incidents) != 1 {
		t.Fatalf("expected the other down service to still be backfilled, got %d incidents", len(incidents))
	}
	if incidents := loadIncidents(t, db, failing.ID); len(incidents) != 0 {
		t.Fatalf("expected no incident for the failing service, got %d", len(incidents))
	}
}
