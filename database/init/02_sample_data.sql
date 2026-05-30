INSERT INTO declarations (
    declaration_no, package_no, ecommerce_platform, logistics_company,
    recipient_name, recipient_phone, recipient_id_card, recipient_address,
    customs_port, total_declared_value, import_tax, vat, consumption_tax,
    total_tax, tax_rate, status
) VALUES (
    'DECLARE202401010001', 'PKG202401010001', 'AMAZON', 'SF_EXPRESS',
    '张三', '13800138000', '110101199001011234', '北京市朝阳区建国路88号',
    'SHANGHAI_PORT', 1500.00, 135.00, 212.55, 0.00,
    347.55, 0.2317, 'SUCCESS'
);

INSERT INTO declaration_items (
    declaration_id, hs_code, item_name, quantity, unit_price,
    currency, origin_country, weight, import_tax, vat, consumption_tax, total_tax
) VALUES (
    1, '85171210', '智能手机', 1, 1500.00,
    'CNY', 'CN', 0.25, 0.00, 195.00, 0.00, 195.00
);

INSERT INTO sensitive_words (word, category, enabled) VALUES
    ('无人机', '航空器材', true),
    ('蓄电池', '危险品', true),
    ('锂电池', '危险品', true),
    ('电池', '危险品', true),
    ('仿真枪', '武器', true),
    ('管制刀具', '武器', true),
    ('毒品', '违禁品', true),
    ('大麻', '违禁品', true),
    ('象牙', '濒危物种', true),
    ('犀牛角', '濒危物种', true),
    ('烟花爆竹', '危险品', true),
    ('酒精', '危险品', true);

INSERT INTO sensitive_regions (country, region, enabled) VALUES
    ('朝鲜', '东亚', true),
    ('伊朗', '中东', true),
    ('叙利亚', '中东', true),
    ('苏丹', '非洲', true),
    ('索马里', '非洲', true),
    ('也门', '中东', true),
    ('利比亚', '中东', true),
    ('古巴', '美洲', true),
    ('克里米亚', '东欧', true),
    ('阿富汗', '中亚', true),
    ('伊拉克', '中东', true),
    ('南苏丹', '非洲', true);
