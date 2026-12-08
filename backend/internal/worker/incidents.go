package worker

import (
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/Umar-iht654/Cloud-DevOps-Monitoring-Dashboard/backend/internal/models"
	"gorm.io/gorm"
)

// defaultIncidentCause is used when a failed check does not provide an error message.
const defaultIncidentCause = "The service failed its health check."

// incidentChange describes what syncIncident did so the caller can react after the transaction commits.
type incidentChange struct {
	// Active is the incident that is open after this check, if the service is down.
	Active *models.Incident

	// Opened is true when this check created the active incident.
	Opened bool

	// Resolved is the incident that this check closed, if the service recovered.
	Resolved *models.Incident
}

// isRecoveredStatus reports whether a health check status ends an incident.
// Slow services are still responding, so they count as recovered.
func isRecoveredStatus(status string) bool {
	return status == "online" || status == "slow"
}

// syncIncident opens, updates or resolves the service's incident based on the latest health check.
// It must run inside the same transaction that saved the health check.
func syncIncident(tx *gorm.DB, service models.Service, healthCheck models.HealthCheck) (incidentChange, error) {
	// This loads the service's open incident from the database rather than trusting a cached status,
	// so the lifecycle corrects itself even if a previous run stopped half way through an outage.
	// Find with Limit(1) is used instead of First because having no active incident is the normal case
	// for a healthy service, and First would log it as a "record not found" error on every check.
	var active models.Incident
	result := tx.Where("service_id = ? AND status = ?", service.ID, models.IncidentStatusActive).Limit(1).Find(&active)
	if result.Error != nil {
		return incidentChange{}, fmt.Errorf("failed to load active incident: %w", result.Error)
	}
	hasActive := result.RowsAffected > 0

	switch {
	case healthCheck.Status == "down" && !hasActive:
		// This opens a new incident on the first failed check.
		cause := healthCheck.ErrorMessage
		if cause == "" {
			cause = defaultIncidentCause
		}

		incident := models.Incident{
			UserID:             service.UserID,
			ServiceID:          service.ID,
			Status:             models.IncidentStatusActive,
			Cause:              cause,
			LastError:          cause,
			FailedCheckCount:   1,
			StartedAt:          healthCheck.CheckedAt,
			StartHealthCheckID: &healthCheck.ID,
		}
		if err := tx.Create(&incident).Error; err != nil {
			return incidentChange{}, fmt.Errorf("failed to open incident: %w", err)
		}

		log.Printf("Opened incident %d for service %s", incident.ID, service.Name)
		return incidentChange{Active: &incident, Opened: true}, nil

	case healthCheck.Status == "down" && hasActive:
		// This records another failed check against the ongoing incident.
		lastError := healthCheck.ErrorMessage
		if lastError == "" {
			lastError = defaultIncidentCause
		}

		if err := tx.Model(&active).Updates(map[string]interface{}{
			"failed_check_count": gorm.Expr("failed_check_count + 1"),
			"last_error":         lastError,
		}).Error; err != nil {
			return incidentChange{}, fmt.Errorf("failed to update active incident: %w", err)
		}

		active.FailedCheckCount++
		active.LastError = lastError
		return incidentChange{Active: &active}, nil

	case isRecoveredStatus(healthCheck.Status) && hasActive:
		// This resolves the incident on the first successful check after the outage.
		resolvedAt := healthCheck.CheckedAt
		if err := tx.Model(&active).Updates(map[string]interface{}{
			"status":                  models.IncidentStatusResolved,
			"resolved_at":             resolvedAt,
			"resolve_health_check_id": healthCheck.ID,
		}).Error; err != nil {
			return incidentChange{}, fmt.Errorf("failed to resolve incident: %w", err)
		}

		active.Status = models.IncidentStatusResolved
		active.ResolvedAt = &resolvedAt
		active.ResolveHealthCheckID = &healthCheck.ID

		log.Printf("Resolved incident %d for service %s after %s", active.ID, service.Name, active.Duration(resolvedAt))
		return incidentChange{Resolved: &active}, nil

	default:
		// This covers healthy checks with no open incident, which need no action.
		return incidentChange{}, nil
	}
}

// BackfillActiveIncidents opens incidents for services that are already down but have no active incident.
// This runs once at startup so outages that began before incident tracking existed are still tracked.
func BackfillActiveIncidents(db *gorm.DB) error {
	// This finds down services that do not yet have an active incident.
	var services []models.Service
	if err := db.Where("current_status = ?", "down").
		Where("NOT EXISTS (SELECT 1 FROM incidents WHERE incidents.service_id = services.id AND incidents.status = ?)", models.IncidentStatusActive).
		Find(&services).Error; err != nil {
		return fmt.Errorf("failed to find down services without incidents: %w", err)
	}

	// This keeps going after a failure so one problem service does not leave the others untracked.
	var failures []error
	for _, service := range services {
		if err := backfillServiceIncident(db, service); err != nil {
			failures = append(failures, err)
		}
	}

	if backfilled := len(services) - len(failures); backfilled > 0 {
		log.Printf("Backfilled %d active incidents for services that were already down", backfilled)
	}

	return errors.Join(failures...)
}

// backfillServiceIncident creates one active incident covering the service's current run of failed checks.
func backfillServiceIncident(db *gorm.DB, service models.Service) error {
	// This finds the most recent healthy check, because the current outage began after it.
	var lastHealthy models.HealthCheck
	lastHealthyErr := db.Where("service_id = ? AND status IN ?", service.ID, []string{"online", "slow"}).
		Order("checked_at DESC").
		First(&lastHealthy).Error
	if lastHealthyErr != nil && !errors.Is(lastHealthyErr, gorm.ErrRecordNotFound) {
		return fmt.Errorf("failed to load last healthy check for service %d: %w", service.ID, lastHealthyErr)
	}

	// This limits the search to failed checks after the last healthy one.
	failedChecks := db.Model(&models.HealthCheck{}).Where("service_id = ? AND status = ?", service.ID, "down")
	if lastHealthyErr == nil {
		failedChecks = failedChecks.Where("checked_at > ?", lastHealthy.CheckedAt)
	}

	var failedCheckCount int64
	if err := failedChecks.Session(&gorm.Session{}).Count(&failedCheckCount).Error; err != nil {
		return fmt.Errorf("failed to count failed checks for service %d: %w", service.ID, err)
	}

	incident := models.Incident{
		UserID:           service.UserID,
		ServiceID:        service.ID,
		Status:           models.IncidentStatusActive,
		Cause:            defaultIncidentCause,
		LastError:        defaultIncidentCause,
		FailedCheckCount: int(failedCheckCount),
		StartedAt:        time.Now(),
	}

	// This uses the first and latest failed checks for the start time and error details when they exist.
	if failedCheckCount > 0 {
		var firstFailed, latestFailed models.HealthCheck
		if err := failedChecks.Session(&gorm.Session{}).Order("checked_at ASC").First(&firstFailed).Error; err != nil {
			return fmt.Errorf("failed to load first failed check for service %d: %w", service.ID, err)
		}
		if err := failedChecks.Session(&gorm.Session{}).Order("checked_at DESC").First(&latestFailed).Error; err != nil {
			return fmt.Errorf("failed to load latest failed check for service %d: %w", service.ID, err)
		}

		incident.StartedAt = firstFailed.CheckedAt
		incident.StartHealthCheckID = &firstFailed.ID
		if firstFailed.ErrorMessage != "" {
			incident.Cause = firstFailed.ErrorMessage
		}
		if latestFailed.ErrorMessage != "" {
			incident.LastError = latestFailed.ErrorMessage
		}
	} else {
		// This handles a down service whose failed checks were already removed by retention cleanup.
		incident.FailedCheckCount = 1
	}

	if err := db.Create(&incident).Error; err != nil {
		return fmt.Errorf("failed to backfill incident for service %d: %w", service.ID, err)
	}

	return nil
}
