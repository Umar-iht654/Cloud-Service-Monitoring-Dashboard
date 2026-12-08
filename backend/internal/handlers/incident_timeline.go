package handlers

import (
	"net/http"
	"sort"
	"time"

	"github.com/Umar-iht654/Cloud-DevOps-Monitoring-Dashboard/backend/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// timelineRanges maps the supported timeline ranges to how far back they reach.
var timelineRanges = map[string]time.Duration{
	"24h": 24 * time.Hour,
	"7d":  7 * 24 * time.Hour,
}

// timelineResolution is roughly how many distinct points a timeline row can show.
// Incidents closer together than span/timelineResolution would overlap on screen, so they are drawn as one bar.
// This bounds the response to about this many segments per service, however many incidents there are.
const timelineResolution = 720

// TimelineSegment is one bar on the timeline. It may cover several incidents that are too close
// together to tell apart on screen. Merging only affects drawing: DowntimeSeconds is the sum of each
// incident's own downtime, never the length of the bar.
type TimelineSegment struct {
	// Start is when the first incident in the segment started, clipped to the window.
	Start time.Time `json:"start"`

	// End is when the last incident in the segment ended (or now, if it is ongoing), clipped to the window.
	End time.Time `json:"end"`

	// IncidentCount is how many incidents the segment covers.
	IncidentCount int `json:"incident_count"`

	// DowntimeSeconds is the combined downtime of those incidents inside the window.
	DowntimeSeconds int64 `json:"downtime_seconds"`

	// Active is true when the segment contains an incident that is still open.
	Active bool `json:"active"`

	// Cause is the incident's cause when the segment covers exactly one incident.
	Cause string `json:"cause,omitempty"`
}

// TimelineServiceRow is one service's row on the timeline.
type TimelineServiceRow struct {
	ServiceID   uint   `json:"service_id"`
	ServiceName string `json:"service_name"`

	// HasActive is true when the service has an incident that is still open.
	HasActive bool `json:"has_active"`

	// IncidentCount and DowntimeSeconds are exact totals over every incident in the window.
	IncidentCount   int   `json:"incident_count"`
	DowntimeSeconds int64 `json:"downtime_seconds"`

	Segments []TimelineSegment `json:"segments"`
}

// IncidentTimeline is the response for GET /api/incidents/timeline.
type IncidentTimeline struct {
	Range       string    `json:"range"`
	WindowStart time.Time `json:"window_start"`
	WindowEnd   time.Time `json:"window_end"`

	// MergeGapSeconds is the largest gap between incidents that are drawn as a single bar.
	MergeGapSeconds int64 `json:"merge_gap_seconds"`

	// IncidentCount and DowntimeSeconds are exact totals across all services.
	IncidentCount   int   `json:"incident_count"`
	DowntimeSeconds int64 `json:"downtime_seconds"`

	Services []TimelineServiceRow `json:"services"`
}

// timelineIncident holds only the columns the timeline needs.
type timelineIncident struct {
	ServiceID  uint
	Status     string
	Cause      string
	StartedAt  time.Time
	ResolvedAt *time.Time
}

// timelineBuilder accumulates rows as incidents stream in, ordered by service and start time.
type timelineBuilder struct {
	windowStart time.Time
	windowEnd   time.Time
	mergeGap    time.Duration
	rows        map[uint]*TimelineServiceRow
	order       []uint
}

func newTimelineBuilder(services []models.Service, windowStart, windowEnd time.Time) *timelineBuilder {
	builder := &timelineBuilder{
		windowStart: windowStart,
		windowEnd:   windowEnd,
		mergeGap:    windowEnd.Sub(windowStart) / timelineResolution,
		rows:        make(map[uint]*TimelineServiceRow, len(services)),
	}

	// Every service gets a row, so services without downtime are shown as healthy.
	for _, service := range services {
		builder.row(service.ID, service.Name)
	}

	return builder
}

func (b *timelineBuilder) row(serviceID uint, name string) *TimelineServiceRow {
	if row, ok := b.rows[serviceID]; ok {
		return row
	}

	row := &TimelineServiceRow{ServiceID: serviceID, ServiceName: name, Segments: []TimelineSegment{}}
	b.rows[serviceID] = row
	b.order = append(b.order, serviceID)
	return row
}

// add records one incident. Incidents for a service must arrive in start-time order.
func (b *timelineBuilder) add(incident timelineIncident) {
	end := b.windowEnd
	if incident.ResolvedAt != nil {
		end = *incident.ResolvedAt
	}

	// This clips the incident to the window and ignores anything entirely outside it.
	start := incident.StartedAt
	if start.Before(b.windowStart) {
		start = b.windowStart
	}
	if end.After(b.windowEnd) {
		end = b.windowEnd
	}
	if end.Before(start) {
		return
	}

	active := incident.Status == models.IncidentStatusActive
	// Each incident is counted in whole seconds, truncated like an incident's duration_seconds, so bars,
	// rows and totals always add up exactly and match the durations shown in the incident lists.
	downtime := int64(end.Sub(start) / time.Second)
	row := b.row(incident.ServiceID, "")

	// These totals come from the incident itself, so merging bars below can never change them.
	row.IncidentCount++
	row.DowntimeSeconds += downtime
	row.HasActive = row.HasActive || active

	// This draws the incident as part of the previous bar when the gap is too small to see.
	if count := len(row.Segments); count > 0 {
		last := &row.Segments[count-1]
		if start.Sub(last.End) <= b.mergeGap {
			if end.After(last.End) {
				last.End = end
			}
			last.IncidentCount++
			last.DowntimeSeconds += downtime
			last.Active = last.Active || active
			last.Cause = ""
			return
		}
	}

	row.Segments = append(row.Segments, TimelineSegment{
		Start:           start,
		End:             end,
		IncidentCount:   1,
		DowntimeSeconds: downtime,
		Active:          active,
		Cause:           incident.Cause,
	})
}

func (b *timelineBuilder) build(rangeKey string) IncidentTimeline {
	timeline := IncidentTimeline{
		Range:           rangeKey,
		WindowStart:     b.windowStart,
		WindowEnd:       b.windowEnd,
		MergeGapSeconds: int64(b.mergeGap / time.Second),
		Services:        make([]TimelineServiceRow, 0, len(b.order)),
	}

	for _, serviceID := range b.order {
		row := b.rows[serviceID]
		timeline.IncidentCount += row.IncidentCount
		timeline.DowntimeSeconds += row.DowntimeSeconds
		timeline.Services = append(timeline.Services, *row)
	}

	// Services that are down right now come first; the rest stay in a stable alphabetical order.
	sort.SliceStable(timeline.Services, func(left, right int) bool {
		a, b := timeline.Services[left], timeline.Services[right]
		if a.HasActive != b.HasActive {
			return a.HasActive
		}
		return a.ServiceName < b.ServiceName
	})

	return timeline
}

// buildIncidentTimeline loads the user's services and streams every incident overlapping the window,
// so memory stays bounded by the number of bars rather than the number of incidents.
func buildIncidentTimeline(db *gorm.DB, userID uint, rangeKey string, windowStart, windowEnd time.Time) (IncidentTimeline, error) {
	var services []models.Service
	if err := db.Select("id", "name").Where("user_id = ?", userID).Find(&services).Error; err != nil {
		return IncidentTimeline{}, err
	}

	builder := newTimelineBuilder(services, windowStart, windowEnd)

	rows, err := db.Model(&models.Incident{}).
		Select("service_id", "status", "cause", "started_at", "resolved_at").
		Where("user_id = ? AND started_at <= ?", userID, windowEnd).
		Where("resolved_at IS NULL OR resolved_at >= ?", windowStart).
		Order("service_id ASC").Order("started_at ASC").Order("id ASC").
		Rows()
	if err != nil {
		return IncidentTimeline{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var incident timelineIncident
		if err := db.ScanRows(rows, &incident); err != nil {
			return IncidentTimeline{}, err
		}
		builder.add(incident)
	}
	if err := rows.Err(); err != nil {
		return IncidentTimeline{}, err
	}

	return builder.build(rangeKey), nil
}

// GetIncidentTimeline returns each service's outages over the last 24 hours or 7 days.
func (h *IncidentHandler) GetIncidentTimeline(c *gin.Context) {
	// This gets the authenticated user's ID from the request context.
	userID, ok := getUserIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "User is not authenticated",
		})
		return
	}

	// This validates the requested range.
	rangeKey := c.DefaultQuery("range", "24h")
	span, ok := timelineRanges[rangeKey]
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid timeline range. Use 24h or 7d",
		})
		return
	}

	windowEnd := h.Now()
	timeline, err := buildIncidentTimeline(h.DB, userID, rangeKey, windowEnd.Add(-span), windowEnd)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to build incident timeline",
		})
		return
	}

	c.JSON(http.StatusOK, timeline)
}
