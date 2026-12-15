package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
)

var monitorWidgetOrder = []string{"cpu", "memory", "disk"}

var monitorWidgetSizes = map[string]bool{
	"1x1": true, "2x1": true, "1x2": true, "2x2": true, "full": true,
}

func defaultMonitorWidgets() []database.MonitorWidget {
	items := make([]database.MonitorWidget, 0, len(monitorWidgetOrder))
	for _, id := range monitorWidgetOrder {
		items = append(items, database.MonitorWidget{ID: id, Size: "1x1"})
	}
	return items
}

// normalizeMonitorWidgets requires every built-in metric exactly once. A
// partial layout would silently hide a widget, so clients must submit the full
// ordered set after reordering or resizing one metric.
func normalizeMonitorWidgets(items []database.MonitorWidget) ([]database.MonitorWidget, bool) {
	if len(items) != len(monitorWidgetOrder) {
		return nil, false
	}
	seen := make(map[string]bool, len(items))
	out := make([]database.MonitorWidget, 0, len(items))
	for _, item := range items {
		if seen[item.ID] || !monitorWidgetSizes[item.Size] {
			return nil, false
		}
		known := false
		for _, id := range monitorWidgetOrder {
			if item.ID == id {
				known = true
				break
			}
		}
		if !known {
			return nil, false
		}
		seen[item.ID] = true
		out = append(out, item)
	}
	return out, true
}

func parseMonitorWidgets(raw string) []database.MonitorWidget {
	if raw == "" {
		return defaultMonitorWidgets()
	}
	var items []database.MonitorWidget
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return defaultMonitorWidgets()
	}
	normalized, ok := normalizeMonitorWidgets(items)
	if !ok {
		return defaultMonitorWidgets()
	}
	return normalized
}

type monitorLayoutInput struct {
	Widgets []database.MonitorWidget `json:"widgets"`
}

// UpdateMonitorLayout persists a signed-in user's monitor order and sizes on
// their own dashboard. The dashboard row is created by Get before this route is
// reachable from the home page, so a missing row is reported rather than
// silently creating a second dashboard without the default group.
func (h *DashboardHandler) UpdateMonitorLayout(c *gin.Context) {
	var in monitorLayoutInput
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_monitor_layout"})
		return
	}
	items, ok := normalizeMonitorWidgets(in.Widgets)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_monitor_layout"})
		return
	}
	raw, err := json.Marshal(items)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "monitor_layout_save_failed"})
		return
	}
	uid := c.GetUint("user_id")
	var d database.Dashboard
	if err := h.DB.Where("user_id = ?", uid).First(&d).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "dashboard_not_found"})
		return
	}
	if err := h.DB.Model(&d).Update("monitor_layout", string(raw)).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "monitor_layout_save_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"monitor_widgets": items})
}
