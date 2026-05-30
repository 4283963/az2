package handler

import (
	"context"
	"net/http"
	"time"

	"customs-go-core/database"
	"customs-go-core/engine"
	"customs-go-core/models"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type BlacklistHandler struct {
	blacklistEngine *engine.BlacklistEngine
	logger          *zap.Logger
	dbTimeout       time.Duration
}

func NewBlacklistHandler(blacklistEngine *engine.BlacklistEngine, logger *zap.Logger) *BlacklistHandler {
	return &BlacklistHandler{
		blacklistEngine: blacklistEngine,
		logger:          logger,
		dbTimeout:       3 * time.Second,
	}
}

func (h *BlacklistHandler) GetSensitiveWords(c *gin.Context) {
	words := h.blacklistEngine.GetAllWords()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    words,
		"count":   len(words),
	})
}

func (h *BlacklistHandler) AddSensitiveWord(c *gin.Context) {
	var word models.SensitiveWord
	if err := c.ShouldBindJSON(&word); err != nil {
		h.logger.Warn("Invalid sensitive word request", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "Invalid request: " + err.Error(),
		})
		return
	}

	if word.Enabled == false {
		word.Enabled = true
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), h.dbTimeout)
	defer cancel()

	var id int64
	err := database.Pool.QueryRow(ctx, `
		INSERT INTO sensitive_words (word, category, enabled, created_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (word) DO UPDATE SET 
			category = EXCLUDED.category,
			enabled = EXCLUDED.enabled
		RETURNING id
	`, word.Word, word.Category, word.Enabled).Scan(&id)

	if err != nil {
		h.logger.Error("Failed to add sensitive word to database", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"error":   "Failed to add sensitive word",
		})
		return
	}

	word.ID = id
	if err := h.blacklistEngine.AddSensitiveWord(&word); err != nil {
		h.logger.Error("Failed to add sensitive word to engine", zap.Error(err))
	}

	h.logger.Info("Sensitive word added",
		zap.String("word", word.Word),
		zap.String("category", word.Category),
	)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    word,
		"message": "Sensitive word added successfully",
	})
}

func (h *BlacklistHandler) RemoveSensitiveWord(c *gin.Context) {
	word := c.Param("word")
	if word == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "Word parameter is required",
		})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), h.dbTimeout)
	defer cancel()

	_, err := database.Pool.Exec(ctx, `
		DELETE FROM sensitive_words WHERE word = $1
	`, word)

	if err != nil {
		h.logger.Error("Failed to delete sensitive word from database", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"error":   "Failed to remove sensitive word",
		})
		return
	}

	if err := h.blacklistEngine.RemoveSensitiveWord(word); err != nil {
		h.logger.Error("Failed to remove sensitive word from engine", zap.Error(err))
	}

	h.logger.Info("Sensitive word removed", zap.String("word", word))

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Sensitive word removed successfully",
	})
}

func (h *BlacklistHandler) GetSensitiveRegions(c *gin.Context) {
	regions := h.blacklistEngine.GetAllRegions()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    regions,
		"count":   len(regions),
	})
}

func (h *BlacklistHandler) AddSensitiveRegion(c *gin.Context) {
	var region models.SensitiveRegion
	if err := c.ShouldBindJSON(&region); err != nil {
		h.logger.Warn("Invalid sensitive region request", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "Invalid request: " + err.Error(),
		})
		return
	}

	if region.Enabled == false {
		region.Enabled = true
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), h.dbTimeout)
	defer cancel()

	var id int64
	err := database.Pool.QueryRow(ctx, `
		INSERT INTO sensitive_regions (country, region, enabled, created_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (country) DO UPDATE SET 
			region = EXCLUDED.region,
			enabled = EXCLUDED.enabled
		RETURNING id
	`, region.Country, region.Region, region.Enabled).Scan(&id)

	if err != nil {
		h.logger.Error("Failed to add sensitive region to database", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"error":   "Failed to add sensitive region",
		})
		return
	}

	region.ID = id
	if err := h.blacklistEngine.AddSensitiveRegion(&region); err != nil {
		h.logger.Error("Failed to add sensitive region to engine", zap.Error(err))
	}

	h.logger.Info("Sensitive region added",
		zap.String("country", region.Country),
		zap.String("region", region.Region),
	)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    region,
		"message": "Sensitive region added successfully",
	})
}

func (h *BlacklistHandler) RemoveSensitiveRegion(c *gin.Context) {
	country := c.Param("country")
	if country == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "Country parameter is required",
		})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), h.dbTimeout)
	defer cancel()

	_, err := database.Pool.Exec(ctx, `
		DELETE FROM sensitive_regions WHERE country = $1
	`, country)

	if err != nil {
		h.logger.Error("Failed to delete sensitive region from database", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"error":   "Failed to remove sensitive region",
		})
		return
	}

	if err := h.blacklistEngine.RemoveSensitiveRegion(country); err != nil {
		h.logger.Error("Failed to remove sensitive region from engine", zap.Error(err))
	}

	h.logger.Info("Sensitive region removed", zap.String("country", country))

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Sensitive region removed successfully",
	})
}

func (h *BlacklistHandler) ReloadBlacklist(c *gin.Context) {
	h.blacklistEngine.ReloadFromDatabase()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Blacklist reloaded from database successfully",
	})
}
