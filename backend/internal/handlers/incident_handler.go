package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Umar-iht654/Cloud-DevOps-Monitoring-Dashboard/backend/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// IncidentHandler stores the dependencies needed by the incident routes.
type IncidentHandler struct {
	// DB gives the incident handler access to PostgreSQL through GORM.
	DB *gorm.DB

	// Now returns the current time and can be replaced in tests.
	Now func() time.Time
}

// NewIncidentHandler creates a new IncidentHandler with database access.
func NewIncidentHandler(db *gorm.DB) *IncidentHandler {
	return &IncidentHandler{
		DB:  db,
		Now: time.Now,
	}
}

// getIncidentStatusFilter reads the optional status query parameter.
// It returns an empty string for "all" and false when the value is not recognised.
func getIncidentStatusFilter(c *gin.Context) (string, bool) {
	switch status := c.DefaultQuery("status", "all"); status {
	case "all", "":
		return "", true
	case models.IncidentStatusActive, models.IncidentStatusResolved:
		return status, true
	default:
		return "", false
	}
}

// withDurations fills in the calculated duration for every incident in the slice.
func (h *IncidentHandler) withDurations(incidents []models.Incident) []models.Incident {
	now := h.Now()
	for index := range incidents {
		incidents[index] = incidents[index].WithDuration(now)
	}

	return incidents
}

// listIncidents loads incidents that match the base query, newest first, plus the active incident count.
// It writes an error response and returns false if anything fails.
func (h *IncidentHandler) listIncidents(c *gin.Context, base func() *gorm.DB) ([]models.Incident, int64, bool) {
	// This validates the optional status filter.
	status, ok := getIncidentStatusFilter(c)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid incident status. Use active, resolved or all",
		})
		return nil, 0, false
	}

	// This loads the matching incidents, newest first, including the related service.
	query := base().Preload("Service")
	if status != "" {
		query = query.Where("status = ?", status)
	}

	var incidents []models.Incident
	if err := query.Order("started_at DESC").Order("id DESC").Limit(getListLimit(c)).Find(&incidents).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to get incidents",
		})
		return nil, 0, false
	}

	// This counts active incidents regardless of the filter so the UI can always show the total.
	var activeCount int64
	if err := base().Model(&models.Incident{}).Where("status = ?", models.IncidentStatusActive).Count(&activeCount).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to count active incidents",
		})
		return nil, 0, false
	}

	return h.withDurations(incidents), activeCount, true
}

// GetIncidents returns incidents owned by the logged-in user, optionally filtered by status.
func (h *IncidentHandler) GetIncidents(c *gin.Context) {
	// This gets the authenticated user's ID from the request context.
	userID, ok := getUserIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "User is not authenticated",
		})
		return
	}

	incidents, activeCount, ok := h.listIncidents(c, func() *gorm.DB {
		return h.DB.Where("user_id = ?", userID)
	})
	if !ok {
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"incidents":      incidents,
		"active_count":   activeCount,
		"returned_count": len(incidents),
	})
}

// GetIncident returns one incident owned by the logged-in user.
func (h *IncidentHandler) GetIncident(c *gin.Context) {
	// This gets the authenticated user's ID from the request context.
	userID, ok := getUserIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "User is not authenticated",
		})
		return
	}

	// This converts the incident ID from the URL into a number.
	incidentID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid incident ID",
		})
		return
	}

	// This loads the incident only if it belongs to the logged-in user.
	var incident models.Incident
	if err := h.DB.Preload("Service").Where("id = ? AND user_id = ?", incidentID, userID).First(&incident).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"message": "Incident not found",
			})
			return
		}

		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to get incident",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"incident": incident.WithDuration(h.Now()),
	})
}

// GetServiceIncidents returns incidents for one service owned by the logged-in user.
func (h *IncidentHandler) GetServiceIncidents(c *gin.Context) {
	// This gets the authenticated user's ID from the request context.
	userID, ok := getUserIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": "User is not authenticated",
		})
		return
	}

	// This converts the service ID from the URL into a number.
	serviceID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid service ID",
		})
		return
	}

	// This checks that the requested service belongs to the logged-in user.
	var service models.Service
	if err := h.DB.Where("id = ? AND user_id = ?", serviceID, userID).First(&service).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"message": "Service not found",
			})
			return
		}

		c.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to check service ownership",
		})
		return
	}

	incidents, activeCount, ok := h.listIncidents(c, func() *gorm.DB {
		return h.DB.Where("user_id = ? AND service_id = ?", userID, serviceID)
	})
	if !ok {
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"service_id":     serviceID,
		"incidents":      incidents,
		"active_count":   activeCount,
		"returned_count": len(incidents),
	})
}
