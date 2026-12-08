package models

import "time"

const (
	// IncidentStatusActive marks an incident whose service is still down.
	IncidentStatusActive = "active"

	// IncidentStatusResolved marks an incident whose service has recovered.
	IncidentStatusResolved = "resolved"
)

// Incident tracks one outage of a monitored service from the first failed check until recovery.
type Incident struct {
	// ID is the unique primary key for the incident.
	ID uint `gorm:"primaryKey" json:"id"`

	// UserID links the incident to the owner of the monitored service.
	UserID uint `gorm:"not null;index" json:"user_id"`

	// ServiceID links the incident to the monitored service.
	// The partial unique index guarantees a service can only ever have one active incident.
	ServiceID uint `gorm:"not null;index;uniqueIndex:idx_incidents_one_active_per_service,where:status = 'active'" json:"service_id"`

	// Status stores whether the incident is active or resolved.
	Status string `gorm:"size:20;not null;index" json:"status"`

	// Cause stores the failure reason from the health check that opened the incident.
	Cause string `gorm:"not null;default:''" json:"cause"`

	// LastError stores the failure reason from the most recent failed health check.
	LastError string `gorm:"not null;default:''" json:"last_error"`

	// FailedCheckCount stores how many consecutive failed checks belong to this incident.
	FailedCheckCount int `gorm:"not null;default:1" json:"failed_check_count"`

	// StartedAt stores when the first failed health check happened.
	StartedAt time.Time `gorm:"not null;index" json:"started_at"`

	// ResolvedAt stores when the first successful health check after the outage happened.
	ResolvedAt *time.Time `gorm:"index" json:"resolved_at"`

	// StartHealthCheckID optionally links the incident to the check that opened it.
	StartHealthCheckID *uint `gorm:"index" json:"start_health_check_id,omitempty"`

	// ResolveHealthCheckID optionally links the incident to the check that resolved it.
	ResolveHealthCheckID *uint `gorm:"index" json:"resolve_health_check_id,omitempty"`

	// DurationSeconds is calculated when the incident is returned by the API and is not stored.
	DurationSeconds int64 `gorm:"-" json:"duration_seconds"`

	// CreatedAt stores when the incident row was created.
	CreatedAt time.Time `json:"created_at"`

	// UpdatedAt stores when the incident row was last changed.
	UpdatedAt time.Time `json:"updated_at"`

	// Service allows the API to include basic service details with the incident.
	Service Service `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;" json:"service,omitempty"`

	// User allows GORM to understand the user relationship, but we do not return it in JSON.
	User User `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;" json:"-"`

	// StartHealthCheck lets GORM create the foreign key for StartHealthCheckID.
	StartHealthCheck *HealthCheck `gorm:"foreignKey:StartHealthCheckID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;" json:"-"`

	// ResolveHealthCheck lets GORM create the foreign key for ResolveHealthCheckID.
	ResolveHealthCheck *HealthCheck `gorm:"foreignKey:ResolveHealthCheckID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;" json:"-"`
}

// Duration returns how long the incident lasted, or how long it has lasted so far if it is still active.
func (i Incident) Duration(now time.Time) time.Duration {
	// This uses the resolution time for resolved incidents and the current time for active ones.
	end := now
	if i.ResolvedAt != nil {
		end = *i.ResolvedAt
	}

	// This guards against clock skew producing a negative duration.
	if end.Before(i.StartedAt) {
		return 0
	}

	return end.Sub(i.StartedAt)
}

// WithDuration returns a copy of the incident with DurationSeconds filled in for API responses.
func (i Incident) WithDuration(now time.Time) Incident {
	i.DurationSeconds = int64(i.Duration(now) / time.Second)
	return i
}
