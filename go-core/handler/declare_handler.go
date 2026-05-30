package handler

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"customs-go-core/client"
	"customs-go-core/database"
	"customs-go-core/engine"
	"customs-go-core/middleware"
	"customs-go-core/models"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
)

type DeclareHandler struct {
	taxEngine       *engine.TaxEngine
	blacklistEngine *engine.BlacklistEngine
	javaClient      *client.JavaGatewayClient
	emailClient     *client.EmailClient
	circuitBreaker  *middleware.CircuitBreaker
	logger          *zap.Logger
	dbTimeout       time.Duration
}

func NewDeclareHandler(
	taxEngine *engine.TaxEngine,
	blacklistEngine *engine.BlacklistEngine,
	javaClient *client.JavaGatewayClient,
	emailClient *client.EmailClient,
	cb *middleware.CircuitBreaker,
	logger *zap.Logger,
) *DeclareHandler {
	return &DeclareHandler{
		taxEngine:       taxEngine,
		blacklistEngine: blacklistEngine,
		javaClient:      javaClient,
		emailClient:     emailClient,
		circuitBreaker:  cb,
		logger:          logger,
		dbTimeout:       3 * time.Second,
	}
}

func (h *DeclareHandler) Declare(c *gin.Context) {
	var req models.DeclareRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.logger.Warn("Invalid request body", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	h.logger.Info("Received declaration request",
		zap.String("declarationNo", req.DeclarationNo),
		zap.Int("itemCount", len(req.Items)),
	)

	ctx := c.Request.Context()

	matchResult := h.blacklistEngine.Check(req.Items)
	if matchResult.Matched {
		h.logger.Warn("Declaration hit blacklist, routing to manual review",
			zap.String("declarationNo", req.DeclarationNo),
			zap.Strings("matchedWords", matchResult.MatchedWords),
			zap.Strings("matchedRegions", matchResult.MatchedRegions),
		)

		declarationID, err := h.saveDeclarationForManualReview(ctx, &req, matchResult)
		if err != nil {
			h.logger.Error("Failed to save manual review declaration", zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{
				"error":  "Failed to process declaration",
				"status": models.StatusFailed,
			})
			return
		}

		go func(declNo string, result *models.BlacklistMatchResult) {
			emailCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := h.emailClient.SendBlacklistAlert(emailCtx, declNo, result); err != nil {
				h.logger.Error("Failed to send blacklist alert email",
					zap.String("declarationNo", declNo),
					zap.Error(err),
				)
			}
		}(req.DeclarationNo, matchResult)

		c.JSON(http.StatusOK, models.DeclareResponse{
			DeclarationID: strconv.FormatInt(declarationID, 10),
			DeclarationNo: req.DeclarationNo,
			Status:        models.StatusManualReview,
			Message:       matchResult.Reason + "，已转入人工复核流程，加急通知已发送至值班关务员",
		})
		return
	}

	totalDeclaredValue := decimal.Zero
	declarationItems := make([]models.DeclarationItem, 0, len(req.Items))

	for _, item := range req.Items {
		itemTotal := item.UnitPrice.Mul(decimal.NewFromInt(int64(item.Quantity)))
		totalDeclaredValue = totalDeclaredValue.Add(itemTotal)

		taxResult, err := h.taxEngine.CalculateTax(item.HSCode, itemTotal, item.OriginCountry)
		if err != nil {
			h.logger.Error("Failed to calculate tax for item",
				zap.String("hsCode", item.HSCode),
				zap.Error(err),
			)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to calculate tax"})
			return
		}

		declarationItems = append(declarationItems, models.DeclarationItem{
			HSCode:         item.HSCode,
			ItemName:       item.ItemName,
			Quantity:       item.Quantity,
			UnitPrice:      item.UnitPrice,
			Currency:       item.Currency,
			OriginCountry:  item.OriginCountry,
			Weight:         item.Weight,
			ImportTax:      taxResult.ImportTax,
			VAT:            taxResult.VAT,
			ConsumptionTax: taxResult.ConsumptionTax,
			TotalTax:       taxResult.TotalTax,
		})
	}

	var totalImportTax, totalVAT, totalConsumptionTax, totalTax decimal.Decimal
	for _, item := range declarationItems {
		totalImportTax = totalImportTax.Add(item.ImportTax)
		totalVAT = totalVAT.Add(item.VAT)
		totalConsumptionTax = totalConsumptionTax.Add(item.ConsumptionTax)
		totalTax = totalTax.Add(item.TotalTax)
	}

	taxRate := decimal.Zero
	if !totalDeclaredValue.IsZero() {
		taxRate = totalTax.Div(totalDeclaredValue).RoundBank(4)
	}

	declarationID, err := h.saveDeclaration(ctx, &req, declarationItems,
		totalDeclaredValue, totalImportTax, totalVAT, totalConsumptionTax, totalTax, taxRate)
	if err != nil {
		h.logger.Error("Failed to save declaration", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":  "Failed to save declaration",
			"status": models.StatusFailed,
		})
		return
	}

	declaration := &models.Declaration{
		ID:                 declarationID,
		DeclarationNo:      req.DeclarationNo,
		CustomsPort:        req.CustomsPort,
		TotalDeclaredValue: totalDeclaredValue,
		TotalTax:           totalTax,
		RecipientName:      req.RecipientName,
		RecipientPhone:     req.RecipientPhone,
		RecipientIDCard:    req.RecipientIDCard,
		RecipientAddress:   req.RecipientAddress,
	}

	if !h.circuitBreaker.Allow() {
		h.logger.Warn("Circuit breaker is open, rejecting request",
			zap.String("declarationNo", req.DeclarationNo),
		)
		h.updateDeclarationStatus(ctx, declarationID, models.StatusFailed, "", "", nil)
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error":         "Service temporarily unavailable",
			"declarationId": strconv.FormatInt(declarationID, 10),
			"status":        models.StatusFailed,
		})
		return
	}

	customsResp, err := h.javaClient.SubmitToCustoms(ctx, declaration, declarationItems)
	if err != nil {
		h.circuitBreaker.Failure()
		h.logger.Error("Failed to submit to customs via Java gateway",
			zap.Int64("declarationID", declarationID),
			zap.Error(err),
		)
		h.updateDeclarationStatus(ctx, declarationID, models.StatusFailed, "", "", nil)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":         "Failed to submit to customs",
			"declarationId": strconv.FormatInt(declarationID, 10),
			"status":        models.StatusFailed,
		})
		return
	}

	if !customsResp.Success {
		h.circuitBreaker.Success()
		h.logger.Warn("Customs submission failed",
			zap.Int64("declarationID", declarationID),
			zap.String("message", customsResp.Message),
		)
		h.updateDeclarationStatus(ctx, declarationID, models.StatusFailed, "", "", nil)
		c.JSON(http.StatusOK, models.DeclareResponse{
			DeclarationID:      strconv.FormatInt(declarationID, 10),
			DeclarationNo:      req.DeclarationNo,
			Status:             models.StatusFailed,
			TotalDeclaredValue: totalDeclaredValue,
			TotalTax:           totalTax,
			ImportTax:          totalImportTax,
			VAT:                totalVAT,
			ConsumptionTax:     totalConsumptionTax,
			TaxRate:            taxRate,
			Message:            customsResp.Message,
		})
		return
	}

	h.circuitBreaker.Success()

	submittedAt, _ := time.Parse(time.RFC3339, customsResp.SubmittedAt)

	err = h.updateDeclarationStatus(ctx, declarationID, models.StatusSuccess,
		customsResp.CustomsReceiptNo, customsResp.SubmissionID, &submittedAt)
	if err != nil {
		h.logger.Error("Failed to update declaration status to SUCCESS", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":         "Failed to update declaration status",
			"declarationId": strconv.FormatInt(declarationID, 10),
			"status":        models.StatusPending,
		})
		return
	}

	h.logger.Info("Declaration submitted successfully",
		zap.Int64("declarationID", declarationID),
		zap.String("customsReceiptNo", customsResp.CustomsReceiptNo),
	)

	c.JSON(http.StatusOK, models.DeclareResponse{
		DeclarationID:      strconv.FormatInt(declarationID, 10),
		DeclarationNo:      req.DeclarationNo,
		Status:             models.StatusSuccess,
		TotalDeclaredValue: totalDeclaredValue,
		TotalTax:           totalTax,
		ImportTax:          totalImportTax,
		VAT:                totalVAT,
		ConsumptionTax:     totalConsumptionTax,
		TaxRate:            taxRate,
		CustomsReceiptNo:   customsResp.CustomsReceiptNo,
		SubmittedAt:        &submittedAt,
		Message:            "清关申报提交成功",
	})
}

func (h *DeclareHandler) saveDeclaration(ctx context.Context, req *models.DeclareRequest,
	declarationItems []models.DeclarationItem,
	totalDeclaredValue, totalImportTax, totalVAT, totalConsumptionTax, totalTax, taxRate decimal.Decimal) (int64, error) {

	dbCtx, cancel := context.WithTimeout(ctx, h.dbTimeout)
	defer cancel()

	tx, err := database.Pool.Begin(dbCtx)
	if err != nil {
		return 0, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(dbCtx)

	var declarationID int64
	err = tx.QueryRow(dbCtx, `
		INSERT INTO declarations (
			declaration_no, package_no, ecommerce_platform, logistics_company,
			recipient_name, recipient_phone, recipient_id_card, recipient_address,
			customs_port, total_declared_value, import_tax, vat, consumption_tax,
			total_tax, tax_rate, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		RETURNING id
	`,
		req.DeclarationNo, req.PackageNo, req.EcommercePlatform, req.LogisticsCompany,
		req.RecipientName, req.RecipientPhone, req.RecipientIDCard, req.RecipientAddress,
		req.CustomsPort, totalDeclaredValue, totalImportTax, totalVAT, totalConsumptionTax,
		totalTax, taxRate, models.StatusPending,
	).Scan(&declarationID)

	if err != nil {
		return 0, fmt.Errorf("failed to insert declaration: %w", err)
	}

	for i := range declarationItems {
		declarationItems[i].DeclarationID = declarationID
		err = insertDeclarationItem(dbCtx, tx, &declarationItems[i])
		if err != nil {
			return 0, fmt.Errorf("failed to insert declaration item: %w", err)
		}
	}

	if err := tx.Commit(dbCtx); err != nil {
		return 0, fmt.Errorf("failed to commit transaction: %w", err)
	}

	h.logger.Info("Declaration saved to database",
		zap.Int64("declarationID", declarationID),
		zap.String("declarationNo", req.DeclarationNo),
	)

	return declarationID, nil
}

func (h *DeclareHandler) saveDeclarationForManualReview(ctx context.Context, req *models.DeclareRequest, matchResult *models.BlacklistMatchResult) (int64, error) {
	totalDeclaredValue := decimal.Zero
	declarationItems := make([]models.DeclarationItem, 0, len(req.Items))

	for _, item := range req.Items {
		itemTotal := item.UnitPrice.Mul(decimal.NewFromInt(int64(item.Quantity)))
		totalDeclaredValue = totalDeclaredValue.Add(itemTotal)

		declarationItems = append(declarationItems, models.DeclarationItem{
			HSCode:         item.HSCode,
			ItemName:       item.ItemName,
			Quantity:       item.Quantity,
			UnitPrice:      item.UnitPrice,
			Currency:       item.Currency,
			OriginCountry:  item.OriginCountry,
			Weight:         item.Weight,
			ImportTax:      decimal.Zero,
			VAT:            decimal.Zero,
			ConsumptionTax: decimal.Zero,
			TotalTax:       decimal.Zero,
		})
	}

	dbCtx, cancel := context.WithTimeout(ctx, h.dbTimeout)
	defer cancel()

	tx, err := database.Pool.Begin(dbCtx)
	if err != nil {
		return 0, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(dbCtx)

	var declarationID int64
	err = tx.QueryRow(dbCtx, `
		INSERT INTO declarations (
			declaration_no, package_no, ecommerce_platform, logistics_company,
			recipient_name, recipient_phone, recipient_id_card, recipient_address,
			customs_port, total_declared_value, import_tax, vat, consumption_tax,
			total_tax, tax_rate, status, review_reason
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
		RETURNING id
	`,
		req.DeclarationNo, req.PackageNo, req.EcommercePlatform, req.LogisticsCompany,
		req.RecipientName, req.RecipientPhone, req.RecipientIDCard, req.RecipientAddress,
		req.CustomsPort, totalDeclaredValue, decimal.Zero, decimal.Zero, decimal.Zero,
		decimal.Zero, decimal.Zero, models.StatusManualReview, matchResult.Reason,
	).Scan(&declarationID)

	if err != nil {
		return 0, fmt.Errorf("failed to insert declaration: %w", err)
	}

	for i := range declarationItems {
		declarationItems[i].DeclarationID = declarationID
		err = insertDeclarationItem(dbCtx, tx, &declarationItems[i])
		if err != nil {
			return 0, fmt.Errorf("failed to insert declaration item: %w", err)
		}
	}

	for _, match := range matchResult.MatchingItems {
		_, err = tx.Exec(dbCtx, `
			INSERT INTO blacklist_matches (
				declaration_id, item_name, hs_code, origin_country,
				matched_word, matched_region, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, NOW())
		`, declarationID, match.ItemName, match.HSCode, match.OriginCountry,
			match.MatchedWord, match.MatchedRegion)
		if err != nil {
			h.logger.Warn("Failed to insert blacklist match record", zap.Error(err))
		}
	}

	if err := tx.Commit(dbCtx); err != nil {
		return 0, fmt.Errorf("failed to commit transaction: %w", err)
	}

	h.logger.Info("Declaration saved for manual review",
		zap.Int64("declarationID", declarationID),
		zap.String("declarationNo", req.DeclarationNo),
	)

	return declarationID, nil
}

func (h *DeclareHandler) updateDeclarationStatus(ctx context.Context, declarationID int64,
	status models.DeclarationStatus, customsReceiptNo, javaSubmissionID string, submittedAt *time.Time) error {

	dbCtx, cancel := context.WithTimeout(ctx, h.dbTimeout)
	defer cancel()

	tx, err := database.Pool.Begin(dbCtx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(dbCtx)

	var query string
	var args []interface{}

	if status == models.StatusSuccess && submittedAt != nil {
		query = `
			UPDATE declarations 
			SET status = $1, customs_receipt_no = $2, java_submission_id = $3, 
			    submitted_at = $4, updated_at = NOW() 
			WHERE id = $5
		`
		args = []interface{}{status, customsReceiptNo, javaSubmissionID, *submittedAt, declarationID}
	} else {
		query = `
			UPDATE declarations 
			SET status = $1, updated_at = NOW() 
			WHERE id = $2
		`
		args = []interface{}{status, declarationID}
	}

	_, err = tx.Exec(dbCtx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to update declaration status: %w", err)
	}

	if err := tx.Commit(dbCtx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

func insertDeclarationItem(ctx context.Context, tx pgx.Tx, item *models.DeclarationItem) error {
	var itemID int64
	err := tx.QueryRow(ctx, `
		INSERT INTO declaration_items (
			declaration_id, hs_code, item_name, quantity, unit_price,
			currency, origin_country, weight, import_tax, vat,
			consumption_tax, total_tax
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id
	`,
		item.DeclarationID, item.HSCode, item.ItemName, item.Quantity, item.UnitPrice,
		item.Currency, item.OriginCountry, item.Weight, item.ImportTax, item.VAT,
		item.ConsumptionTax, item.TotalTax,
	).Scan(&itemID)

	if err != nil {
		return fmt.Errorf("failed to insert declaration item: %w", err)
	}

	item.ID = itemID
	return nil
}

func (h *DeclareHandler) GetDeclaration(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid declaration ID"})
		return
	}

	ctx := c.Request.Context()
	var decl models.Declaration
	err = database.Pool.QueryRow(ctx, `
		SELECT id, declaration_no, package_no, ecommerce_platform, logistics_company,
		       recipient_name, recipient_phone, recipient_id_card, recipient_address,
		       customs_port, total_declared_value, import_tax, vat, consumption_tax,
		       total_tax, tax_rate, status, customs_receipt_no, java_submission_id,
		       submitted_at, created_at, updated_at
		FROM declarations WHERE id = $1
	`, id).Scan(
		&decl.ID, &decl.DeclarationNo, &decl.PackageNo, &decl.EcommercePlatform,
		&decl.LogisticsCompany, &decl.RecipientName, &decl.RecipientPhone,
		&decl.RecipientIDCard, &decl.RecipientAddress, &decl.CustomsPort,
		&decl.TotalDeclaredValue, &decl.ImportTax, &decl.VAT, &decl.ConsumptionTax,
		&decl.TotalTax, &decl.TaxRate, &decl.Status, &decl.CustomsReceiptNo,
		&decl.JavaSubmissionID, &decl.SubmittedAt, &decl.CreatedAt, &decl.UpdatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Declaration not found"})
			return
		}
		h.logger.Error("Failed to query declaration", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error"})
		return
	}

	c.JSON(http.StatusOK, decl)
}
