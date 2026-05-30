package engine

import (
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"go.uber.org/zap"
)

type TaxRule struct {
	HSCodePrefix string
	MinValue     decimal.Decimal
	MaxValue     decimal.Decimal
	OriginCountry string
	ImportTaxRate decimal.Decimal
	VATRate       decimal.Decimal
	ConsumptionTaxRate decimal.Decimal
}

type TaxCalculationResult struct {
	ImportTax        decimal.Decimal
	VAT              decimal.Decimal
	ConsumptionTax   decimal.Decimal
	TotalTax         decimal.Decimal
	TaxRate          decimal.Decimal
	AppliedRules     []string
}

type TaxEngine struct {
	rules  []TaxRule
	logger *zap.Logger
}

func NewTaxEngine(logger *zap.Logger) *TaxEngine {
	engine := &TaxEngine{
		logger: logger,
		rules:  loadDefaultRules(),
	}
	return engine
}

func loadDefaultRules() []TaxRule {
	return []TaxRule{
		{
			HSCodePrefix:        "8517",
			MinValue:            decimal.Zero,
			MaxValue:            decimal.NewFromInt(5000),
			OriginCountry:       "",
			ImportTaxRate:       decimal.NewFromFloat(0.0),
			VATRate:             decimal.NewFromFloat(0.13),
			ConsumptionTaxRate:  decimal.Zero,
		},
		{
			HSCodePrefix:        "8525",
			MinValue:            decimal.Zero,
			MaxValue:            decimal.NewFromInt(5000),
			OriginCountry:       "",
			ImportTaxRate:       decimal.NewFromFloat(0.15),
			VATRate:             decimal.NewFromFloat(0.13),
			ConsumptionTaxRate:  decimal.Zero,
		},
		{
			HSCodePrefix:        "3304",
			MinValue:            decimal.Zero,
			MaxValue:            decimal.NewFromInt(2000),
			OriginCountry:       "",
			ImportTaxRate:       decimal.NewFromFloat(0.05),
			VATRate:             decimal.NewFromFloat(0.13),
			ConsumptionTaxRate:  decimal.NewFromFloat(0.15),
		},
		{
			HSCodePrefix:        "61",
			MinValue:            decimal.Zero,
			MaxValue:            decimal.NewFromInt(2000),
			OriginCountry:       "",
			ImportTaxRate:       decimal.NewFromFloat(0.1),
			VATRate:             decimal.NewFromFloat(0.13),
			ConsumptionTaxRate:  decimal.Zero,
		},
		{
			HSCodePrefix:        "",
			MinValue:            decimal.Zero,
			MaxValue:            decimal.NewFromInt(50),
			OriginCountry:       "",
			ImportTaxRate:       decimal.Zero,
			VATRate:             decimal.Zero,
			ConsumptionTaxRate:  decimal.Zero,
		},
		{
			HSCodePrefix:        "",
			MinValue:            decimal.NewFromInt(50),
			MaxValue:            decimal.NewFromInt(2000),
			OriginCountry:       "",
			ImportTaxRate:       decimal.NewFromFloat(0.09),
			VATRate:             decimal.NewFromFloat(0.13),
			ConsumptionTaxRate:  decimal.Zero,
		},
		{
			HSCodePrefix:        "",
			MinValue:            decimal.NewFromInt(2000),
			MaxValue:            decimal.NewFromInt(1000000),
			OriginCountry:       "",
			ImportTaxRate:       decimal.NewFromFloat(0.2),
			VATRate:             decimal.NewFromFloat(0.13),
			ConsumptionTaxRate:  decimal.Zero,
		},
	}
}

func (e *TaxEngine) CalculateTax(hsCode string, declaredValue decimal.Decimal, originCountry string) (*TaxCalculationResult, error) {
	var appliedRules []string
	var importTaxRate, vatRate, consumptionTaxRate decimal.Decimal

	found := false
	for _, rule := range e.rules {
		if e.ruleMatches(rule, hsCode, declaredValue, originCountry) {
			importTaxRate = rule.ImportTaxRate
			vatRate = rule.VATRate
			consumptionTaxRate = rule.ConsumptionTaxRate
			appliedRules = append(appliedRules, fmt.Sprintf("HS前缀: %s, 货值范围: %s-%s",
				rule.HSCodePrefix, rule.MinValue.String(), rule.MaxValue.String()))
			found = true
			break
		}
	}

	if !found {
		importTaxRate = decimal.NewFromFloat(0.2)
		vatRate = decimal.NewFromFloat(0.13)
		appliedRules = append(appliedRules, "默认税率规则")
	}

	importTax := declaredValue.Mul(importTaxRate)
	vat := declaredValue.Add(importTax).Mul(vatRate)
	consumptionTax := decimal.Zero
	if !consumptionTaxRate.IsZero() {
		consumptionTax = declaredValue.Add(importTax).Div(decimal.NewFromInt(1).Sub(consumptionTaxRate)).Mul(consumptionTaxRate)
	}

	totalTax := importTax.Add(vat).Add(consumptionTax)
	taxRate := totalTax.Div(declaredValue)

	e.logger.Debug("Tax calculation completed",
		zap.String("hsCode", hsCode),
		zap.String("declaredValue", declaredValue.String()),
		zap.String("totalTax", totalTax.String()),
		zap.String("taxRate", taxRate.String()),
	)

	return &TaxCalculationResult{
		ImportTax:      importTax.RoundBank(2),
		VAT:            vat.RoundBank(2),
		ConsumptionTax: consumptionTax.RoundBank(2),
		TotalTax:       totalTax.RoundBank(2),
		TaxRate:        taxRate.RoundBank(4),
		AppliedRules:   appliedRules,
	}, nil
}

func (e *TaxEngine) ruleMatches(rule TaxRule, hsCode string, declaredValue decimal.Decimal, originCountry string) bool {
	if rule.HSCodePrefix != "" && !strings.HasPrefix(hsCode, rule.HSCodePrefix) {
		return false
	}

	if rule.OriginCountry != "" && !strings.EqualFold(rule.OriginCountry, originCountry) {
		return false
	}

	if declaredValue.LessThan(rule.MinValue) {
		return false
	}

	if declaredValue.GreaterThan(rule.MaxValue) {
		return false
	}

	return true
}
