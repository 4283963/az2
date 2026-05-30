package engine

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"customs-go-core/database"
	"customs-go-core/models"

	"go.uber.org/zap"
)

type BlacklistEngine struct {
	sensitiveWords   map[string]*models.SensitiveWord
	sensitiveRegions map[string]*models.SensitiveRegion
	mu               sync.RWMutex
	logger           *zap.Logger
}

func NewBlacklistEngine(logger *zap.Logger) *BlacklistEngine {
	engine := &BlacklistEngine{
		sensitiveWords:   make(map[string]*models.SensitiveWord),
		sensitiveRegions: make(map[string]*models.SensitiveRegion),
		logger:           logger,
	}

	engine.loadDefaultRules()
	go engine.startPeriodicReload()

	return engine
}

func (e *BlacklistEngine) loadDefaultRules() {
	defaultWords := []*models.SensitiveWord{
		{Word: "无人机", Category: "航空器材", Enabled: true},
		{Word: "蓄电池", Category: "危险品", Enabled: true},
		{Word: "锂电池", Category: "危险品", Enabled: true},
		{Word: "电池", Category: "危险品", Enabled: true},
		{Word: "仿真枪", Category: "武器", Enabled: true},
		{Word: "管制刀具", Category: "武器", Enabled: true},
		{Word: "毒品", Category: "违禁品", Enabled: true},
		{Word: "大麻", Category: "违禁品", Enabled: true},
		{Word: "象牙", Category: "濒危物种", Enabled: true},
		{Word: "犀牛角", Category: "濒危物种", Enabled: true},
	}

	defaultRegions := []*models.SensitiveRegion{
		{Country: "朝鲜", Region: "东亚", Enabled: true},
		{Country: "伊朗", Region: "中东", Enabled: true},
		{Country: "叙利亚", Region: "中东", Enabled: true},
		{Country: "苏丹", Region: "非洲", Enabled: true},
		{Country: "索马里", Region: "非洲", Enabled: true},
		{Country: "也门", Region: "中东", Enabled: true},
		{Country: "利比亚", Region: "中东", Enabled: true},
		{Country: "古巴", Region: "美洲", Enabled: true},
		{Country: "克里米亚", Region: "东欧", Enabled: true},
	}

	e.mu.Lock()
	for _, word := range defaultWords {
		key := strings.ToLower(word.Word)
		e.sensitiveWords[key] = word
	}
	for _, region := range defaultRegions {
		key := strings.ToLower(region.Country)
		e.sensitiveRegions[key] = region
	}
	e.mu.Unlock()

	e.logger.Info("Default blacklist rules loaded",
		zap.Int("wordCount", len(defaultWords)),
		zap.Int("regionCount", len(defaultRegions)),
	)
}

func (e *BlacklistEngine) startPeriodicReload() {
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		e.ReloadFromDatabase()
	}
}

func (e *BlacklistEngine) ReloadFromDatabase() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	e.logger.Debug("Reloading blacklist from database")

	rows, err := database.Pool.Query(ctx, `
		SELECT id, word, category, enabled 
		FROM sensitive_words 
		WHERE enabled = true
	`)
	if err != nil {
		e.logger.Warn("Failed to load sensitive words from database", zap.Error(err))
		return
	}
	defer rows.Close()

	newWords := make(map[string]*models.SensitiveWord)
	for rows.Next() {
		var word models.SensitiveWord
		err := rows.Scan(&word.ID, &word.Word, &word.Category, &word.Enabled)
		if err != nil {
			continue
		}
		key := strings.ToLower(word.Word)
		newWords[key] = &word
	}

	rows2, err := database.Pool.Query(ctx, `
		SELECT id, country, region, enabled 
		FROM sensitive_regions 
		WHERE enabled = true
	`)
	if err != nil {
		e.logger.Warn("Failed to load sensitive regions from database", zap.Error(err))
		return
	}
	defer rows2.Close()

	newRegions := make(map[string]*models.SensitiveRegion)
	for rows2.Next() {
		var region models.SensitiveRegion
		err := rows2.Scan(&region.ID, &region.Country, &region.Region, &region.Enabled)
		if err != nil {
			continue
		}
		key := strings.ToLower(region.Country)
		newRegions[key] = &region
	}

	if len(newWords) > 0 || len(newRegions) > 0 {
		e.mu.Lock()
		if len(newWords) > 0 {
			e.sensitiveWords = newWords
		}
		if len(newRegions) > 0 {
			e.sensitiveRegions = newRegions
		}
		e.mu.Unlock()

		e.logger.Info("Blacklist reloaded from database",
			zap.Int("wordCount", len(newWords)),
			zap.Int("regionCount", len(newRegions)),
		)
	}
}

func (e *BlacklistEngine) Check(items []models.Item) *models.BlacklistMatchResult {
	result := &models.BlacklistMatchResult{
		Matched:        false,
		MatchedWords:   make([]string, 0),
		MatchedRegions: make([]string, 0),
		MatchingItems:  make([]models.BlacklistItemMatch, 0),
	}

	seenWords := make(map[string]bool)
	seenRegions := make(map[string]bool)

	e.mu.RLock()
	defer e.mu.RUnlock()

	for _, item := range items {
		itemNameLower := strings.ToLower(item.ItemName)
		originCountryLower := strings.ToLower(item.OriginCountry)

		matchedWord := ""
		for wordKey, word := range e.sensitiveWords {
			if word.Enabled && strings.Contains(itemNameLower, wordKey) {
				matchedWord = word.Word
				if !seenWords[wordKey] {
					result.MatchedWords = append(result.MatchedWords, word.Word)
					seenWords[wordKey] = true
				}
				break
			}
		}

		matchedRegion := ""
		for regionKey, region := range e.sensitiveRegions {
			if region.Enabled && strings.Contains(originCountryLower, regionKey) {
				matchedRegion = region.Country
				if !seenRegions[regionKey] {
					result.MatchedRegions = append(result.MatchedRegions, region.Country)
					seenRegions[regionKey] = true
				}
				break
			}
		}

		if matchedWord != "" && matchedRegion != "" {
			result.Matched = true
			result.MatchingItems = append(result.MatchingItems, models.BlacklistItemMatch{
				ItemName:      item.ItemName,
				HSCode:        item.HSCode,
				OriginCountry: item.OriginCountry,
				MatchedWord:   matchedWord,
				MatchedRegion: matchedRegion,
			})
		}
	}

	if result.Matched {
		result.Reason = e.buildMatchReason(result)
		e.logger.Warn("Blacklist match detected",
			zap.Strings("matchedWords", result.MatchedWords),
			zap.Strings("matchedRegions", result.MatchedRegions),
			zap.Int("matchingItemCount", len(result.MatchingItems)),
		)
	}

	return result
}

func (e *BlacklistEngine) buildMatchReason(result *models.BlacklistMatchResult) string {
	reason := "检测到敏感商品："
	for i, match := range result.MatchingItems {
		if i > 0 {
			reason += "；"
		}
		reason += fmt.Sprintf("商品\"%s\"(HS:%s)包含敏感词\"%s\"且原产国\"%s\"为敏感地区",
			match.ItemName, match.HSCode, match.MatchedWord, match.MatchedRegion)
	}
	return reason
}

func (e *BlacklistEngine) AddSensitiveWord(word *models.SensitiveWord) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	key := strings.ToLower(word.Word)
	e.sensitiveWords[key] = word

	e.logger.Info("Sensitive word added",
		zap.String("word", word.Word),
		zap.String("category", word.Category),
	)
	return nil
}

func (e *BlacklistEngine) RemoveSensitiveWord(word string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	key := strings.ToLower(word)
	delete(e.sensitiveWords, key)

	e.logger.Info("Sensitive word removed", zap.String("word", word))
	return nil
}

func (e *BlacklistEngine) AddSensitiveRegion(region *models.SensitiveRegion) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	key := strings.ToLower(region.Country)
	e.sensitiveRegions[key] = region

	e.logger.Info("Sensitive region added",
		zap.String("country", region.Country),
		zap.String("region", region.Region),
	)
	return nil
}

func (e *BlacklistEngine) RemoveSensitiveRegion(country string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	key := strings.ToLower(country)
	delete(e.sensitiveRegions, key)

	e.logger.Info("Sensitive region removed", zap.String("country", country))
	return nil
}

func (e *BlacklistEngine) GetAllWords() []models.SensitiveWord {
	e.mu.RLock()
	defer e.mu.RUnlock()

	result := make([]models.SensitiveWord, 0, len(e.sensitiveWords))
	for _, word := range e.sensitiveWords {
		result = append(result, *word)
	}
	return result
}

func (e *BlacklistEngine) GetAllRegions() []models.SensitiveRegion {
	e.mu.RLock()
	defer e.mu.RUnlock()

	result := make([]models.SensitiveRegion, 0, len(e.sensitiveRegions))
	for _, region := range e.sensitiveRegions {
		result = append(result, *region)
	}
	return result
}
