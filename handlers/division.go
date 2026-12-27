package handlers

import (
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"hris-backend/models"
)

var divisionCodeRe = regexp.MustCompile(`^[A-Z0-9]{1,5}$`)

type divisionReq struct {
	DivisionCD       string  `json:"division_cd" binding:"required"`
	DivisionName     string  `json:"division_name" binding:"required"`
	ParentDivisionID *int64  `json:"parent_division_id"`
	ValidFrom        string  `json:"valid_from"`
	CreatedBy        string  `json:"created_by" binding:"required"`
}

type updateDivisionReq struct {
	DivisionName     string  `json:"division_name" binding:"required"`
	ParentDivisionID *int64  `json:"parent_division_id"`
	ValidFrom        string  `json:"valid_from"`
	CreatedBy        string  `json:"created_by" binding:"required"`
}

func RegisterRoutes(r *gin.Engine, db *gorm.DB) {
	g := r.Group("/api/v1/divisions")
	g.POST("", createDivision(db))
	g.GET("", listDivisions(db))
	g.GET("/:division_cd", getDivision(db))
	g.GET("/:division_cd/history", divisionHistory(db))
	g.PUT("/:division_cd", updateDivision(db))
	g.DELETE("/:division_cd", deleteDivision(db))
}

func createDivision(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req divisionReq
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		code := strings.ToUpper(strings.TrimSpace(req.DivisionCD))
		if !divisionCodeRe.MatchString(code) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid division_cd"})
			return
		}
		name := strings.TrimSpace(req.DivisionName)
		if name == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "division_name required"})
			return
		}
		vf := time.Now().UTC()
		if req.ValidFrom != "" {
			if t, err := time.Parse(time.RFC3339, req.ValidFrom); err == nil {
				vf = t.UTC()
			}
		}

		var latest models.Division
		if err := db.Table("v_division_current").Where("division_cd = ?", code).First(&latest).Error; err == nil && latest.IsActive {
			c.JSON(http.StatusConflict, gin.H{"error": "division already active"})
			return
		}

		if req.ParentDivisionID != nil {
			var parent models.Division
			if err := db.First(&parent, *req.ParentDivisionID).Error; err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "parent division not found"})
				return
			}
		}

		d := models.Division{
			DivisionCD:       code,
			ValidFrom:        vf,
			IsActive:         true,
			DivisionName:     name,
			ParentDivisionID: req.ParentDivisionID,
			CreatedAt:        time.Now().UTC(),
			CreatedBy:        req.CreatedBy,
		}
		if err := db.Create(&d).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, d)
	}
}

func listDivisions(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		asOf := time.Now().UTC()
		if v := c.Query("as_of"); v != "" {
			if t, err := time.Parse(time.RFC3339, v); err == nil {
				asOf = t.UTC()
			}
		}
		includeInactive := c.Query("include_inactive") == "true"
		search := c.Query("search")

		useView := asOf.Equal(time.Now().UTC()) && !includeInactive && search == ""

		var latest []models.Division
		if useView {
			q := db.Table("v_division_current").Order("division_cd ASC")
			var total int64
			q.Count(&total)
			if err := q.Scan(&latest).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"data": latest, "total": total})
			return
		}

		q := db.Model(&models.Division{}).Where("valid_from <= ?", asOf)
		if search != "" {
			like := "%" + search + "%"
			q = q.Where("division_cd ILIKE ? OR division_name ILIKE ?", like, like)
		}

		var total int64
		q.Count(&total)

		raw := `
			SELECT DISTINCT ON (division_cd) *
			FROM division
			WHERE valid_from <= ?
			ORDER BY division_cd, valid_from DESC
		`
		if err := db.Raw(raw, asOf).Scan(&latest).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		var items []models.Division
		for _, d := range latest {
			if d.IsActive || includeInactive {
				items = append(items, d)
			}
		}

		c.JSON(http.StatusOK, gin.H{"data": items, "total": total})
	}
}

func getDivision(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		code := strings.ToUpper(c.Param("division_cd"))
		var d models.Division
		if err := db.Table("v_division_current").Where("division_cd = ?", code).First(&d).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		c.JSON(http.StatusOK, d)
	}
}

func divisionHistory(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		code := strings.ToUpper(c.Param("division_cd"))
		var count int64
		db.Model(&models.Division{}).Where("division_cd = ?", code).Count(&count)
		if count == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		var items []models.Division
		db.Where("division_cd = ?", code).Order("valid_from desc").Find(&items)
		c.JSON(http.StatusOK, items)
	}
}

func updateDivision(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		code := strings.ToUpper(c.Param("division_cd"))
		var req updateDivisionReq
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		name := strings.TrimSpace(req.DivisionName)
		if name == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "division_name required"})
			return
		}
		vf := time.Now().UTC()
		if req.ValidFrom != "" {
			if t, err := time.Parse(time.RFC3339, req.ValidFrom); err == nil {
				vf = t.UTC()
			}
		}

		var latest models.Division
		if err := db.Table("v_division_current").Where("division_cd = ?", code).First(&latest).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}

		// idempotency
		if latest.DivisionName == name &&
			((latest.ParentDivisionID == nil && req.ParentDivisionID == nil) ||
				(latest.ParentDivisionID != nil && req.ParentDivisionID != nil &&
					*latest.ParentDivisionID == *req.ParentDivisionID)) &&
			!vf.After(latest.ValidFrom) {
			c.JSON(http.StatusOK, latest)
			return
		}

		if req.ParentDivisionID != nil {
			var parent models.Division
			if err := db.First(&parent, *req.ParentDivisionID).Error; err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "parent division not found"})
				return
			}
			if *req.ParentDivisionID == latest.DivisionID {
				c.JSON(http.StatusBadRequest, gin.H{"error": "self parent not allowed"})
				return
			}
		}

		d := models.Division{
			DivisionCD:       code,
			ValidFrom:        vf,
			IsActive:         true,
			DivisionName:     name,
			ParentDivisionID: req.ParentDivisionID,
			CreatedAt:        time.Now().UTC(),
			CreatedBy:        req.CreatedBy,
		}
		if err := db.Create(&d).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, d)
	}
}

func deleteDivision(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		code := strings.ToUpper(c.Param("division_cd"))
		vf := time.Now().UTC()
		if v := c.Query("valid_from"); v != "" {
			if t, err := time.Parse(time.RFC3339, v); err == nil {
				vf = t.UTC()
			}
		}

		var latest models.Division
		if err := db.Table("v_division_current").Where("division_cd = ?", code).First(&latest).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}

		var childCount int64
		db.Model(&models.Division{}).Where("parent_division_id = ? AND is_active = true", latest.DivisionID).
			Count(&childCount)
		if childCount > 0 {
			c.JSON(http.StatusConflict, gin.H{"error": "has active children"})
			return
		}

		createdBy := c.GetHeader("X-Created-By")
		if createdBy == "" {
			createdBy = "system"
		}

		if err := db.Table("division").Create(map[string]interface{}{
			"division_cd":        code,
			"valid_from":         vf,
			"is_active":          false,
			"division_name":      latest.DivisionName,
			"parent_division_id": latest.ParentDivisionID,
			"created_at":         time.Now().UTC(),
			"created_by":         createdBy,
		}).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Status(http.StatusNoContent)
	}
}
