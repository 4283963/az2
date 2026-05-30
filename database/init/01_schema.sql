CREATE TABLE IF NOT EXISTS declarations (
    id BIGSERIAL PRIMARY KEY,
    declaration_no VARCHAR(64) UNIQUE NOT NULL,
    package_no VARCHAR(64) NOT NULL,
    ecommerce_platform VARCHAR(64) NOT NULL,
    logistics_company VARCHAR(64) NOT NULL,
    recipient_name VARCHAR(64) NOT NULL,
    recipient_phone VARCHAR(32) NOT NULL,
    recipient_id_card VARCHAR(32) NOT NULL,
    recipient_address VARCHAR(256) NOT NULL,
    customs_port VARCHAR(32) NOT NULL,
    total_declared_value DECIMAL(15,2) NOT NULL DEFAULT 0,
    import_tax DECIMAL(15,2) NOT NULL DEFAULT 0,
    vat DECIMAL(15,2) NOT NULL DEFAULT 0,
    consumption_tax DECIMAL(15,2) NOT NULL DEFAULT 0,
    total_tax DECIMAL(15,2) NOT NULL DEFAULT 0,
    tax_rate DECIMAL(10,4) NOT NULL DEFAULT 0,
    status VARCHAR(32) NOT NULL DEFAULT 'PENDING',
    review_reason TEXT,
    customs_receipt_no VARCHAR(128),
    java_submission_id VARCHAR(128),
    submitted_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS declaration_items (
    id BIGSERIAL PRIMARY KEY,
    declaration_id BIGINT NOT NULL REFERENCES declarations(id) ON DELETE CASCADE,
    hs_code VARCHAR(32) NOT NULL,
    item_name VARCHAR(256) NOT NULL,
    quantity INTEGER NOT NULL,
    unit_price DECIMAL(15,2) NOT NULL,
    currency VARCHAR(8) NOT NULL DEFAULT 'CNY',
    origin_country VARCHAR(64) NOT NULL,
    weight DECIMAL(10,3) NOT NULL DEFAULT 0,
    import_tax DECIMAL(15,2) NOT NULL DEFAULT 0,
    vat DECIMAL(15,2) NOT NULL DEFAULT 0,
    consumption_tax DECIMAL(15,2) NOT NULL DEFAULT 0,
    total_tax DECIMAL(15,2) NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_declarations_declaration_no ON declarations(declaration_no);
CREATE INDEX idx_declarations_status ON declarations(status);
CREATE INDEX idx_declarations_created_at ON declarations(created_at);
CREATE INDEX idx_declaration_items_declaration_id ON declaration_items(declaration_id);
CREATE INDEX idx_declaration_items_hs_code ON declaration_items(hs_code);

CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ language 'plpgsql';

CREATE TRIGGER update_declarations_updated_at BEFORE UPDATE ON declarations
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE IF NOT EXISTS sensitive_words (
    id BIGSERIAL PRIMARY KEY,
    word VARCHAR(128) UNIQUE NOT NULL,
    category VARCHAR(64),
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS sensitive_regions (
    id BIGSERIAL PRIMARY KEY,
    country VARCHAR(128) UNIQUE NOT NULL,
    region VARCHAR(64),
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS blacklist_matches (
    id BIGSERIAL PRIMARY KEY,
    declaration_id BIGINT NOT NULL REFERENCES declarations(id) ON DELETE CASCADE,
    item_name VARCHAR(256) NOT NULL,
    hs_code VARCHAR(32) NOT NULL,
    origin_country VARCHAR(64) NOT NULL,
    matched_word VARCHAR(128) NOT NULL,
    matched_region VARCHAR(128) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_sensitive_words_enabled ON sensitive_words(enabled);
CREATE INDEX idx_sensitive_regions_enabled ON sensitive_regions(enabled);
CREATE INDEX idx_blacklist_matches_declaration_id ON blacklist_matches(declaration_id);
CREATE INDEX idx_blacklist_matches_created_at ON blacklist_matches(created_at);
