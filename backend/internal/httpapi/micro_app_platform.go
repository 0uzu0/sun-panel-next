package httpapi

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	// Caps keep one user from filling the database through a micro app.
	microAppDataKeyMax     = 100
	microAppDataValueMax   = 16 << 10
	microAppSettingTextMax = 200
	microAppNotesMax       = 200
)

//go:embed micro_app_sdk.js
var microAppSDK []byte

// SDK serves the bridge helper a micro app loads from inside its sandboxed
// frame. It carries no data and requires no session: the privileged half of
// the bridge is the host page, which forwards calls after checking the
// package's declared permissions.
func (h *MicroAppHandler) SDK(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=300")
	c.Data(http.StatusOK, "application/javascript; charset=utf-8", microAppSDK)
}

func microAppHasPermission(pkg database.MicroAppPackage, permission string) bool {
	for _, granted := range decodeMicroAppPermissions(pkg.Permissions) {
		if granted == permission {
			return true
		}
	}
	return false
}

// microAppRequireInstall resolves :id for the requesting user and enforces that
// the package is enabled, installed and enabled for this user, and (when
// permission is not empty) declares that capability. Every failure writes the
// response itself and reports false.
func (h *MicroAppHandler) microAppRequireInstall(c *gin.Context, permission string) (database.MicroAppPackage, database.MicroAppInstallation, bool) {
	var pkg database.MicroAppPackage
	var install database.MicroAppInstallation
	id, ok := parsePositiveID(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_id"})
		return pkg, install, false
	}
	if err := h.DB.Where("id = ? AND enabled = ?", id, true).First(&pkg).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "micro_app_not_found"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_apps_load_failed"})
		}
		return pkg, install, false
	}
	if err := h.DB.Where("user_id = ? AND package_id = ? AND enabled = ?", c.GetUint("user_id"), pkg.ID, true).First(&install).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusForbidden, gin.H{"error": "micro_app_not_installed"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_apps_load_failed"})
		}
		return pkg, install, false
	}
	if permission != "" && !microAppHasPermission(pkg, permission) {
		c.JSON(http.StatusForbidden, gin.H{"error": "micro_app_permission_denied"})
		return pkg, install, false
	}
	return pkg, install, true
}

// decodeMicroAppSettingValues decodes the stored per-user overrides. A
// malformed column degrades to "no overrides" so the manifest defaults win
// instead of breaking the whole app.
func decodeMicroAppSettingValues(raw string) map[string]json.RawMessage {
	values := map[string]json.RawMessage{}
	if strings.TrimSpace(raw) == "" {
		return values
	}
	if err := json.Unmarshal([]byte(raw), &values); err != nil || values == nil {
		return map[string]json.RawMessage{}
	}
	return values
}

// microAppMergedSettings returns the effective per-user settings: every key of
// the manifest schema, with the user's override when present and the schema
// default otherwise. Keys outside the schema are never returned.
func microAppMergedSettings(pkg database.MicroAppPackage, install database.MicroAppInstallation) map[string]json.RawMessage {
	specs := decodeMicroAppSettings(pkg.Settings)
	values := make(map[string]json.RawMessage, len(specs))
	overrides := decodeMicroAppSettingValues(install.Settings)
	for _, spec := range specs {
		if value, ok := overrides[spec.Key]; ok && validateMicroAppSettingValue(spec, value) {
			values[spec.Key] = value
			continue
		}
		values[spec.Key] = spec.Default
	}
	return values
}

func validateMicroAppSettingValue(spec microAppSettingSpec, raw json.RawMessage) bool {
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return false
	}
	switch spec.Type {
	case "string":
		var value string
		return json.Unmarshal(raw, &value) == nil && len([]rune(value)) <= microAppSettingTextMax
	case "number":
		var value float64
		return json.Unmarshal(raw, &value) == nil
	case "boolean":
		var value bool
		return json.Unmarshal(raw, &value) == nil
	case "select":
		var value string
		if json.Unmarshal(raw, &value) != nil {
			return false
		}
		for _, option := range spec.Options {
			if option == value {
				return true
			}
		}
		return false
	}
	return false
}

// ListData returns every key/value pair the current user stored for this
// package. Values stay raw JSON so the bridge can hand back numbers, booleans
// and objects typed the way the app wrote them.
func (h *MicroAppHandler) ListData(c *gin.Context) {
	pkg, _, ok := h.microAppRequireInstall(c, "micro_app.storage")
	if !ok {
		return
	}
	var rows []database.MicroAppData
	if err := h.DB.Where("user_id = ? AND package_id = ?", c.GetUint("user_id"), pkg.ID).Order("`key` asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_data_load_failed"})
		return
	}
	items := make(map[string]json.RawMessage, len(rows))
	for _, row := range rows {
		value := json.RawMessage(row.Value)
		if !json.Valid(value) {
			encoded, err := json.Marshal(row.Value)
			if err != nil {
				continue
			}
			value = encoded
		}
		items[row.Key] = value
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

type microAppDataInput struct {
	Value json.RawMessage `json:"value"`
}

// SetData creates or replaces one key. The (user, package, key) triple is
// unique, so a second package of the same author can never write into this
// app's storage and two users of one package stay isolated.
func (h *MicroAppHandler) SetData(c *gin.Context) {
	pkg, _, ok := h.microAppRequireInstall(c, "micro_app.storage")
	if !ok {
		return
	}
	key := c.Param("key")
	if !microAppSettingKeyPattern.MatchString(key) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_data_key"})
		return
	}
	var input microAppDataInput
	if err := c.ShouldBindJSON(&input); err != nil || len(input.Value) == 0 || !json.Valid(input.Value) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	if len(input.Value) > microAppDataValueMax {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "micro_app_data_too_large"})
		return
	}
	userID := c.GetUint("user_id")
	var row database.MicroAppData
	err := h.DB.Where("user_id = ? AND package_id = ? AND `key` = ?", userID, pkg.ID, key).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		var count int64
		if err := h.DB.Model(&database.MicroAppData{}).Where("user_id = ? AND package_id = ?", userID, pkg.ID).Count(&count).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_data_save_failed"})
			return
		}
		if count >= microAppDataKeyMax {
			c.JSON(http.StatusConflict, gin.H{"error": "micro_app_data_limit"})
			return
		}
		row = database.MicroAppData{UserID: userID, PackageID: pkg.ID, Key: key, Value: string(input.Value)}
		if err := h.DB.Create(&row).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_data_save_failed"})
			return
		}
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_data_save_failed"})
		return
	} else if err := h.DB.Model(&row).Update("value", string(input.Value)).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_data_save_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"key": key, "value": input.Value}})
}

func (h *MicroAppHandler) DeleteData(c *gin.Context) {
	pkg, _, ok := h.microAppRequireInstall(c, "micro_app.storage")
	if !ok {
		return
	}
	key := c.Param("key")
	if !microAppSettingKeyPattern.MatchString(key) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_data_key"})
		return
	}
	result := h.DB.Where("user_id = ? AND package_id = ? AND `key` = ?", c.GetUint("user_id"), pkg.ID, key).Delete(&database.MicroAppData{})
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_data_delete_failed"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "micro_app_data_not_found"})
		return
	}
	c.Status(http.StatusNoContent)
}

// Settings returns the schema and the effective values of the current user.
func (h *MicroAppHandler) Settings(c *gin.Context) {
	pkg, install, ok := h.microAppRequireInstall(c, "")
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"schema": decodeMicroAppSettings(pkg.Settings),
		"values": microAppMergedSettings(pkg, install),
	}})
}

type microAppSettingsInput struct {
	Values map[string]json.RawMessage `json:"values"`
}

// UpdateSettings validates overrides against the manifest schema and stores
// them on the installation. Unknown keys are rejected rather than ignored so a
// typo in a package is visible.
func (h *MicroAppHandler) UpdateSettings(c *gin.Context) {
	pkg, install, ok := h.microAppRequireInstall(c, "")
	if !ok {
		return
	}
	var input microAppSettingsInput
	if err := c.ShouldBindJSON(&input); err != nil || len(input.Values) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	byKey := map[string]microAppSettingSpec{}
	for _, spec := range decodeMicroAppSettings(pkg.Settings) {
		byKey[spec.Key] = spec
	}
	overrides := decodeMicroAppSettingValues(install.Settings)
	for key, value := range input.Values {
		spec, known := byKey[key]
		if !known || !validateMicroAppSettingValue(spec, value) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_setting", "key": key})
			return
		}
		overrides[key] = value
	}
	encoded, err := json.Marshal(overrides)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_settings_save_failed"})
		return
	}
	if err := h.DB.Model(&install).Update("settings", string(encoded)).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_settings_save_failed"})
		return
	}
	install.Settings = string(encoded)
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"values": microAppMergedSettings(pkg, install)}})
}

// PlatformNotes exposes the current user's quick notes to a package that
// declared notes.read.
func (h *MicroAppHandler) PlatformNotes(c *gin.Context) {
	if _, _, ok := h.microAppRequireInstall(c, "notes.read"); !ok {
		return
	}
	var notes []database.QuickNote
	if err := h.DB.Where("user_id = ?", c.GetUint("user_id")).Order("updated_at desc, id desc").Limit(microAppNotesMax).Find(&notes).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "notes_load_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": notes})
}

// PlatformDashboard exposes the current user's dashboard to a package that
// declared dashboard.read.
func (h *MicroAppHandler) PlatformDashboard(c *gin.Context) {
	if _, _, ok := h.microAppRequireInstall(c, "dashboard.read"); !ok {
		return
	}
	uid := c.GetUint("user_id")
	var d database.Dashboard
	err := h.DB.Where("user_id = ?", uid).Order("sort_order asc, id asc").
		Preload("Groups", func(q *gorm.DB) *gorm.DB { return q.Where("user_id = ?", uid).Order("sort_order asc, id asc") }).
		Preload("Groups.Cards", func(q *gorm.DB) *gorm.DB { return q.Where("user_id = ?", uid).Order("sort_order asc, id asc") }).
		First(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"groups": []database.DashboardGroup{}}})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "dashboard_load_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": d})
}
