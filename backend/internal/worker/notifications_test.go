package worker

import (
	"sync"
	"testing"
	"time"

	"github.com/Umar-iht654/Cloud-DevOps-Monitoring-Dashboard/backend/internal/models"
	"gorm.io/gorm"
)

// recoveryEmail records the arguments of one SendRecoveryEmail call.
type recoveryEmail struct {
	toEmail     string
	serviceName string
	serviceURL  string
	startedAt   time.Time
	resolvedAt  time.Time
}

// fakeNotificationSender records every email the worker asks it to send.
type fakeNotificationSender struct {
	mu            sync.Mutex
	downtimeCount int
	recoveries    []recoveryEmail
}

func (f *fakeNotificationSender) SendDowntimeAlertEmail(string, string, string, string, time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.downtimeCount++
	return nil
}

func (f *fakeNotificationSender) SendRecoveryEmail(toEmail string, serviceName string, serviceURL string, startedAt time.Time, resolvedAt time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.recoveries = append(f.recoveries, recoveryEmail{toEmail, serviceName, serviceURL, startedAt, resolvedAt})
	return nil
}

// snapshot returns the recorded calls once all in-flight notifications have finished.
func (f *fakeNotificationSender) snapshot(checker *HealthChecker) (int, []recoveryEmail) {
	checker.waitForNotifications()

	f.mu.Lock()
	defer f.mu.Unlock()
	return f.downtimeCount, append([]recoveryEmail(nil), f.recoveries...)
}

func newNotificationTestChecker(db *gorm.DB) (*HealthChecker, *fakeNotificationSender) {
	sender := &fakeNotificationSender{}
	return &HealthChecker{DB: db, EmailSender: sender}, sender
}

func TestRecoveryEmailIsSentOnceWhenServiceRecovers(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := newIncidentTestService(t, db)
	checker, sender := newNotificationTestChecker(db)

	recordCheck(t, checker, db, service.ID, "down", "expected status 200 but got 502")
	recordCheck(t, checker, db, service.ID, "down", "expected status 200 but got 502")

	if _, recoveries := sender.snapshot(checker); len(recoveries) != 0 {
		t.Fatalf("expected no recovery email while the service is down, got %d", len(recoveries))
	}

	recordCheck(t, checker, db, service.ID, "online", "")

	downtimeCount, recoveries := sender.snapshot(checker)
	if len(recoveries) != 1 {
		t.Fatalf("expected 1 recovery email after recovery, got %d", len(recoveries))
	}
	if downtimeCount != 1 {
		t.Fatalf("expected 1 downtime email for the outage, got %d", downtimeCount)
	}

	// The email must describe this incident and go to the service owner.
	var user models.User
	if err := db.First(&user, service.UserID).Error; err != nil {
		t.Fatalf("failed to load service owner: %v", err)
	}
	incidents := loadIncidents(t, db, service.ID)
	if len(incidents) != 1 || incidents[0].ResolvedAt == nil {
		t.Fatalf("expected one resolved incident, got %+v", incidents)
	}

	sent := recoveries[0]
	if sent.toEmail != user.Email {
		t.Fatalf("expected recovery email to %q, got %q", user.Email, sent.toEmail)
	}
	if sent.serviceName != service.Name || sent.serviceURL != service.URL {
		t.Fatalf("unexpected service details in recovery email: %+v", sent)
	}
	if !sent.startedAt.Equal(incidents[0].StartedAt) || !sent.resolvedAt.Equal(*incidents[0].ResolvedAt) {
		t.Fatalf("expected recovery email to cover %v to %v, got %v to %v",
			incidents[0].StartedAt, *incidents[0].ResolvedAt, sent.startedAt, sent.resolvedAt)
	}
}

func TestRepeatedSuccessfulChecksDoNotSendDuplicateRecoveryEmails(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := newIncidentTestService(t, db)
	checker, sender := newNotificationTestChecker(db)

	recordCheck(t, checker, db, service.ID, "down", "timeout")
	recordCheck(t, checker, db, service.ID, "online", "")

	// Later healthy checks, including slow ones, must not resend the recovery email.
	for _, status := range []string{"online", "slow", "online", "slow", "online"} {
		recordCheck(t, checker, db, service.ID, status, "")
	}

	if _, recoveries := sender.snapshot(checker); len(recoveries) != 1 {
		t.Fatalf("expected exactly 1 recovery email, got %d", len(recoveries))
	}
}

func TestEachOutageSendsItsOwnRecoveryEmail(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := newIncidentTestService(t, db)
	checker, sender := newNotificationTestChecker(db)

	recordCheck(t, checker, db, service.ID, "down", "first outage")
	recordCheck(t, checker, db, service.ID, "online", "")
	recordCheck(t, checker, db, service.ID, "online", "")
	recordCheck(t, checker, db, service.ID, "down", "second outage")
	recordCheck(t, checker, db, service.ID, "slow", "")
	recordCheck(t, checker, db, service.ID, "online", "")

	downtimeCount, recoveries := sender.snapshot(checker)
	if len(recoveries) != 2 {
		t.Fatalf("expected 1 recovery email per outage (2), got %d", len(recoveries))
	}
	if downtimeCount != 2 {
		t.Fatalf("expected 1 downtime email per outage (2), got %d", downtimeCount)
	}

	incidents := loadIncidents(t, db, service.ID)
	for index, incident := range incidents {
		if !recoveries[index].startedAt.Equal(incident.StartedAt) {
			t.Fatalf("recovery email %d does not match incident %d", index, incident.ID)
		}
	}
}

func TestHealthyServiceNeverSendsRecoveryEmail(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := newIncidentTestService(t, db)
	checker, sender := newNotificationTestChecker(db)

	for _, status := range []string{"online", "slow", "online"} {
		recordCheck(t, checker, db, service.ID, status, "")
	}

	if downtimeCount, recoveries := sender.snapshot(checker); len(recoveries) != 0 || downtimeCount != 0 {
		t.Fatalf("expected no emails for a healthy service, got %d downtime and %d recovery", downtimeCount, len(recoveries))
	}
}

func TestRecoveryWithoutEmailSenderIsSkippedSafely(t *testing.T) {
	db := newHealthCheckerTestDB(t)
	service := newIncidentTestService(t, db)

	// NewHealthChecker with a nil sender must leave EmailSender as a true nil interface, not a nil pointer.
	checker := NewHealthChecker(db, nil)
	if checker.EmailSender != nil {
		t.Fatalf("expected nil email sender, got %#v", checker.EmailSender)
	}

	recordCheck(t, checker, db, service.ID, "down", "timeout")
	recordCheck(t, checker, db, service.ID, "online", "")
	checker.waitForNotifications()

	if incidents := loadIncidents(t, db, service.ID); len(incidents) != 1 || incidents[0].Status != models.IncidentStatusResolved {
		t.Fatalf("expected the incident to resolve without an email sender, got %+v", incidents)
	}
}
