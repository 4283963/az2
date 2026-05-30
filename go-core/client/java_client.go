package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"customs-go-core/config"
	"customs-go-core/models"

	"go.uber.org/zap"
)

type JavaGatewayClient struct {
	baseURL        string
	httpClient     *http.Client
	logger         *zap.Logger
	maxRetry       int
	retryBackoff   time.Duration
}

var ErrCircuitOpen = errors.New("circuit breaker is open")
var errConnectionRefused = errors.New("connection refused")

type CustomsSubmissionRequest struct {
	DeclarationID   int64              `json:"declarationId"`
	DeclarationNo   string             `json:"declarationNo"`
	CustomsPort     string             `json:"customsPort"`
	TotalDeclaredValue string          `json:"totalDeclaredValue"`
	TotalTax        string             `json:"totalTax"`
	RecipientName   string             `json:"recipientName"`
	RecipientPhone  string             `json:"recipientPhone"`
	RecipientIDCard string             `json:"recipientIdCard"`
	RecipientAddress string            `json:"recipientAddress"`
	Items           []SubmissionItem   `json:"items"`
}

type SubmissionItem struct {
	HSCode        string `json:"hsCode"`
	ItemName      string `json:"itemName"`
	Quantity      int    `json:"quantity"`
	UnitPrice     string `json:"unitPrice"`
	OriginCountry string `json:"originCountry"`
}

type CustomsSubmissionResponse struct {
	Success         bool   `json:"success"`
	SubmissionID    string `json:"submissionId"`
	CustomsReceiptNo string `json:"customsReceiptNo"`
	Message         string `json:"message"`
	SubmittedAt     string `json:"submittedAt"`
}

func NewJavaGatewayClient(cfg *config.Config, logger *zap.Logger) *JavaGatewayClient {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   3 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:          cfg.JavaHTTPMaxIdleConns,
		MaxIdleConnsPerHost:   cfg.JavaHTTPMaxIdlePerHost,
		MaxConnsPerHost:       cfg.JavaHTTPMaxIdlePerHost * 2,
		IdleConnTimeout:       cfg.JavaHTTPIdleTimeout,
		TLSHandshakeTimeout:   3 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DisableKeepAlives:     false,
		ForceAttemptHTTP2:     true,
	}

	return &JavaGatewayClient{
		baseURL: cfg.JavaAPIURL,
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   cfg.JavaHTTPTimeout,
		},
		logger:       logger,
		maxRetry:     cfg.JavaHTTPMaxRetryAttempts,
		retryBackoff: cfg.JavaHTTPRetryBackoff,
	}
}

func isRetryableError(err error) bool {
	if err == nil {
		return false
	}
	var netErr *net.OpError
	if errors.As(err, &netErr) {
		if netErr.Timeout() {
			return true
		}
		if errors.Is(netErr.Err, errConnectionRefused) {
			return true
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	return false
}

func isRetryableStatusCode(statusCode int) bool {
	return statusCode == http.StatusRequestTimeout ||
		statusCode == http.StatusTooManyRequests ||
		statusCode >= http.StatusInternalServerError
}

func (c *JavaGatewayClient) SubmitToCustoms(ctx context.Context, declaration *models.Declaration, items []models.DeclarationItem) (*CustomsSubmissionResponse, error) {
	url := fmt.Sprintf("%s/api/v1/customs/submit", c.baseURL)

	submissionItems := make([]SubmissionItem, len(items))
	for i, item := range items {
		submissionItems[i] = SubmissionItem{
			HSCode:        item.HSCode,
			ItemName:      item.ItemName,
			Quantity:      item.Quantity,
			UnitPrice:     item.UnitPrice.String(),
			OriginCountry: item.OriginCountry,
		}
	}

	req := CustomsSubmissionRequest{
		DeclarationID:       declaration.ID,
		DeclarationNo:       declaration.DeclarationNo,
		CustomsPort:         declaration.CustomsPort,
		TotalDeclaredValue:  declaration.TotalDeclaredValue.String(),
		TotalTax:            declaration.TotalTax.String(),
		RecipientName:       declaration.RecipientName,
		RecipientPhone:      declaration.RecipientPhone,
		RecipientIDCard:     declaration.RecipientIDCard,
		RecipientAddress:    declaration.RecipientAddress,
		Items:               submissionItems,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	var lastErr error
	var lastResp *CustomsSubmissionResponse

	for attempt := 0; attempt < c.maxRetry; attempt++ {
		if attempt > 0 {
			backoff := c.retryBackoff * time.Duration(attempt)
			c.logger.Warn("Retrying Java gateway submission",
				zap.String("declarationNo", declaration.DeclarationNo),
				zap.Int("attempt", attempt),
				zap.Duration("backoff", backoff),
				zap.Error(lastErr),
			)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}

		resp, err := c.doRequest(ctx, url, body)
		if err != nil {
			lastErr = err
			if isRetryableError(err) && attempt < c.maxRetry-1 {
				continue
			}
			return nil, fmt.Errorf("failed after %d attempts: %w", attempt+1, err)
		}

		if isRetryableStatusCode(resp.StatusCode) && attempt < c.maxRetry-1 {
			lastErr = fmt.Errorf("unexpected status code: %d", resp.StatusCode)
			resp.Body.Close()
			continue
		}

		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
		}

		var result CustomsSubmissionResponse
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			resp.Body.Close()
			lastErr = fmt.Errorf("failed to decode response: %w", err)
			if attempt < c.maxRetry-1 {
				continue
			}
			return nil, lastErr
		}
		resp.Body.Close()

		c.logger.Info("Received response from Java gateway",
			zap.String("declarationNo", declaration.DeclarationNo),
			zap.Bool("success", result.Success),
			zap.String("submissionId", result.SubmissionID),
			zap.Int("attempts", attempt+1),
		)

		lastResp = &result
		lastErr = nil
		break
	}

	if lastErr != nil {
		return nil, lastErr
	}
	return lastResp, nil
}

func (c *JavaGatewayClient) doRequest(ctx context.Context, url string, body []byte) (*http.Response, error) {
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Connection", "keep-alive")

	c.logger.Debug("Submitting declaration to Java gateway",
		zap.String("url", url),
		zap.Int("bodySize", len(body)),
	)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		var netErr *net.OpError
		if errors.As(err, &netErr) {
			if connErr, ok := netErr.Err.(*net.DNSError); ok {
				c.logger.Error("DNS resolution error", zap.Error(connErr))
			}
		}
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	return resp, nil
}
