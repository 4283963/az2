package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"customs-go-core/config"
	"customs-go-core/models"

	"go.uber.org/zap"
)

type EmailClient struct {
	apiURL     string
	apiKey     string
	dutyEmail  string
	httpClient *http.Client
	logger     *zap.Logger
}

func NewEmailClient(cfg *config.Config, logger *zap.Logger) *EmailClient {
	transport := &http.Transport{
		MaxIdleConns:        50,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 3 * time.Second,
		DisableKeepAlives:   false,
	}

	return &EmailClient{
		apiURL:    cfg.EmailAPIURL,
		apiKey:    cfg.EmailAPIKey,
		dutyEmail: cfg.DutyOfficerEmail,
		httpClient: &http.Client{
			Timeout:   cfg.EmailTimeout,
			Transport: transport,
		},
		logger: logger,
	}
}

type sendEmailRequest struct {
	To          string   `json:"to"`
	Subject     string   `json:"subject"`
	Body        string   `json:"body"`
	IsUrgent    bool     `json:"isUrgent"`
	Priority    string   `json:"priority"`
	Attachments []string `json:"attachments,omitempty"`
}

type sendEmailResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	EmailID string `json:"emailId,omitempty"`
}

func (c *EmailClient) SendUrgentNotification(ctx context.Context, req *models.EmailNotification) error {
	emailReq := sendEmailRequest{
		To:          req.To,
		Subject:     req.Subject,
		Body:        req.Body,
		IsUrgent:    req.IsUrgent,
		Priority:    "high",
		Attachments: req.Attachments,
	}

	body, err := json.Marshal(emailReq)
	if err != nil {
		return fmt.Errorf("failed to marshal email request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.apiURL, bytes.NewBuffer(body))
	if err != nil {
		return fmt.Errorf("failed to create email request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-API-Key", c.apiKey)
	httpReq.Header.Set("X-Urgent", "true")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("failed to send email: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("email service returned status %d", resp.StatusCode)
	}

	var emailResp sendEmailResponse
	if err := json.NewDecoder(resp.Body).Decode(&emailResp); err != nil {
		return fmt.Errorf("failed to decode email response: %w", err)
	}

	if !emailResp.Success {
		return fmt.Errorf("email service failed: %s", emailResp.Message)
	}

	c.logger.Info("Urgent email sent successfully",
		zap.String("to", req.To),
		zap.String("subject", req.Subject),
		zap.String("emailId", emailResp.EmailID),
	)

	return nil
}

func (c *EmailClient) SendBlacklistAlert(ctx context.Context, declarationNo string, matchResult *models.BlacklistMatchResult) error {
	body := c.buildBlacklistEmailBody(declarationNo, matchResult)

	emailReq := &models.EmailNotification{
		To:       c.dutyEmail,
		Subject:  fmt.Sprintf("【加急】报关单 %s 命中敏感黑名单，需人工复核", declarationNo),
		Body:     body,
		IsUrgent: true,
	}

	return c.SendUrgentNotification(ctx, emailReq)
}

func (c *EmailClient) buildBlacklistEmailBody(declarationNo string, matchResult *models.BlacklistMatchResult) string {
	body := fmt.Sprintf(`<html>
<head>
    <meta charset="UTF-8">
    <style>
        body { font-family: Arial, sans-serif; line-height: 1.6; }
        .header { background-color: #dc3545; color: white; padding: 15px; font-size: 18px; font-weight: bold; }
        .content { padding: 20px; }
        .alert { background-color: #fff3cd; border: 1px solid #ffeeba; padding: 15px; margin: 15px 0; border-radius: 4px; }
        .item { background-color: #f8f9fa; padding: 10px; margin: 10px 0; border-left: 4px solid #dc3545; }
        .label { font-weight: bold; color: #6c757d; }
        .value { color: #212529; }
        .footer { margin-top: 20px; color: #6c757d; font-size: 12px; }
    </style>
</head>
<body>
    <div class="header">⚠️  敏感商品黑名单预警 - 加急处理</div>
    <div class="content">
        <p>尊敬的值班关务员：</p>
        <p>以下报关单在自动清关过程中命中敏感黑名单，已自动转入<strong>人工复核</strong>状态，请注意及时处理：</p>
        
        <div class="alert">
            <p><span class="label">报关单号：</span><span class="value">%s</span></p>
            <p><span class="label">命中敏感词：</span><span class="value" style="color: #dc3545;">%v</span></p>
            <p><span class="label">命中敏感地区：</span><span class="value" style="color: #dc3545;">%v</span></p>
        </div>

        <h3>敏感商品明细：</h3>`, declarationNo, matchResult.MatchedWords, matchResult.MatchedRegions)

	for i, item := range matchResult.MatchingItems {
		body += fmt.Sprintf(`
        <div class="item">
            <p><span class="label">序号：</span><span class="value">%d</span></p>
            <p><span class="label">商品名称：</span><span class="value">%s</span></p>
            <p><span class="label">HS编码：</span><span class="value">%s</span></p>
            <p><span class="label">原产国：</span><span class="value">%s</span></p>
            <p><span class="label">匹配敏感词：</span><span class="value" style="color: #dc3545;">%s</span></p>
            <p><span class="label">匹配敏感地区：</span><span class="value" style="color: #dc3545;">%s</span></p>
        </div>`, i+1, item.ItemName, item.HSCode, item.OriginCountry, item.MatchedWord, item.MatchedRegion)
	}

	body += `
        <div class="footer">
            <p>此邮件由清关系统自动发送，请立即登录系统进行人工复核处理。</p>
            <p>系统时间：` + time.Now().Format("2006-01-02 15:04:05") + `</p>
        </div>
    </div>
</body>
</html>`

	return body
}

func (c *EmailClient) GetDutyOfficerEmail() string {
	return c.dutyEmail
}
