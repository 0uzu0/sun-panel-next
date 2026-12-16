package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AppHandler struct {
	DB      *gorm.DB
	started time.Time
}

type appDefinition struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Icon        string   `json:"icon"`
	Version     string   `json:"version"`
	Category    string   `json:"category"`
	Permissions []string `json:"permissions"`
	BuiltIn     bool     `json:"built_in"`
}

var builtInApps = []appDefinition{
	{Key: "clock", Name: "时钟", Description: "显示本地时间与日期", Icon: "clock", Version: "1.0.0", Category: "工具", Permissions: []string{}, BuiltIn: true},
	{Key: "system-status", Name: "系统状态", Description: "查看服务与当前运行环境资源状态", Icon: "activity", Version: "1.0.0", Category: "系统", Permissions: []string{"system.read"}, BuiltIn: true},
	{Key: "quick-notes", Name: "便签", Description: "记录临时文本内容", Icon: "notebook-pen", Version: "1.0.0", Category: "效率", Permissions: []string{}, BuiltIn: true},
	{Key: "search", Name: "网页搜索", Description: "配置常用搜索引擎", Icon: "search", Version: "1.0.0", Category: "工具", Permissions: []string{}, BuiltIn: true},
}

func (h *AppHandler) List(c *gin.Context) {
	uid := c.GetUint("user_id")
	var installed []database.AppInstallation
	if err := h.DB.Where("user_id = ?", uid).Find(&installed).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "apps_load_failed"})
		return
	}
	byKey := make(map[string]database.AppInstallation, len(installed))
	for _, item := range installed {
		byKey[item.AppKey] = item
	}
	out := make([]gin.H, 0, len(builtInApps))
	for _, app := range builtInApps {
		item, ok := byKey[app.Key]
		config := map[string]any{}
		if ok && item.Config != "" {
			_ = json.Unmarshal([]byte(item.Config), &config)
		}
		out = append(out, gin.H{"app": app, "installed": ok, "enabled": ok && item.Enabled, "config": config})
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

func (h *AppHandler) Install(c *gin.Context) {
	uid := c.GetUint("user_id")
	key := c.Param("key")
	if !knownBuiltInApp(key) {
		c.JSON(http.StatusNotFound, gin.H{"error": "app_not_found"})
		return
	}
	item := database.AppInstallation{UserID: uid, AppKey: key, Enabled: true, Config: "{}"}
	if err := h.DB.Where("user_id = ? AND app_key = ?", uid, key).FirstOrCreate(&item).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "app_install_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func (h *AppHandler) Uninstall(c *gin.Context) {
	result := h.DB.Where("user_id = ? AND app_key = ?", c.GetUint("user_id"), c.Param("key")).Delete(&database.AppInstallation{})
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "app_uninstall_failed"})
		return
	}
	c.Status(http.StatusNoContent)
}

type appConfigInput struct {
	Enabled *bool           `json:"enabled"`
	Config  json.RawMessage `json:"config"`
}

func (h *AppHandler) Update(c *gin.Context) {
	var input appConfigInput
	if err := c.ShouldBindJSON(&input); err != nil || (input.Enabled == nil && len(input.Config) == 0) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	key := c.Param("key")
	if !knownBuiltInApp(key) {
		c.JSON(http.StatusNotFound, gin.H{"error": "app_not_found"})
		return
	}
	updates := map[string]any{}
	if input.Enabled != nil {
		updates["enabled"] = *input.Enabled
	}
	if len(input.Config) > 0 {
		var value map[string]any
		if err := json.Unmarshal(input.Config, &value); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_config"})
			return
		}
		encoded, _ := json.Marshal(value)
		updates["config"] = string(encoded)
	}
	var item database.AppInstallation
	err := h.DB.Where("user_id = ? AND app_key = ?", c.GetUint("user_id"), key).First(&item).Error
	if err == gorm.ErrRecordNotFound {
		c.JSON(http.StatusNotFound, gin.H{"error": "app_not_installed"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "app_load_failed"})
		return
	}
	if err := h.DB.Model(&item).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "app_update_failed"})
		return
	}
	c.Status(http.StatusNoContent)
}

func knownBuiltInApp(key string) bool {
	for _, app := range builtInApps {
		if app.Key == key {
			return true
		}
	}
	return false
}

func (h *AppHandler) SystemStatus(c *gin.Context) {
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	uptime := time.Since(h.started).Round(time.Second).String()
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"service":            "sun-panel-next",
		"status":             "ok",
		"uptime":             uptime,
		"go_version":         runtime.Version(),
		"goroutines":         runtime.NumGoroutine(),
		"memory_alloc_bytes": memory.Alloc,
		"memory_sys_bytes":   memory.Sys,
		"host_metrics":       collectHostMetrics(),
		"timestamp":          time.Now().UTC(),
	}})
}

func (h *AppHandler) Settings(c *gin.Context) {
	var settings []database.SystemSetting
	if err := h.DB.Order("`key` asc").Find(&settings).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "settings_load_failed"})
		return
	}
	out := map[string]any{}
	for key, definition := range settingDefinitions {
		if definition.kind == settingKindBool {
			out[key] = definition.defaultValue == "true"
		} else {
			out[key] = definition.defaultValue
		}
	}
	for _, item := range settings {
		definition, ok := settingDefinitions[item.Key]
		if !ok {
			continue
		}
		if definition.kind == settingKindBool {
			out[item.Key] = strings.EqualFold(item.Value, "true")
		} else {
			out[item.Key] = item.Value
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

type settingInput struct {
	Value json.RawMessage `json:"value"`
}

const defaultSiteTitle = "Sun-Panel"

type settingKind uint8

const (
	settingKindBool settingKind = iota
	settingKindString
)

// settingDefinitions is the single registry for writable system settings.
// Adding a setting only requires an entry here (plus its UI and validator).
// A public setting with a defaultValue is exposed by PublicSettings.
type settingDefinition struct {
	kind         settingKind
	public       bool
	defaultValue string
}

var settingDefinitions = map[string]settingDefinition{
	"public_access_enabled":    {kind: settingKindBool},
	"micro_app_upload_enabled": {kind: settingKindBool},
	"site_title":               {kind: settingKindString, public: true, defaultValue: defaultSiteTitle},
	"site_logo_url":            {kind: settingKindString, public: true, defaultValue: ""},
	"show_site_logo":           {kind: settingKindBool, public: true, defaultValue: "true"},
	"show_site_title":          {kind: settingKindBool, public: true, defaultValue: "true"},
	"wallpaper_type":           {kind: settingKindString, public: true, defaultValue: "none"},
	"wallpaper_url":            {kind: settingKindString, public: true, defaultValue: ""},
	"wallpaper_scrim":          {kind: settingKindString, public: true, defaultValue: "70"},
}

var gradientWallpaperPresets = map[string]bool{
	"aurora": true,
	"sunset": true,
	"ocean":  true,
	"forest": true,
}

// normalizeSettingValue validates and canonicalises the stored representation
// of a setting. It returns the error code to report, or "" when the value is
// acceptable.
func normalizeSettingValue(key string, raw json.RawMessage) (string, string) {
	definition, ok := settingDefinitions[key]
	if !ok {
		return "", "setting_not_found"
	}
	if definition.kind == settingKindBool {
		var value bool
		if err := json.Unmarshal(raw, &value); err != nil {
			return "", "invalid_request"
		}
		if value {
			return "true", ""
		}
		return "false", ""
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", "invalid_request"
	}
	value = strings.TrimSpace(value)
	switch key {
	case "site_title":
		if utf8.RuneCountInString(value) > 40 {
			return "", "invalid_setting_value"
		}
	case "wallpaper_type":
		if value != "" && value != "none" && value != "image" && value != "gradient" {
			return "", "invalid_setting_value"
		}
		if value == "" {
			value = "none"
		}
	case "wallpaper_url":
		if len(value) > 2048 {
			return "", "invalid_setting_value"
		}
		if value != "" {
			lower := strings.ToLower(value)
			isURL := strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
			if !isURL && !gradientWallpaperPresets[value] && !isSameOriginUploadPath(value, wallpaperURLPrefix) {
				return "", "invalid_setting_value"
			}
		}
	case "wallpaper_scrim":
		scrim, err := strconv.Atoi(value)
		if err != nil || scrim < 0 || scrim > 80 {
			return "", "invalid_setting_value"
		}
		value = strconv.Itoa(scrim)
	case "site_logo_url":
		if len(value) > 2048 {
			return "", "invalid_setting_value"
		}
		if value != "" {
			lower := strings.ToLower(value)
			isURL := strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
			if !isURL && !isSameOriginUploadPath(value, "/api/v1/uploads/") {
				return "", "invalid_setting_value"
			}
		}
	}
	return value, ""
}

// isSameOriginUploadPath accepts only a path into the local upload store so a
// logo or wallpaper can point at an uploaded file without widening the URL
// policy to arbitrary relative paths.
func isSameOriginUploadPath(value, prefix string) bool {
	return strings.HasPrefix(value, prefix) && !strings.Contains(value, "..")
}

// PublicSettings exposes the non-sensitive appearance settings that any
// visitor needs to render the page (including the anonymous public dashboard).
func (h *AppHandler) PublicSettings(c *gin.Context) {
	appearance := map[string]string{}
	keys := make([]string, 0, len(settingDefinitions))
	for key, definition := range settingDefinitions {
		if !definition.public {
			continue
		}
		appearance[key] = definition.defaultValue
		keys = append(keys, key)
	}
	var settings []database.SystemSetting
	if err := h.DB.Where("`key` IN ?", keys).Find(&settings).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "settings_load_failed"})
		return
	}
	for _, item := range settings {
		if _, ok := appearance[item.Key]; ok {
			appearance[item.Key] = item.Value
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": appearance})
}

func (h *AppHandler) UpdateSetting(c *gin.Context) {
	key := c.Param("key")
	if _, ok := settingDefinitions[key]; !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "setting_not_found"})
		return
	}
	var input settingInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	value, code := normalizeSettingValue(key, input.Value)
	if code != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": code})
		return
	}
	var setting database.SystemSetting
	if err := h.DB.Where("`key` = ?", key).First(&setting).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "setting_update_failed"})
			return
		}
		setting = database.SystemSetting{Key: key, Value: value}
		if err := h.DB.Create(&setting).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "setting_update_failed"})
			return
		}
	} else if err := h.DB.Model(&setting).Updates(map[string]any{"value": value, "updated_at": time.Now().UTC()}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "setting_update_failed"})
		return
	}
	setting.Value = value
	if !auditOK(c, h.DB, "system.setting.update", key+"="+value) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": setting})
}
