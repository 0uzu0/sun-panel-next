package httpapi

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type TrustedSourceHandler struct{ DB *gorm.DB }
type trustedSourceInput struct {
	Name string `json:"name" binding:"required,min=1,max=120"`
	URL  string `json:"url" binding:"required,max=512"`
}

func validateTrustedSource(raw string) (string, error) {
	u, err := url.ParseRequestURI(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("source must be a clean HTTPS URL")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return "", fmt.Errorf("local hosts are not trusted sources")
	}
	if net.ParseIP(host) != nil {
		return "", fmt.Errorf("IP literal hosts are not trusted sources")
	}
	if port := u.Port(); port != "" && port != "443" {
		return "", fmt.Errorf("trusted source must use HTTPS port 443")
	}
	u.Host = host
	return u.String(), nil
}
func (h *TrustedSourceHandler) AdminList(c *gin.Context) {
	var sources []database.TrustedAppSource
	if err := h.DB.Order("name asc").Find(&sources).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "sources_load_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": sources})
}
func (h *TrustedSourceHandler) List(c *gin.Context) {
	var sources []database.TrustedAppSource
	if err := h.DB.Where("enabled=?", true).Order("name asc").Find(&sources).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "sources_load_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": sources})
}
func (h *TrustedSourceHandler) Create(c *gin.Context) {
	var input trustedSourceInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_source_name"})
		return
	}
	sourceURL, err := validateTrustedSource(input.URL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_trusted_source"})
		return
	}
	item := database.TrustedAppSource{Name: name, URL: sourceURL, Enabled: true, CreatedBy: c.GetUint("user_id")}
	if err := h.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "trusted_source_exists"})
		return
	}
	if !auditOK(c, h.DB, "micro_app_source.create", sourceURL) {
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}
func (h *TrustedSourceHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_source_id"})
		return
	}
	result := h.DB.Delete(&database.TrustedAppSource{}, id)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "source_delete_failed"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "source_not_found"})
		return
	}
	if !auditOK(c, h.DB, "micro_app_source.delete", strconv.FormatUint(id, 10)) {
		return
	}
	c.Status(http.StatusNoContent)
}
