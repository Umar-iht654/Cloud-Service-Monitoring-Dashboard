package email

import (
	"testing"
	"time"
)

func TestFormatDowntime(t *testing.T) {
	tests := []struct {
		duration time.Duration
		want     string
	}{
		{duration: -5 * time.Second, want: "0s"},
		{duration: 0, want: "0s"},
		{duration: 45 * time.Second, want: "45s"},
		{duration: 12 * time.Minute, want: "12m"},
		{duration: 12*time.Minute + 30*time.Second, want: "12m 30s"},
		{duration: time.Hour + 5*time.Minute + 59*time.Second, want: "1h 5m"},
		{duration: 3 * time.Hour, want: "3h"},
		{duration: 50 * time.Hour, want: "2d 2h"},
	}

	for _, test := range tests {
		if got := FormatDowntime(test.duration); got != test.want {
			t.Errorf("FormatDowntime(%v) = %q, want %q", test.duration, got, test.want)
		}
	}
}

func TestSendRecoveryEmailWithoutSMTPIsSkippedSafely(t *testing.T) {
	sender := NewSender("", "", "", "", "", "http://localhost:5173")
	startedAt := time.Now().Add(-12 * time.Minute)

	if err := sender.SendRecoveryEmail("owner@example.com", "API", "https://api.example.com", startedAt, time.Now()); err != nil {
		t.Fatalf("expected unconfigured SMTP to skip without error, got %v", err)
	}
}
