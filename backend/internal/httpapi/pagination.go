package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	listDefaultPerPage = 50
	listMaxPerPage     = 200
	listMaxPage        = 100000
)

type pageQuery struct {
	Page    int
	PerPage int
}

// parsePageQuery reads the shared ?page=&per_page= pagination contract. A
// malformed or out-of-range value is a 400 rather than a silent fallback, so a
// client cannot accidentally read page 1 when it asked for page "abc".
func parsePageQuery(c *gin.Context) (pageQuery, bool) {
	query := pageQuery{Page: 1, PerPage: listDefaultPerPage}
	if raw := strings.TrimSpace(c.Query("page")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > listMaxPage {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_pagination"})
			return query, false
		}
		query.Page = value
	}
	if raw := strings.TrimSpace(c.Query("per_page")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > listMaxPerPage {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_pagination"})
			return query, false
		}
		query.PerPage = value
	}
	return query, true
}

func (q pageQuery) offset() int { return (q.Page - 1) * q.PerPage }
