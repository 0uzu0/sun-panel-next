package httpapi

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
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
	if status == 0 { status = http.StatusOK }
	return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewBufferString(m.body)), Header: make(http.Header)}, nil
}

func dockerTestDB(t *testing.T, enabled bool) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil { t.Fatal(err) }
	if err := db.Exec("CREATE TABLE system_settings (key text primary key, value text)").Error; err != nil { t.Fatal(err) }
	value := "false"
	if enabled { value = "true" }
	if err := db.Exec("INSERT INTO system_settings(key,value) VALUES(?,?)", "docker_integration_enabled", value).Error; err != nil { t.Fatal(err) }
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

func TestDockerOnlyExposesManagedContainers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &dockerMock{body: `[{"Id":"aaaaaaaaaaaa","Names":["/owned"],"Image":"nginx","State":"running","Status":"Up","Labels":{"sunpanel.managed":"true"}},{"Id":"bbbbbbbbbbbb","Names":["/other"],"Image":"redis","State":"running","Status":"Up","Labels":{"sunpanel.managed":"false"}}]`}
	router := gin.New()
	h := &DockerHandler{DB: dockerTestDB(t, true), Client: mock}
	router.GET("/containers", h.ListContainers)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/containers", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "owned") || strings.Contains(rec.Body.String(), "other") {
		t.Fatalf("unexpected managed container response: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDockerContainerIDValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &dockerMock{body: `{}`}
	h := &DockerHandler{DB: dockerTestDB(t, true), Client: mock}
	if _, err := h.inspectManaged("../../etc/passwd"); err == nil || len(mock.calls) != 0 {
		t.Fatal("invalid IDs must be rejected before contacting Docker")
	}
}
