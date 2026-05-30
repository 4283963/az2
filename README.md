# 跨境电商清关申报与税率核算系统

## 系统架构

本系统是一个多海关口岸自动清关申报与税率核算系统，采用微服务架构设计：

```
┌─────────────────┐      ┌─────────────────┐      ┌─────────────────┐
│   业务系统      │─────▶│  Go 核心服务    │─────▶│  Java 网关服务  │
│ (HTTP API)      │      │ (高并发申报)    │      │ (海关对接)      │
└─────────────────┘      └────────┬────────┘      └────────┬────────┘
                                  │                        │
                                  ▼                        ▼
                           ┌───────────────┐        ┌───────────────┐
                           │  PostgreSQL   │        │  海关系统Mock │
                           │   数据库      │        │    (模拟)     │
                           └───────────────┘        └───────────────┘
```

### 核心模块

1. **Go 申报核心模块** (`go-core/`)
   - HTTP API 服务 (Gin 框架)
   - 税率规则引擎
   - 数据库事务管理
   - 与 Java 模块通信

2. **Java 海关对接模块** (`java-gateway/`)
   - Spring Boot 应用
   - 敏感数据脱敏
   - 数据加签加密
   - 海关系统对接 (Mock)

3. **PostgreSQL 数据库** (`database/`)
   - 报关单数据存储
   - 商品明细存储
   - 税率计算结果持久化

## 快速开始

### 环境要求

- Docker & Docker Compose
- Go 1.21+ (本地开发)
- JDK 11+ (本地开发)
- PostgreSQL 15+

### 一键启动

```bash
docker-compose up -d
```

### 服务端口

| 服务 | 端口 | 说明 |
|------|------|------|
| Go 核心服务 | 8080 | 申报 API |
| Java 网关服务 | 8081 | 海关对接 |
| PostgreSQL | 5432 | 数据库 |

## API 接口

### Go 核心服务

#### 1. 提交清关申报

**POST** `/api/v1/declare`

请求示例：
```json
{
  "declarationNo": "DECLARE202401010001",
  "packageNo": "PKG202401010001",
  "ecommercePlatform": "AMAZON",
  "logisticsCompany": "SF_EXPRESS",
  "recipientName": "张三",
  "recipientPhone": "13800138000",
  "recipientIdCard": "110101199001011234",
  "recipientAddress": "北京市朝阳区建国路88号",
  "customsPort": "SHANGHAI_PORT",
  "items": [
    {
      "hsCode": "85171210",
      "itemName": "智能手机",
      "quantity": 1,
      "unitPrice": 1500.00,
      "currency": "CNY",
      "originCountry": "CN",
      "weight": 0.25
    }
  ]
}
```

响应示例：
```json
{
  "declarationId": "1",
  "declarationNo": "DECLARE202401010001",
  "status": "SUCCESS",
  "totalDeclaredValue": 1500.00,
  "totalTax": 195.00,
  "importTax": 0.00,
  "vat": 195.00,
  "consumptionTax": 0.00,
  "taxRate": 0.13,
  "customsReceiptNo": "SHAN17040672000001234",
  "submittedAt": "2024-01-01T12:00:00Z",
  "message": "清关申报提交成功"
}
```

#### 2. 查询申报单详情

**GET** `/api/v1/declaration/:id`

#### 3. 健康检查

**GET** `/health`

### Java 网关服务

#### 1. 提交海关申报

**POST** `/api/v1/customs/submit`

#### 2. 查询申报状态

**GET** `/api/v1/customs/status/:submissionId`

#### 3. 健康检查

**GET** `/health`

## 税率规则引擎

系统内置税率规则，根据 HS 编码、申报价值、原产国计算综合税率：

| HS 编码前缀 | 货值范围 | 进口税率 | 增值税率 | 消费税率 |
|------------|----------|----------|----------|----------|
| 8517 (手机) | 0-5000 | 0% | 13% | 0% |
| 8525 (相机) | 0-5000 | 15% | 13% | 0% |
| 3304 (化妆品) | 0-2000 | 5% | 13% | 15% |
| 61 (服装) | 0-2000 | 10% | 13% | 0% |
| 默认 | 0-50 | 0% | 0% | 0% |
| 默认 | 50-2000 | 9% | 13% | 0% |
| 默认 | 2000+ | 20% | 13% | 0% |

## 数据安全

### 数据脱敏

- 姓名：张**
- 手机号：138****8000
- 身份证号：110101********1234
- 地址：北京市朝***

### 加签加密

- AES 加密敏感数据
- SHA256 数字签名
- 时间戳防重放攻击

## 数据库设计

### declarations 表

| 字段 | 类型 | 说明 |
|------|------|------|
| id | bigint | 主键 |
| declaration_no | varchar | 申报单号 |
| status | varchar | 状态 (PENDING/SUBMITTED/SUCCESS/FAILED) |
| total_declared_value | decimal | 申报总价值 |
| total_tax | decimal | 总税费 |
| customs_receipt_no | varchar | 海关回执号 |

### declaration_items 表

存储申报单商品明细，包含 HS 编码、数量、单价、各项税费等。

## 测试示例

```bash
# 提交申报
curl -X POST http://localhost:8080/api/v1/declare \
  -H "Content-Type: application/json" \
  -d @- <<EOF
{
  "declarationNo": "TEST$(date +%s)",
  "packageNo": "PKG$(date +%s)",
  "ecommercePlatform": "TEST_PLATFORM",
  "logisticsCompany": "TEST_LOGISTICS",
  "recipientName": "张三",
  "recipientPhone": "13800138000",
  "recipientIdCard": "110101199001011234",
  "recipientAddress": "北京市朝阳区测试地址",
  "customsPort": "SHANGHAI",
  "items": [
    {
      "hsCode": "85171210",
      "itemName": "测试商品",
      "quantity": 1,
      "unitPrice": 1000,
      "currency": "CNY",
      "originCountry": "CN",
      "weight": 0.5
    }
  ]
}
EOF
```

## 项目结构

```
az2/
├── docker-compose.yml
├── go-core/
│   ├── main.go
│   ├── go.mod
│   ├── Dockerfile
│   ├── config/
│   ├── database/
│   ├── engine/
│   ├── handler/
│   ├── client/
│   └── models/
├── java-gateway/
│   ├── pom.xml
│   ├── Dockerfile
│   └── src/main/java/
│       └── com/customs/gateway/
│           ├── controller/
│           ├── service/
│           └── dto/
└── database/
    └── init/
        ├── 01_schema.sql
        └── 02_sample_data.sql
```
