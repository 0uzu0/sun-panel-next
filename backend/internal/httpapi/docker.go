package httpapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const managedDockerLabel = "sunpanel.managed"

// dockerResponseLimit bounds how much of a Docker Engine response is buffered.
const dockerResponseLimit = int64(2 << 20)

var errDockerResponseTooLarge = fmt.Errorf("docker engine response exceeds %d bytes", dockerResponseLimit)

var dockerIDPattern = regexp.MustCompile(`^[a-fA-F0-9]{12,64}$`)

type dockerDoer interface {
	Do(*http.Request) (*http.Response, error)
}

type DockerHandler struct {
	DB         *gorm.DB
	SocketPath string
	Client     dockerDoer
	clientOnce sync.Once
	clientDoer dockerDoer
	clientErr  error
}

type dockerContainerSummary struct {
	ID     string   `json:"id"`
	Names  []string `json:"names"`
	Image  string   `json:"image"`
	State  string   `json:"state"`
	Status string   `json:"status"`
}
type dockerContainerResponse struct {
	ID     string            `json:"Id"`
	Names  []string          `json:"Names"`
	Image  string            `json:"Image"`
	State  string            `json:"State"`
	Status string            `json:"Status"`
	Labels map[string]string `json:"Labels"`
}
type dockerImageResponse struct {
	ID       string            `json:"Id"`
	RepoTags []string          `json:"RepoTags"`
	Size     int64             `json:"Size"`
	Created  int64             `json:"Created"`
	Labels   map[string]string `json:"Labels"`
}

type dockerImageSummary struct {
	ID       string            `json:"id"`
	RepoTags []string          `json:"repo_tags"`
	Size     int64             `json:"size"`
	Created  int64             `json:"created"`
	Labels   map[string]string `json:"labels"`
}

func (h *DockerHandler) enabled(c *gin.Context) bool {
	var setting struct{ Value string }
	if err := h.DB.Table("system_settings").Select("value").Where("`key` = ?", "docker_integration_enabled").Take(&setting).Error; err != nil || !strings.EqualFold(setting.Value, "true") {
		c.JSON(http.StatusForbidden, gin.H{"error": "docker_integration_disabled"})
		return false
	}
	return true
}

func (h *DockerHandler) client() (dockerDoer, error) {
	if h.Client != nil {
		return h.Client, nil
	}
	// The client is built once: creating a Transport per request would leave its
	// idle unix connections (and their file descriptors) unreachable forever.
	h.clientOnce.Do(func() {
		if strings.TrimSpace(h.SocketPath) == "" || !strings.HasPrefix(h.SocketPath, "/") {
			h.clientErr = fmt.Errorf("docker socket path is not configured")
			return
		}
		transport := &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", h.SocketPath)
			},
			MaxIdleConns:    4,
			IdleConnTimeout: 30 * time.Second,
		}
		h.clientDoer = &http.Client{Transport: transport, Timeout: 12 * time.Second}
	})
	return h.clientDoer, h.clientErr
}

func (h *DockerHandler) request(ctx context.Context, method, path string) ([]byte, int, error) {
	client, err := h.client()
	if err != nil {
		return nil, 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, nil)
	if err != nil {
		return nil, 0, err
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, dockerResponseLimit+1))
	if err != nil {
		return nil, response.StatusCode, err
	}
	if int64(len(body)) > dockerResponseLimit {
		return nil, response.StatusCode, errDockerResponseTooLarge
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return body, response.StatusCode, fmt.Errorf("docker engine returned status %d", response.StatusCode)
	}
	return body, response.StatusCode, nil
}

func (h *DockerHandler) ListContainers(c *gin.Context) {
	if !h.enabled(c) {
		return
	}
	raw, _, err := h.request(c.Request.Context(), http.MethodGet, "/containers/json?all=1")
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "docker_engine_unavailable"})
		return
	}
	var all []dockerContainerResponse
	if err := json.Unmarshal(raw, &all); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "docker_engine_invalid_response"})
		return
	}
	managed := make([]dockerContainerSummary, 0, len(all))
	for _, item := range all {
		if item.Labels[managedDockerLabel] == "true" {
			managed = append(managed, dockerContainerSummary{ID: item.ID, Names: item.Names, Image: item.Image, State: item.State, Status: item.Status})
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": managed})
}

func (h *DockerHandler) inspectManaged(ctx context.Context, id string) (map[string]any, error) {
	if !dockerIDPattern.MatchString(id) {
		return nil, fmt.Errorf("invalid container id")
	}
	raw, _, err := h.request(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json")
	if err != nil {
		return nil, err
	}
	var inspect map[string]any
	if err := json.Unmarshal(raw, &inspect); err != nil {
		return nil, err
	}
	config, _ := inspect["Config"].(map[string]any)
	labels, _ := config["Labels"].(map[string]any)
	if labels[managedDockerLabel] != "true" {
		return nil, fmt.Errorf("container is not managed by this application")
	}
	return inspect, nil
}

func (h *DockerHandler) ContainerDetails(c *gin.Context) {
	if !h.enabled(c) {
		return
	}
	item, err := h.inspectManaged(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "managed_container_not_found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"id": item["Id"], "name": item["Name"],
		"created": item["Created"],
		"image":   nestedString(item, "Config", "Image"),
		"state":   nestedString(item, "State", "Status"),
		"running": nestedBool(item, "State", "Running"),
	}})
}

func (h *DockerHandler) ContainerAction(c *gin.Context) {
	if !h.enabled(c) {
		return
	}
	id := c.Param("id")
	if _, err := h.inspectManaged(c.Request.Context(), id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "managed_container_not_found"})
		return
	}
	action := c.Param("action")
	if action != "start" && action != "stop" && action != "restart" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported_container_action"})
		return
	}
	_, status, err := h.request(c.Request.Context(), http.MethodPost, "/containers/"+url.PathEscape(id)+"/"+action+"?t=10")
	if err != nil {
		if status == http.StatusNotModified {
			c.Status(http.StatusNoContent)
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": "docker_action_failed"})
		return
	}
	if !auditOK(c, h.DB, "docker.container."+action, id) { return }
	c.Status(http.StatusNoContent)
}

func (h *DockerHandler) ContainerLogs(c *gin.Context) {
	if !h.enabled(c) {
		return
	}
	id := c.Param("id")
	if _, err := h.inspectManaged(c.Request.Context(), id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "managed_container_not_found"})
		return
	}
	tail := c.DefaultQuery("tail", "100")
	n, err := strconv.Atoi(tail)
	if err != nil || n < 1 || n > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_log_tail"})
		return
	}
	raw, _, err := h.request(c.Request.Context(), http.MethodGet, "/containers/"+url.PathEscape(id)+"/logs?stdout=1&stderr=1&timestamps=1&tail="+strconv.Itoa(n))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "docker_logs_unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": decodeDockerLogs(raw)})
}

func (h *DockerHandler) ContainerStats(c *gin.Context) {
	if !h.enabled(c) {
		return
	}
	id := c.Param("id")
	if _, err := h.inspectManaged(c.Request.Context(), id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "managed_container_not_found"})
		return
	}
	raw, _, err := h.request(c.Request.Context(), http.MethodGet, "/containers/"+url.PathEscape(id)+"/stats?stream=false")
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "docker_stats_unavailable"})
		return
	}
	var stats map[string]any
	if err := json.Unmarshal(raw, &stats); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "docker_stats_invalid_response"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": stats})
}

func (h *DockerHandler) ListImages(c *gin.Context) {
	if !h.enabled(c) {
		return
	}
	raw, _, err := h.request(c.Request.Context(), http.MethodGet, "/images/json")
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "docker_images_unavailable"})
		return
	}
	var all []dockerImageResponse
	if err := json.Unmarshal(raw, &all); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "docker_images_invalid_response"})
		return
	}
	images := make([]dockerImageSummary, 0, len(all))
	for _, item := range all {
		if item.Labels[managedDockerLabel] == "true" {
			images = append(images, dockerImageSummary{ID: item.ID, RepoTags: item.RepoTags, Size: item.Size, Created: item.Created})
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": images})
}

func nestedString(value map[string]any, keys ...string) string {
	current := any(value)
	for _, key := range keys {
		object, ok := current.(map[string]any)
		if !ok {
			return ""
		}
		current = object[key]
	}
	result, _ := current.(string)
	return result
}
func nestedBool(value map[string]any, keys ...string) bool {
	current := any(value)
	for _, key := range keys {
		object, ok := current.(map[string]any)
		if !ok {
			return false
		}
		current = object[key]
	}
	result, _ := current.(bool)
	return result
}

func decodeDockerLogs(raw []byte) string {
	if len(raw) < 8 {
		return string(raw)
	}
	var output bytes.Buffer
	for len(raw) >= 8 {
		if (raw[0] != 1 && raw[0] != 2) || raw[1] != 0 || raw[2] != 0 || raw[3] != 0 {
			return string(raw)
		}
		size := binary.BigEndian.Uint32(raw[4:8])
		if uint64(size) > uint64(len(raw)-8) {
			return string(raw)
		}
		output.Write(raw[8 : 8+int(size)])
		raw = raw[8+int(size):]
	}
	if len(raw) > 0 {
		output.Write(raw)
	}
	return output.String()
}
