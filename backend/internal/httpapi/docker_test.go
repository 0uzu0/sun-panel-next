package httpapi

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type dockerMock struct {
	status int
	body   string
	calls  []string
}

func (m *dockerMock) Do(req *http.Request) (*http.Response, error) {
	m.calls = append(m.calls, req.Method+" "+req.URL.Path)
	status := m.status
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewBufferString(m.body)), Header: make(http.Header)}, nil
}

func dockerTestDB(t *testing.T, enabled bool) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE system_settings (key text primary key, value text)").Error; err != nil {
		t.Fatal(err)
	}
	value := "false"
	if enabled {
		value = "true"
	}
	if err := db.Exec("INSERT INTO system_settings(key,value) VALUES(?,?)", "docker_integration_enabled", value).Error; err != nil {
		t.Fatal(err)
	}
	return db
}

func TestDockerIntegrationDisabledIsEnforcedServerSide(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &dockerMock{body: "[]"}
	router := gin.New()
	h := &DockerHandler{DB: dockerTestDB(t, false), Client: mock}
	router.GET("/containers", h.ListContainers)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/containers", nil))
	if rec.Code != http.StatusForbidden || len(mock.calls) != 0 {
		t.Fatalf("disabled integration must reject before engine access; status=%d calls=%v", rec.Code, mock.calls)
	}
}

func TestDockerListsAllContainers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &dockerMock{body: `[{"Id":"aaaaaaaaaaaa","Names":["/owned"],"Image":"nginx","State":"running","Status":"Up","Labels":{"sunpanel.managed":"true"}},{"Id":"bbbbbbbbbbbb","Names":["/other"],"Image":"redis","State":"running","Status":"Up","Labels":{"sunpanel.managed":"false"}}]`}
	router := gin.New()
	h := &DockerHandler{DB: dockerTestDB(t, true), Client: mock}
	router.GET("/containers", h.ListContainers)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/containers", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "owned") || !strings.Contains(rec.Body.String(), "other") {
		t.Fatalf("expected every container to be listed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDockerListsAllImages(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &dockerMock{body: `[{"Id":"sha256:aaa","RepoTags":["nginx:latest"],"Size":1,"Created":1,"Labels":{}},{"Id":"sha256:bbb","RepoTags":["redis:latest"],"Size":2,"Created":2,"Labels":{"sunpanel.managed":"true"}}]`}
	router := gin.New()
	h := &DockerHandler{DB: dockerTestDB(t, true), Client: mock}
	router.GET("/images", h.ListImages)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/images", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "nginx:latest") || !strings.Contains(rec.Body.String(), "redis:latest") {
		t.Fatalf("expected every image to be listed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDockerInspectsUnlabeledContainer(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &dockerMock{body: `{"Id":"bbbbbbbbbbbb","Name":"/other","Created":"2026-01-01T00:00:00Z","Config":{"Image":"redis","Labels":{}},"State":{"Status":"running","Running":true}}`}
	h := &DockerHandler{DB: dockerTestDB(t, true), Client: mock}
	item, err := h.inspectContainer(context.Background(), "bbbbbbbbbbbb")
	if err != nil {
		t.Fatalf("unlabeled container should be inspectable: %v", err)
	}
	if item["Name"] != "/other" {
		t.Fatalf("unexpected inspect payload: %v", item)
	}
}

func TestDockerContainerIDValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &dockerMock{body: `{}`}
	h := &DockerHandler{DB: dockerTestDB(t, true), Client: mock}
	if _, err := h.inspectContainer(context.Background(), "../../etc/passwd"); err == nil || len(mock.calls) != 0 {
		t.Fatal("invalid IDs must be rejected before contacting Docker")
	}
}

func TestDockerResponseOverflowIsRejected(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &dockerMock{body: strings.Repeat("a", int(dockerResponseLimit)+1)}
	router := gin.New()
	h := &DockerHandler{DB: dockerTestDB(t, true), Client: mock}
	router.GET("/containers", h.ListContainers)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/containers", nil))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("oversized engine response must fail instead of being silently truncated, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestDockerClientIsReusedAcrossRequests(t *testing.T) {
	h := &DockerHandler{SocketPath: "/var/run/docker.sock"}
	first, err := h.client()
	if err != nil {
		t.Fatal(err)
	}
	second, err := h.client()
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("docker client must be created once, otherwise every request leaks idle unix connections")
	}
}

type dockerContextMock struct{ ctxErr error }

func (m *dockerContextMock) Do(req *http.Request) (*http.Response, error) {
	m.ctxErr = req.Context().Err()
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}")), Header: make(http.Header)}, nil
}

func TestDockerRequestPropagatesRequestContext(t *testing.T) {
	mock := &dockerContextMock{}
	h := &DockerHandler{DB: dockerTestDB(t, true), Client: mock}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := h.request(ctx, http.MethodGet, "/version"); err != nil {
		t.Fatalf("mock request failed: %v", err)
	}
	if mock.ctxErr == nil {
		t.Fatal("caller context was not propagated to the Docker request")
	}
}
