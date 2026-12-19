package httpapi

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	microAppUploadLimit   = int64(10 << 20)
	microAppRequestLimit  = microAppUploadLimit + (1 << 20)
	microAppExpandedLimit = int64(20 << 20)
	microAppFileLimit     = int64(2 << 20)
	microAppFileCount     = 100
	// Declarative manifest limits. Every value is a rune count so multi-byte
	// text (emoji icons, CJK author names) is measured the way an author sees it.
	microAppDefaultSize   = "1x1"
	microAppDefaultEntry  = "index.html"
	microAppPermissionMax = 8
	microAppNetworkMax    = 20
	microAppNetworkLen    = 200
	microAppManifestV2Max = 2
	microAppFormsMax      = 2
	microAppSettingsMax   = 12
	microAppSettingKeyLen = 40
	microAppSettingLabel  = 80
	microAppSettingOptMax = 20
	microAppIconMax       = 64
	microAppAuthorMax     = 120
	microAppHomepageMax   = 500
	// Error codes returned for a manifest that cannot be accepted as declared.
	microAppErrorManifest      = "invalid_micro_app_manifest"
	microAppErrorPlatformOlder = "micro_app_requires_newer_platform"
)

var microAppKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,79}$`)
var microAppVersionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([+-][a-zA-Z0-9.-]+)?$`)
var microAppNetworkPattern = regexp.MustCompile(`^(\*\.)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*(:[0-9]{1,5})?$`)

// microAppSizes is the closed set of dashboard grid footprints a package may
// request; anything else would break the front-end layout.
var microAppSizes = map[string]struct{}{
	"1x1": {}, "2x1": {}, "1x2": {}, "2x2": {}, "2x4": {}, "full": {},
}

// microAppPermissionWhitelist is the closed set of platform capabilities a
// package may declare. A manifest asking for anything else is rejected instead
// of being silently granted.
var microAppPermissionWhitelist = map[string]struct{}{
	"dashboard.read":    {},
	"notes.read":        {},
	"notes.write":       {},
	"micro_app.storage": {},
	"network":           {},
}

// microAppForms is the closed set of host surfaces a v2 manifest can declare.
// "widget" renders in the dashboard grid; "page" is the full-app surface.
var microAppForms = map[string]struct{}{"widget": {}, "page": {}}

// microAppSettingTypes is the closed set of setting types a v2 manifest may
// declare for its per-user configuration schema.
var microAppSettingTypes = map[string]struct{}{"string": {}, "number": {}, "boolean": {}, "select": {}}

var microAppSettingKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

// microAppSettingSpec is one entry of the manifest v2 settings schema. Default
// stays raw JSON so each declared type keeps its JSON representation.
type microAppSettingSpec struct {
	Key     string          `json:"key"`
	Label   string          `json:"label"`
	Type    string          `json:"type"`
	Default json.RawMessage `json:"default,omitempty"`
	Options []string        `json:"options,omitempty"`
}

type MicroAppHandler struct {
	DB          *gorm.DB
	StorageDir  string
	AssetOrigin string
}
type microAppManifest struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Size        string   `json:"size"`
	Entry       string   `json:"entry"`
	Icon        string   `json:"icon"`
	Author      string   `json:"author"`
	Homepage    string   `json:"homepage"`
	Permissions []string `json:"permissions"`
	// NetworkDomains lists the hosts reachable through the platform network
	// proxy. It is only accepted together with the "network" permission.
	NetworkDomains []string `json:"network_domains"`
	// MinPlatformVersion gates a package on the running platform release.
	MinPlatformVersion string `json:"min_platform_version"`
	// Manifest v2 (manifest_version: 2) declarative surface. A v1 manifest
	// must leave these empty and keeps its historical behaviour.
	ManifestVersion int                   `json:"manifest_version"`
	Forms           []string              `json:"forms"`
	Sizes           []string              `json:"sizes"`
	Settings        []microAppSettingSpec `json:"settings"`
}
type microAppOutput struct {
	ID                  uint                       `json:"id"`
	Key                 string                     `json:"key"`
	Name                string                     `json:"name"`
	Version             string                     `json:"version"`
	Description         string                     `json:"description"`
	SHA256              string                     `json:"sha256"`
	Enabled             bool                       `json:"enabled"`
	Installed           bool                       `json:"installed"`
	InstallationEnabled bool                       `json:"installation_enabled"`
	CreatedAt           time.Time                  `json:"created_at"`
	Size                string                     `json:"size"`
	Entry               string                     `json:"entry"`
	Icon                string                     `json:"icon"`
	Author              string                     `json:"author"`
	Homepage            string                     `json:"homepage"`
	Permissions         []string                   `json:"permissions"`
	NetworkDomains      []string                   `json:"network_domains"`
	ManifestVersion     int                        `json:"manifest_version"`
	Forms               []string                   `json:"forms"`
	Sizes               []string                   `json:"sizes"`
	Settings            []microAppSettingSpec      `json:"settings"`
	SettingsValues      map[string]json.RawMessage `json:"settings_values,omitempty"`
}

// microAppPackageOutput is the admin-facing row view: the stored package with
// the permission list decoded back into an array. StoragePath stays json:"-" on
// the model and is never copied here.
type microAppPackageOutput struct {
	ID              uint                  `json:"id"`
	Key             string                `json:"key"`
	Name            string                `json:"name"`
	Version         string                `json:"version"`
	Description     string                `json:"description"`
	SHA256          string                `json:"sha256"`
	Enabled         bool                  `json:"enabled"`
	UploadedBy      uint                  `json:"uploaded_by"`
	CreatedAt       time.Time             `json:"created_at"`
	UpdatedAt       time.Time             `json:"updated_at"`
	Size            string                `json:"size"`
	Entry           string                `json:"entry"`
	Icon            string                `json:"icon"`
	Author          string                `json:"author"`
	Homepage        string                `json:"homepage"`
	Permissions     []string              `json:"permissions"`
	NetworkDomains  []string              `json:"network_domains"`
	ManifestVersion int                   `json:"manifest_version"`
	Forms           []string              `json:"forms"`
	Sizes           []string              `json:"sizes"`
	Settings        []microAppSettingSpec `json:"settings"`
}

// decodeMicroAppPermissions turns the stored JSON array string into a slice. A
// malformed or empty column degrades to an empty array so one bad row cannot
// break the whole listing.
func decodeMicroAppPermissions(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var permissions []string
	if err := json.Unmarshal([]byte(raw), &permissions); err != nil || permissions == nil {
		return []string{}
	}
	return permissions
}

// decodeMicroAppNetworkDomains turns the stored JSON array of proxy hosts back
// into a slice. A malformed column degrades to an empty list: without domains
// the network permission simply has nothing to reach.
func decodeMicroAppNetworkDomains(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var domains []string
	if err := json.Unmarshal([]byte(raw), &domains); err != nil || domains == nil {
		return []string{}
	}
	return domains
}
func newMicroAppPackageOutput(pkg database.MicroAppPackage) microAppPackageOutput {
	manifestVersion := pkg.ManifestVersion
	if manifestVersion < 1 {
		manifestVersion = 1
	}
	return microAppPackageOutput{
		ID: pkg.ID, Key: pkg.Key, Name: pkg.Name, Version: pkg.Version, Description: pkg.Description,
		SHA256: pkg.SHA256, Enabled: pkg.Enabled, UploadedBy: pkg.UploadedBy,
		CreatedAt: pkg.CreatedAt, UpdatedAt: pkg.UpdatedAt,
		Size: pkg.Size, Entry: pkg.Entry, Icon: pkg.Icon, Author: pkg.Author,
		Homepage: pkg.Homepage, Permissions: decodeMicroAppPermissions(pkg.Permissions),
		NetworkDomains:  decodeMicroAppNetworkDomains(pkg.NetworkDomains),
		ManifestVersion: manifestVersion,
		Forms:           decodeMicroAppStringList(pkg.Forms, []string{"widget"}),
		Sizes:           decodeMicroAppStringList(pkg.Sizes, []string{pkg.Size}),
		Settings:        decodeMicroAppSettings(pkg.Settings),
	}
}

// decodeMicroAppStringList turns a stored JSON string array back into a slice,
// falling back to the legacy v1 defaults when the column is empty or malformed.
func decodeMicroAppStringList(raw string, fallback []string) []string {
	if strings.TrimSpace(raw) == "" {
		return fallback
	}
	var values []string
	if err := json.Unmarshal([]byte(raw), &values); err != nil || len(values) == 0 {
		return fallback
	}
	return values
}

func decodeMicroAppSettings(raw string) []microAppSettingSpec {
	if strings.TrimSpace(raw) == "" {
		return []microAppSettingSpec{}
	}
	var settings []microAppSettingSpec
	if err := json.Unmarshal([]byte(raw), &settings); err != nil || settings == nil {
		return []microAppSettingSpec{}
	}
	return settings
}

// normalizeMicroAppForms applies the v2 form defaults and validates the closed
// set of host surfaces.
func normalizeMicroAppForms(forms []string) ([]string, bool) {
	if len(forms) == 0 {
		return []string{"widget"}, true
	}
	if len(forms) > microAppFormsMax {
		return nil, false
	}
	out := make([]string, 0, len(forms))
	seen := make(map[string]struct{}, len(forms))
	for _, form := range forms {
		name := strings.TrimSpace(form)
		if _, ok := microAppForms[name]; !ok {
			return nil, false
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out, true
}

// normalizeMicroAppSizes validates the v2 footprint list. The manifest default
// size is always part of the list so a v1-style consumer still has a size.
func normalizeMicroAppSizes(sizes []string, primary string) ([]string, bool) {
	if len(sizes) == 0 {
		return []string{primary}, true
	}
	if len(sizes) > len(microAppSizes) {
		return nil, false
	}
	out := make([]string, 0, len(sizes))
	seen := make(map[string]struct{}, len(sizes))
	for _, size := range sizes {
		name := strings.TrimSpace(size)
		if _, ok := microAppSizes[name]; !ok {
			return nil, false
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	if _, ok := seen[primary]; !ok {
		return nil, false
	}
	return out, true
}

// normalizeMicroAppSettings validates the declarative settings schema: unique
// keys, closed value types, and a default matching the declared type (or one
// the author could have meant: "" / 0 / false / first option).
func normalizeMicroAppSettings(settings []microAppSettingSpec) ([]microAppSettingSpec, bool) {
	if len(settings) == 0 {
		return []microAppSettingSpec{}, true
	}
	if len(settings) > microAppSettingsMax {
		return nil, false
	}
	out := make([]microAppSettingSpec, 0, len(settings))
	seen := make(map[string]struct{}, len(settings))
	for _, raw := range settings {
		key := strings.TrimSpace(raw.Key)
		if !microAppSettingKeyPattern.MatchString(key) {
			return nil, false
		}
		if _, dup := seen[key]; dup {
			return nil, false
		}
		seen[key] = struct{}{}
		label := strings.TrimSpace(raw.Label)
		if label == "" {
			label = key
		}
		if len([]rune(label)) > microAppSettingLabel {
			return nil, false
		}
		kind := strings.TrimSpace(raw.Type)
		if _, ok := microAppSettingTypes[kind]; !ok {
			return nil, false
		}
		spec := microAppSettingSpec{Key: key, Label: label, Type: kind}
		value := bytes.TrimSpace(raw.Default)
		if len(value) > 0 && string(value) == "null" {
			return nil, false
		}
		switch kind {
		case "string":
			var text string
			if len(value) == 0 {
				value = json.RawMessage(`""`)
			} else if err := json.Unmarshal(value, &text); err != nil || len([]rune(text)) > 200 {
				return nil, false
			}
		case "number":
			var number float64
			if len(value) == 0 {
				value = json.RawMessage(`0`)
			} else if err := json.Unmarshal(value, &number); err != nil {
				return nil, false
			}
		case "boolean":
			var flag bool
			if len(value) == 0 {
				value = json.RawMessage(`false`)
			} else if err := json.Unmarshal(value, &flag); err != nil {
				return nil, false
			}
		case "select":
			if len(raw.Options) == 0 || len(raw.Options) > microAppSettingOptMax {
				return nil, false
			}
			options := make([]string, 0, len(raw.Options))
			seenOptions := make(map[string]struct{}, len(raw.Options))
			for _, option := range raw.Options {
				text := strings.TrimSpace(option)
				if text == "" || len([]rune(text)) > 120 {
					return nil, false
				}
				if _, dup := seenOptions[text]; dup {
					continue
				}
				seenOptions[text] = struct{}{}
				options = append(options, text)
			}
			spec.Options = options
			var text string
			if len(value) == 0 {
				encoded, err := json.Marshal(options[0])
				if err != nil {
					return nil, false
				}
				value = encoded
			} else if err := json.Unmarshal(value, &text); err != nil {
				return nil, false
			}
			if _, ok := seenOptions[text]; !ok {
				return nil, false
			}
		}
		spec.Default = value
		out = append(out, spec)
	}
	return out, true
}

// normalizeMicroAppSurface applies the manifest version rules. v1 manifests
// must not declare the v2 fields and receive the historical defaults; v2
// manifests get their declarative surface validated.
func normalizeMicroAppSurface(manifest *microAppManifest) bool {
	switch manifest.ManifestVersion {
	case 0, 1:
		if len(manifest.Forms) > 0 || len(manifest.Sizes) > 0 || len(manifest.Settings) > 0 {
			return false
		}
		manifest.ManifestVersion = 1
		manifest.Forms = []string{"widget"}
		manifest.Sizes = []string{manifest.Size}
		manifest.Settings = []microAppSettingSpec{}
	case microAppManifestV2Max:
		forms, ok := normalizeMicroAppForms(manifest.Forms)
		if !ok {
			return false
		}
		sizes, ok := normalizeMicroAppSizes(manifest.Sizes, manifest.Size)
		if !ok {
			return false
		}
		settings, ok := normalizeMicroAppSettings(manifest.Settings)
		if !ok {
			return false
		}
		manifest.Forms, manifest.Sizes, manifest.Settings = forms, sizes, settings
	default:
		return false
	}
	return true
}

// microAppVersion is a parsed x.y.z triple; missing segments are zero.
type microAppVersion [3]int

// parseMicroAppVersion accepts x.y.z with at most three numeric segments,
// treating absent segments as 0 and ignoring any pre-release or build suffix
// ("1.1.0-beta.2" parses as 1.1.0). It reports false for anything else.
func parseMicroAppVersion(value string) (microAppVersion, bool) {
	var version microAppVersion
	value = strings.TrimSpace(value)
	if cut := strings.IndexAny(value, "-+"); cut >= 0 {
		value = value[:cut]
	}
	if value == "" {
		return version, false
	}
	segments := strings.Split(value, ".")
	if len(segments) > 3 {
		return version, false
	}
	for index, segment := range segments {
		if segment == "" {
			return version, false
		}
		for _, char := range segment {
			if char < '0' || char > '9' {
				return version, false
			}
		}
		number, err := strconv.Atoi(segment)
		if err != nil {
			return version, false
		}
		version[index] = number
	}
	return version, true
}

// compareMicroAppVersion returns -1, 0 or 1 when a is older than, equal to or
// newer than b.
func compareMicroAppVersion(a, b microAppVersion) int {
	for index := 0; index < 3; index++ {
		if a[index] != b[index] {
			if a[index] < b[index] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// safeMicroAppEntry reports whether value is a package-relative path that stays
// inside the extracted tree.
func safeMicroAppEntry(value string) bool {
	if value == "" || strings.HasPrefix(value, "/") || strings.Contains(value, "\\") || strings.Contains(value, "..") {
		return false
	}
	clean := path.Clean(value)
	return clean == value && clean != "." && !strings.HasPrefix(clean, "../")
}

// validMicroAppHomepage accepts only absolute http/https URLs.
func validMicroAppHomepage(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		return false
	}
	return (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

// normalizeMicroAppManifest validates the optional capability declarations,
// applies the documented defaults and returns the values persisted on the
// package row. entryExists reports whether the extracted archive really ships
// the declared entry file. The second return value is the error code to send
// back, empty when the manifest is acceptable.
func normalizeMicroAppManifest(manifest microAppManifest, entryExists func(string) bool) (microAppManifest, string) {
	if !microAppKeyPattern.MatchString(manifest.Key) ||
		!microAppVersionPattern.MatchString(manifest.Version) ||
		strings.TrimSpace(manifest.Name) == "" ||
		len([]rune(manifest.Name)) > 120 ||
		len([]rune(manifest.Description)) > 500 {
		return manifest, microAppErrorManifest
	}
	size := strings.TrimSpace(manifest.Size)
	if size == "" {
		size = microAppDefaultSize
	}
	if _, ok := microAppSizes[size]; !ok {
		return manifest, microAppErrorManifest
	}
	manifest.Size = size
	entry := strings.TrimSpace(manifest.Entry)
	if entry == "" {
		entry = microAppDefaultEntry
	}
	if !safeMicroAppEntry(entry) || (entryExists != nil && !entryExists(entry)) {
		return manifest, microAppErrorManifest
	}
	manifest.Entry = entry
	if len([]rune(manifest.Icon)) > microAppIconMax ||
		len([]rune(manifest.Author)) > microAppAuthorMax ||
		len([]rune(manifest.Homepage)) > microAppHomepageMax {
		return manifest, microAppErrorManifest
	}
	if manifest.Homepage != "" && !validMicroAppHomepage(manifest.Homepage) {
		return manifest, microAppErrorManifest
	}
	// Deduplicate first, then enforce the cap, so a manifest repeating the same
	// capability eight times still fits.
	permissions := make([]string, 0, len(manifest.Permissions))
	seen := make(map[string]struct{}, len(manifest.Permissions))
	for _, permission := range manifest.Permissions {
		name := strings.TrimSpace(permission)
		if _, ok := microAppPermissionWhitelist[name]; !ok {
			return manifest, microAppErrorManifest
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		permissions = append(permissions, name)
	}
	if len(permissions) > microAppPermissionMax {
		return manifest, microAppErrorManifest
	}
	manifest.Permissions = permissions
	// Network domains are only meaningful with the network permission and are
	// validated against a strict host pattern so a malformed list cannot widen
	// the proxy target set.
	_, wantsNetwork := seen["network"]
	domains := make([]string, 0, len(manifest.NetworkDomains))
	domainSeen := make(map[string]struct{}, len(manifest.NetworkDomains))
	for _, domain := range manifest.NetworkDomains {
		name := strings.ToLower(strings.TrimSpace(domain))
		if name == "" {
			continue
		}
		if !wantsNetwork || len(name) > microAppNetworkLen || !microAppNetworkPattern.MatchString(name) {
			return manifest, microAppErrorManifest
		}
		if _, ok := domainSeen[name]; ok {
			continue
		}
		domainSeen[name] = struct{}{}
		domains = append(domains, name)
	}
	if len(domains) > microAppNetworkMax {
		return manifest, microAppErrorManifest
	}
	manifest.NetworkDomains = domains
	if !normalizeMicroAppSurface(&manifest) {
		return manifest, microAppErrorManifest
	}
	if manifest.MinPlatformVersion != "" {
		required, ok := parseMicroAppVersion(manifest.MinPlatformVersion)
		if !ok {
			return manifest, microAppErrorManifest
		}
		// Unstamped local builds report "dev": skip the gate instead of blocking
		// every package on a version that cannot be compared.
		if current, ok := parseMicroAppVersion(Version); ok && compareMicroAppVersion(required, current) > 0 {
			return manifest, microAppErrorPlatformOlder
		}
	}
	return manifest, ""
}

func (h *MicroAppHandler) uploadEnabled() bool {
	var setting database.SystemSetting
	return h.DB.Where("`key` = ?", "micro_app_upload_enabled").First(&setting).Error == nil && strings.EqualFold(setting.Value, "true")
}
func (h *MicroAppHandler) AdminList(c *gin.Context) {
	var packages []database.MicroAppPackage
	if err := h.DB.Order("`key` asc, version desc").Find(&packages).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_apps_load_failed"})
		return
	}
	out := make([]microAppPackageOutput, 0, len(packages))
	for _, pkg := range packages {
		out = append(out, newMicroAppPackageOutput(pkg))
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}
func (h *MicroAppHandler) List(c *gin.Context) {
	var packages []database.MicroAppPackage
	if err := h.DB.Where("enabled = ?", true).Order("`key` asc, version desc").Find(&packages).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_apps_load_failed"})
		return
	}
	out := make([]microAppOutput, 0, len(packages))
	for _, pkg := range packages {
		var installation database.MicroAppInstallation
		err := h.DB.Where("user_id = ? AND package_id = ?", c.GetUint("user_id"), pkg.ID).First(&installation).Error
		item := microAppOutput{
			ID: pkg.ID, Key: pkg.Key, Name: pkg.Name, Version: pkg.Version, Description: pkg.Description,
			SHA256: pkg.SHA256, Enabled: pkg.Enabled, Installed: err == nil, InstallationEnabled: err == nil && installation.Enabled,
			CreatedAt: pkg.CreatedAt, Size: pkg.Size, Entry: pkg.Entry, Icon: pkg.Icon, Author: pkg.Author,
			Homepage: pkg.Homepage, Permissions: decodeMicroAppPermissions(pkg.Permissions),
			NetworkDomains:  decodeMicroAppNetworkDomains(pkg.NetworkDomains),
			ManifestVersion: pkg.ManifestVersion, Forms: decodeMicroAppStringList(pkg.Forms, []string{"widget"}),
			Sizes: decodeMicroAppStringList(pkg.Sizes, []string{pkg.Size}), Settings: decodeMicroAppSettings(pkg.Settings),
		}
		if err == nil {
			item.SettingsValues = microAppMergedSettings(pkg, installation)
		}
		out = append(out, item)
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}
func (h *MicroAppHandler) Install(c *gin.Context) {
	id, ok := parsePositiveID(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_id"})
		return
	}
	var pkg database.MicroAppPackage
	if err := h.DB.Where("id = ? AND enabled = ?", id, true).First(&pkg).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "micro_app_not_found"})
		return
	}
	item := database.MicroAppInstallation{UserID: c.GetUint("user_id"), PackageID: pkg.ID, Enabled: true}
	if err := h.DB.Where("user_id = ? AND package_id = ?", item.UserID, item.PackageID).FirstOrCreate(&item).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_install_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}
func (h *MicroAppHandler) Uninstall(c *gin.Context) {
	id, ok := parsePositiveID(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_id"})
		return
	}
	uid := c.GetUint("user_id")
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Where("user_id = ? AND package_id = ?", uid, id).Delete(&database.MicroAppInstallation{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		// The user's micro app widgets reference this installation; drop them
		// so a reinstall does not resurrect stale cards.
		return tx.Where("user_id = ? AND kind = ? AND micro_app_id = ?", uid, "micro_app", id).Delete(&database.DashboardCard{}).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "micro_app_not_installed"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_uninstall_failed"})
		return
	}
	c.Status(http.StatusNoContent)
}

type microAppInstallationInput struct {
	Enabled *bool `json:"enabled"`
}

func (h *MicroAppHandler) UpdateInstallation(c *gin.Context) {
	id, ok := parsePositiveID(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_id"})
		return
	}
	var input microAppInstallationInput
	if err := c.ShouldBindJSON(&input); err != nil || input.Enabled == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	var installation database.MicroAppInstallation
	if err := h.DB.Where("user_id = ? AND package_id = ?", c.GetUint("user_id"), id).First(&installation).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "micro_app_not_installed"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_update_failed"})
		return
	}
	// Update the loaded row: MySQL reports RowsAffected 0 when the value is unchanged.
	if err := h.DB.Model(&installation).Update("enabled", *input.Enabled).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_update_failed"})
		return
	}
	c.Status(http.StatusNoContent)
}
func (h *MicroAppHandler) Upload(c *gin.Context) {
	if !h.uploadEnabled() {
		c.JSON(http.StatusForbidden, gin.H{"error": "micro_app_upload_disabled"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, microAppRequestLimit)
	fileHeader, err := c.FormFile("package")
	if err != nil || fileHeader.Size <= 0 || fileHeader.Size > microAppUploadLimit {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_package_upload"})
		return
	}
	if strings.ToLower(filepath.Ext(fileHeader.Filename)) != ".zip" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "package_must_be_zip"})
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "package_open_failed"})
		return
	}
	defer file.Close()
	magic := make([]byte, 4)
	if _, err := io.ReadFull(file, magic); err != nil || (!bytes.Equal(magic, []byte{'P', 'K', 3, 4}) && !bytes.Equal(magic, []byte{'P', 'K', 5, 6}) && !bytes.Equal(magic, []byte{'P', 'K', 7, 8})) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_zip_mime"})
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "package_open_failed"})
		return
	}
	manifest, hash, stage, err := h.extractPackage(file, fileHeader)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_package", "message": err.Error()})
		return
	}
	defer os.RemoveAll(stage)
	manifest, code := normalizeMicroAppManifest(manifest, func(name string) bool {
		info, statErr := os.Stat(filepath.Join(stage, filepath.FromSlash(name)))
		return statErr == nil && info.Mode().IsRegular()
	})
	if code != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": code})
		return
	}
	permissions, err := json.Marshal(manifest.Permissions)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": microAppErrorManifest})
		return
	}
	formsJSON, err := json.Marshal(manifest.Forms)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": microAppErrorManifest})
		return
	}
	sizesJSON, err := json.Marshal(manifest.Sizes)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": microAppErrorManifest})
		return
	}
	settingsJSON, err := json.Marshal(manifest.Settings)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": microAppErrorManifest})
		return
	}
	networkJSON, err := json.Marshal(manifest.NetworkDomains)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": microAppErrorManifest})
		return
	}
	var existing int64
	if err := h.DB.Model(&database.MicroAppPackage{}).Where("`key` = ? AND version = ?", manifest.Key, manifest.Version).Count(&existing).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_check_failed"})
		return
	}
	if existing > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "micro_app_version_exists"})
		return
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "storage_initialization_failed"})
		return
	}
	target := filepath.Join(h.StorageDir, hex.EncodeToString(random))
	if err := os.MkdirAll(h.StorageDir, 0o750); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "storage_initialization_failed"})
		return
	}
	if err := os.Rename(stage, target); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "package_storage_failed"})
		return
	}
	pkg := database.MicroAppPackage{
		Key: manifest.Key, Name: manifest.Name, Version: manifest.Version, Description: manifest.Description,
		Size: manifest.Size, Entry: manifest.Entry, Icon: manifest.Icon, Author: manifest.Author,
		Homepage: manifest.Homepage, Permissions: string(permissions),
		NetworkDomains:  string(networkJSON),
		ManifestVersion: manifest.ManifestVersion, Forms: string(formsJSON),
		Sizes: string(sizesJSON), Settings: string(settingsJSON),
		StoragePath: target, SHA256: hash, Enabled: true, UploadedBy: c.GetUint("user_id"),
	}
	if err := h.DB.Create(&pkg).Error; err != nil {
		_ = os.RemoveAll(target)
		c.JSON(http.StatusConflict, gin.H{"error": "micro_app_save_failed"})
		return
	}
	if !auditOK(c, h.DB, "micro_app.upload", manifest.Key+"@"+manifest.Version) {
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": newMicroAppPackageOutput(pkg)})
}
func (h *MicroAppHandler) extractPackage(file multipart.File, header *multipart.FileHeader) (microAppManifest, string, string, error) {
	var manifest microAppManifest
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return manifest, "", "", err
	}
	zipReader, err := zip.NewReader(file, header.Size)
	if err != nil {
		return manifest, "", "", errors.New("invalid zip archive")
	}
	if err := os.MkdirAll(h.StorageDir, 0o750); err != nil {
		return manifest, "", "", err
	}
	stage, err := os.MkdirTemp(h.StorageDir, ".staging-")
	if err != nil {
		return manifest, "", "", err
	}
	cleanup := func(e error) (microAppManifest, string, string, error) {
		_ = os.RemoveAll(stage)
		return manifest, "", "", e
	}
	if len(zipReader.File) == 0 || len(zipReader.File) > microAppFileCount {
		return cleanup(errors.New("invalid package file count"))
	}
	archiveHash := sha256.New()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return cleanup(err)
	}
	if _, err := io.Copy(archiveHash, io.LimitReader(file, microAppUploadLimit+1)); err != nil {
		return cleanup(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return cleanup(err)
	}
	var total int64
	hasManifest := false
	for _, entry := range zipReader.File {
		name := entry.Name
		isDir := entry.FileInfo().IsDir()
		checkName := strings.TrimSuffix(name, "/")
		if name == "" || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") || path.Clean(checkName) != checkName || checkName == "." || strings.HasPrefix(checkName, "../") || strings.Contains(checkName, "/../") {
			return cleanup(errors.New("unsafe package path"))
		}
		if entry.FileInfo().Mode()&os.ModeSymlink != 0 {
			return cleanup(errors.New("symbolic links are not allowed"))
		}
		if isDir {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		allowed := map[string]bool{".html": true, ".css": true, ".js": true, ".json": true, ".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".woff2": true, ".ico": true, ".txt": true}
		if !allowed[ext] {
			return cleanup(errors.New("unsupported package file type"))
		}
		if entry.UncompressedSize64 > uint64(microAppFileLimit) {
			return cleanup(errors.New("package file too large"))
		}
		total += int64(entry.UncompressedSize64)
		if total > microAppExpandedLimit {
			return cleanup(errors.New("expanded package too large"))
		}
		in, err := entry.Open()
		if err != nil {
			return cleanup(err)
		}
		rel := filepath.FromSlash(name)
		dest := filepath.Join(stage, rel)
		if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
			in.Close()
			return cleanup(err)
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
		if err != nil {
			in.Close()
			return cleanup(err)
		}
		written, copyErr := io.Copy(out, io.LimitReader(in, microAppFileLimit+1))
		in.Close()
		closeErr := out.Close()
		if copyErr != nil || closeErr != nil || written > microAppFileLimit {
			return cleanup(errors.New("package extraction failed"))
		}
		if name == "manifest.json" {
			hasManifest = true
			data, readErr := os.ReadFile(dest)
			if readErr != nil {
				return cleanup(readErr)
			}
			if err := json.Unmarshal(data, &manifest); err != nil {
				return cleanup(errors.New("invalid manifest json"))
			}
		}
	}
	// index.html is no longer hard-coded: the manifest may declare any packaged
	// entry, and Upload verifies that the declared entry really exists. A
	// manifest without an explicit entry still has to ship index.html because
	// that is the default entry.
	if !hasManifest {
		return cleanup(errors.New("manifest.json is required"))
	}
	return manifest, hex.EncodeToString(archiveHash.Sum(nil)), stage, nil
}
func (h *MicroAppHandler) Delete(c *gin.Context) {
	id, ok := parsePositiveID(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_id"})
		return
	}
	var pkg database.MicroAppPackage
	if err := h.DB.First(&pkg, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "micro_app_not_found"})
		return
	}
	// Deleting the package invalidates every user's installation, so the
	// cascade drops the installation rows, the widget cards referencing them
	// and the packages' platform data together. Refusing instead would leave
	// the admin unable to delete a package whose only installations belong to
	// accounts the admin list cannot show (for example a deleted user's
	// leftover row), which deadlocks deletion forever.
	if err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("kind = ? AND micro_app_id = ?", "micro_app", id).Delete(&database.DashboardCard{}).Error; err != nil {
			return err
		}
		if err := tx.Where("package_id = ?", id).Delete(&database.MicroAppData{}).Error; err != nil {
			return err
		}
		return tx.Where("package_id = ?", id).Delete(&database.MicroAppInstallation{}).Error
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_delete_failed"})
		return
	}
	if err := h.DB.Delete(&pkg).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_delete_failed"})
		return
	}
	_ = os.RemoveAll(pkg.StoragePath)
	if !auditOK(c, h.DB, "micro_app.delete", pkg.Key+"@"+pkg.Version) {
		return
	}
	c.Status(http.StatusNoContent)
}
func (h *MicroAppHandler) ServeContent(c *gin.Context) {
	id, ok := parsePositiveID(c.Param("id"))
	if !ok {
		c.Status(http.StatusNotFound)
		return
	}
	var pkg database.MicroAppPackage
	if err := h.DB.Where("id=? AND enabled=?", id, true).First(&pkg).Error; err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	var install database.MicroAppInstallation
	if err := h.DB.Where("user_id=? AND package_id=? AND enabled=?", c.GetUint("user_id"), id, true).First(&install).Error; err != nil {
		c.Status(http.StatusForbidden)
		return
	}
	relative := strings.TrimPrefix(c.Param("filepath"), "/")
	if relative == "" {
		// Root request: serve whatever the manifest declared as entry. Rows
		// written before the entry column existed fall back to index.html.
		relative = pkg.Entry
		if relative == "" {
			relative = microAppDefaultEntry
		}
	}
	clean := path.Clean(relative)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		c.Status(http.StatusNotFound)
		return
	}
	root, err := filepath.EvalSymlinks(pkg.StoragePath)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	target, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(clean)))
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		c.Status(http.StatusNotFound)
		return
	}
	file, err := os.Open(target)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "no-referrer")
	origin := strings.TrimRight(h.AssetOrigin, "/")
	if origin == "" {
		origin = "http://localhost:3002"
	}
	c.Header("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline' "+origin+"; style-src 'unsafe-inline' "+origin+"; img-src data: "+origin+"; font-src data: "+origin+"; connect-src 'none'; form-action 'none'; base-uri 'none'; object-src 'none'; frame-src 'none'; frame-ancestors 'self'")
	c.Header("Cache-Control", "private, no-store")
	http.ServeContent(c.Writer, c.Request, filepath.Base(target), info.ModTime(), file)
}
func parsePositiveID(value string) (uint, bool) {
	id, err := strconv.ParseUint(value, 10, 64)
	return uint(id), err == nil && id > 0
}

type microAppPackageInput struct {
	Enabled *bool `json:"enabled"`
}

func (h *MicroAppHandler) UpdatePackage(c *gin.Context) {
	id, ok := parsePositiveID(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_id"})
		return
	}
	var input microAppPackageInput
	if err := c.ShouldBindJSON(&input); err != nil || input.Enabled == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	var pkg database.MicroAppPackage
	if err := h.DB.First(&pkg, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "micro_app_not_found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_update_failed"})
		return
	}
	if err := h.DB.Model(&pkg).Update("enabled", *input.Enabled).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_update_failed"})
		return
	}
	state := "disabled"
	if *input.Enabled {
		state = "enabled"
	}
	if !auditOK(c, h.DB, "micro_app.status.update", strconv.FormatUint(uint64(id), 10)+":"+state) {
		return
	}
	c.Status(http.StatusNoContent)
}
