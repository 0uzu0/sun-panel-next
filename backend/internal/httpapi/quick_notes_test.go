package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/0uzu0/sun-panel-next/backend/internal/database"
)

func TestQuickNotesAreScopedToOwner(t *testing.T) {
	db := platformTestDB(t)
	handler := &QuickNotesHandler{DB: db}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	withUser := func(uid uint, next gin.HandlerFunc) gin.HandlerFunc {
		return func(c *gin.Context) { c.Set("user_id", uid); next(c) }
	}
	router.GET("/notes", withUser(11, handler.List))
	router.POST("/notes", withUser(11, handler.Create))
	router.DELETE("/notes/:id", withUser(22, handler.Delete))

	body, _ := json.Marshal(map[string]string{"title": "备忘", "content": "仅属于用户 11"})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/notes", bytes.NewReader(body)))
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create note: expected 201, got %d: %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Data database.QuickNote `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Data.UserID != 11 {
		t.Fatalf("note owner = %d, want 11", response.Data.UserID)
	}

	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/notes", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("list notes: expected 200, got %d", recorder.Code)
	}
	var list struct {
		Data []database.QuickNote `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Data) != 1 || list.Data[0].UserID != 11 {
		t.Fatalf("unexpected owner-scoped list: %+v", list.Data)
	}

	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "/notes/1", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("cross-user delete must be hidden as not found, got %d", recorder.Code)
	}
	var count int64
	if err := db.Model(&database.QuickNote{}).Where("user_id = ?", 11).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("cross-user delete changed owner data; count = %d", count)
	}
}

func TestQuickNotesRejectInvalidInput(t *testing.T) {
	db := platformTestDB(t)
	handler := &QuickNotesHandler{DB: db}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/notes", func(c *gin.Context) { c.Set("user_id", uint(1)); handler.Create(c) })
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/notes", bytes.NewBufferString(`{"title":" ","content":"body"}`)))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("blank title should be rejected, got %d", recorder.Code)
	}
}
