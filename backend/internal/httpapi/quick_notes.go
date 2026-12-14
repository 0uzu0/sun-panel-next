package httpapi

import (
	"net/http"
	"strings"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type QuickNotesHandler struct {
	DB *gorm.DB
}

type quickNoteInput struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

func (h *QuickNotesHandler) List(c *gin.Context) {
	var notes []database.QuickNote
	if err := h.DB.Where("user_id = ?", c.GetUint("user_id")).Order("updated_at desc, id desc").Find(&notes).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "notes_load_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": notes})
}

func (h *QuickNotesHandler) Create(c *gin.Context) {
	var input quickNoteInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Content = strings.TrimSpace(input.Content)
	if input.Title == "" || len([]rune(input.Title)) > 120 || input.Content == "" || len([]rune(input.Content)) > 4000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_note"})
		return
	}
	note := database.QuickNote{UserID: c.GetUint("user_id"), Title: input.Title, Content: input.Content}
	if err := h.DB.Create(&note).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "note_create_failed"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": note})
}

func (h *QuickNotesHandler) Delete(c *gin.Context) {
	result := h.DB.Where("id = ? AND user_id = ?", c.Param("id"), c.GetUint("user_id")).Delete(&database.QuickNote{})
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "note_delete_failed"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "note_not_found"})
		return
	}
	c.Status(http.StatusNoContent)
}
