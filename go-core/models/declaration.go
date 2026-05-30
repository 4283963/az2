package models

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"
)

type DeclarationStatus string

const (
	StatusPending     DeclarationStatus = "PENDING"
	StatusSubmitted   DeclarationStatus = "SUBMITTED"
	StatusSuccess     DeclarationStatus = "SUCCESS"
	StatusFailed      DeclarationStatus = "FAILED"
	StatusManualReview DeclarationStatus = "MANUAL_REVIEW"
)

type DeclareRequest struct {
	DeclarationNo   string    `json:"declarationNo" binding:"required"`
	PackageNo       string    `json:"packageNo" binding:"required"`
	EcommercePlatform string  `json:"ecommercePlatform" binding:"required"`
	LogisticsCompany string   `json:"logisticsCompany" binding:"required"`
	RecipientName   string    `json:"recipientName" binding:"required"`
	RecipientPhone  string    `json:"recipientPhone" binding:"required"`
	RecipientIDCard string   `json:"recipientIdCard" binding:"required"`
	RecipientAddress string   `json:"recipientAddress" binding:"required"`
	CustomsPort     string    `json:"customsPort" binding:"required"`
	Items           []Item    `json:"items" binding:"required,min=1,dive"`
}

type Item struct {
	HSCode          string          `json:"hsCode" binding:"required"`
	ItemName        string          `json:"itemName" binding:"required"`
	Quantity        int             `json:"quantity" binding:"required,min=1"`
	UnitPrice       decimal.Decimal `json:"unitPrice" binding:"required"`
	Currency        string          `json:"currency" binding:"required"`
	OriginCountry   string          `json:"originCountry" binding:"required"`
	Weight          float64         `json:"weight" binding:"required,min=0"`
}

type DeclareResponse struct {
	DeclarationID   string            `json:"declarationId"`
	DeclarationNo   string            `json:"declarationNo"`
	Status          DeclarationStatus `json:"status"`
	TotalDeclaredValue decimal.Decimal `json:"totalDeclaredValue"`
	TotalTax        decimal.Decimal   `json:"totalTax"`
	ImportTax       decimal.Decimal   `json:"importTax"`
	VAT             decimal.Decimal   `json:"vat"`
	ConsumptionTax  decimal.Decimal   `json:"consumptionTax"`
	TaxRate         decimal.Decimal   `json:"taxRate"`
	CustomsReceiptNo string           `json:"customsReceiptNo,omitempty"`
	SubmittedAt     *time.Time        `json:"submittedAt,omitempty"`
	Message         string            `json:"message,omitempty"`
}

type Declaration struct {
	ID                  int64             `db:"id"`
	DeclarationNo       string            `db:"declaration_no"`
	PackageNo           string            `db:"package_no"`
	EcommercePlatform   string            `db:"ecommerce_platform"`
	LogisticsCompany    string            `db:"logistics_company"`
	RecipientName       string            `db:"recipient_name"`
	RecipientPhone      string            `db:"recipient_phone"`
	RecipientIDCard     string            `db:"recipient_id_card"`
	RecipientAddress    string            `db:"recipient_address"`
	CustomsPort         string            `db:"customs_port"`
	TotalDeclaredValue  decimal.Decimal   `db:"total_declared_value"`
	ImportTax           decimal.Decimal   `db:"import_tax"`
	VAT                 decimal.Decimal   `db:"vat"`
	ConsumptionTax      decimal.Decimal   `db:"consumption_tax"`
	TotalTax            decimal.Decimal   `db:"total_tax"`
	TaxRate             decimal.Decimal   `db:"tax_rate"`
	Status              DeclarationStatus `db:"status"`
	ReviewReason        string            `db:"review_reason"`
	CustomsReceiptNo    string            `db:"customs_receipt_no"`
	JavaSubmissionID    string            `db:"java_submission_id"`
	SubmittedAt         pgtype.Timestamptz `db:"submitted_at"`
	CreatedAt           pgtype.Timestamptz `db:"created_at"`
	UpdatedAt           pgtype.Timestamptz `db:"updated_at"`
}

type DeclarationItem struct {
	ID              int64           `db:"id"`
	DeclarationID   int64           `db:"declaration_id"`
	HSCode          string          `db:"hs_code"`
	ItemName        string          `db:"item_name"`
	Quantity        int             `db:"quantity"`
	UnitPrice       decimal.Decimal `db:"unit_price"`
	Currency        string          `db:"currency"`
	OriginCountry   string          `db:"origin_country"`
	Weight          float64         `db:"weight"`
	ImportTax       decimal.Decimal `db:"import_tax"`
	VAT             decimal.Decimal `db:"vat"`
	ConsumptionTax  decimal.Decimal `db:"consumption_tax"`
	TotalTax        decimal.Decimal `db:"total_tax"`
}

type BlacklistMatchResult struct {
	Matched        bool
	MatchedWords   []string
	MatchedRegions []string
	MatchingItems  []BlacklistItemMatch
	Reason         string
}

type BlacklistItemMatch struct {
	ItemName       string
	HSCode         string
	OriginCountry  string
	MatchedWord    string
	MatchedRegion  string
}

type SensitiveWord struct {
	ID        int64  `json:"id"`
	Word      string `json:"word" binding:"required"`
	Category  string `json:"category"`
	Enabled   bool   `json:"enabled"`
	CreatedAt string `json:"createdAt,omitempty"`
}

type SensitiveRegion struct {
	ID        int64  `json:"id"`
	Country   string `json:"country" binding:"required"`
	Region    string `json:"region"`
	Enabled   bool   `json:"enabled"`
	CreatedAt string `json:"createdAt,omitempty"`
}

type EmailNotification struct {
	To          string   `json:"to"`
	Subject     string   `json:"subject"`
	Body        string   `json:"body"`
	IsUrgent    bool     `json:"isUrgent"`
	Attachments []string `json:"attachments,omitempty"`
}
