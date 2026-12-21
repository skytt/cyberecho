# Tesla Fleet 端到端测试流程

## 概览

CyberEcho 的 Tesla Fleet 集成由两个进程协作完成：


| 进程              | 入口           | 职责                                           |
| --------------- | ------------ | -------------------------------------------- |
| `cmd/api`       | HTTP API     | 用户 OAuth 绑定、配置下发                             |
| `cmd/collector` | 后台进程         | REST 轮询采集 + 内嵌 Fleet Telemetry WebSocket 接收   |


完整流程分 5 个阶段，按顺序执行。

---

## 阶段 0：前置准备（一次性）

### 0.1 生成 ECDSA P-256 密钥对

```bash
openssl ecparam -name prime256v1 -genkey -noout -out private-key.pem
openssl ec -in private-key.pem -pubout -out public-key.pem
```

- `public-key.pem` → 托管到 `.well-known` 端点，用于 virtual key 配对验证
- `private-key.pem` → 仅服务端持有，用于 `fleet_telemetry_config_jws` 等控车/配置 API 的 JWS 签名（Tesla.SS256 Schnorr/P256，通过 `vehicle-command` SDK 本地完成）

### 0.2 Tesla Developer Portal 注册应用

- 访问 [https://developer.tesla.com](https://developer.tesla.com) → 创建应用
- 记录 `client_id`、`client_secret`
- 设置 `redirect_uri` = `https://<api-domain>/oauth/tesla/callback`
- 设置 `allowed_origin` = `https://<api-domain>`

### 0.3 Telemetry TLS 证书

Telemetry receiver 需要自己的 TLS 证书（域名与 `telemetry_base_url` 一致）。
同时需要 Tesla 的客户端 CA 证书用于 mTLS 验证。

```bash
# 生产环境用 Let's Encrypt 或你的 CA
# Tesla 客户端 CA 从 https://developer.tesla.com 文档获取
```

### 0.4 完善 config.yaml

```yaml
tesla_fleet:
  public_key_file: "/path/to/public-key.pem"
  private_key_file: "/path/to/private-key.pem"  # JWS 签名用，控车/telemetry config 必需
  cn:
    client_id: "<your-client-id>"
    client_secret: "<your-client-secret>"
    audience: "https://fleet-api.prd.cn.vn.cloud.tesla.cn"
    base_url: "https://<api-domain>"
    telemetry_base_url: "https://<telemetry-domain>"
    api_host: "https://fleet-api.prd.cn.vn.cloud.tesla.cn"
  global:
    client_id: "<your-client-id>"
    client_secret: "<your-client-secret>"
    audience: "https://fleet-api.prd.na.vn.cloud.tesla.com"
    base_url: "https://<api-domain>"
    telemetry_base_url: "https://<telemetry-domain>"

telemetry:
  port: 8081
  server_cert_file: "/path/to/telemetry/fullchain.pem"
  server_key_file: "/path/to/telemetry/privkey.pem"
  client_ca_file: "/path/to/tesla-client-ca.pem"
  require_client_cert: true
```

### 0.5 Partner 注册

Partner 注册是应用级一次性操作，不是用户操作。
当前没有对外 API，需通过脚本或 CLI 调用：

```go
client, _ := tesla.NewPartnerAccountClient("cn", fleetConfig)
client.Register(ctx, "<api-domain>")
```

需要 `partner_token`（从 Tesla Developer Portal 获取）和 `base_url`（与公钥所在域名一致）。

### 0.6 .well-known 公钥验证

API 服务自动在以下路径暴露公钥：public-key.pem

```
GET https://<api-domain>/.well-known/appspecific/com.tesla.3p.public-key.pem
```

验证：

```bash
curl -sS https://<api-domain>/.well-known/appspecific/com.tesla.3p.public-key.pem
# 应返回 PEM 格式的 ECDSA P-256 公钥
```

---

## 阶段 1：用户 OAuth 绑定

```
小程序                           API 服务                        Tesla
  │                                │                               │
  ├─POST /auth/tesla/bind-sessions─▶│ 创建 session + PKCE            │
  │◀── { session_id, bind_url } ──┤                               │
  │                                │                               │
  │  用户浏览器打开 bind_url         │                               │
  │  ─── GET /bind/tesla/start ───▶│                               │
  │                                ├── 302 Tesla OAuth ──────────▶│
  │                                │                               │
  │                                │◀── callback?code=xxx&state=yyy│
  │                                ├── ExchangeCode ─────────────▶│
  │                                │◀── { access_token, refresh } ─│
  │                                ├── ListVehicles ─────────────▶│
  │                                │◀── [ { vin, name, ... } ] ───│
  │                                │                               │
  │                                │ 存储 credential + cars         │
  │                                │ pg_notify → collector start   │
  │                                │                               │
  ├─GET /bind-sessions/:session_id─▶│                               │
  │◀── status: "succeeded" ────────┤                               │
```

### 验证方法

```sql
-- 确认凭证已落库
SELECT * FROM tesla_credentials WHERE user_id = <uid>;

-- 确认车辆已绑定
SELECT * FROM cars WHERE api_type = 'fleet';

-- 确认 collector 已启动
-- 查看 collector 日志是否有 "start" 事件
```

---

## 阶段 2：REST 轮询验证（无需 Virtual Key）

Fleet 车辆默认走 REST 轮询（`FleetAPI.StreamVehicle()` 返回 `ErrStreamingNotSupported`）。
在配对 Virtual Key 之前，只读接口已可用。

### 验证方法

- Collector 是否成功启动
- `GetVehicle()` / `GetVehicleData()` 是否返回数据
- `positions`、`drives`、`states` 表是否有新记录
- 检查是否出现 `401/403`、`vehicle unavailable`

> 这一步验证的是"只读能力可用"，不代表 command / telemetry 已可用。

---

## 阶段 3：Virtual Key 配对

Virtual Key 配对是车辆级操作，telemetry 和 vehicle commands 都依赖它。

### 方法

构建配对链接并在 Tesla App 中打开：

```
https://tesla.com/_ak/<api-domain>?vin=<VIN>
```

代码中 `tesla.PairingURL(baseURL, vin)` 可生成此链接。

---

## 阶段 4：Fleet Telemetry 配置与接收

### 4.1 启动 Telemetry Receiver

Telemetry WebSocket server 已内嵌在 collector 进程中，只需启动 collector 并配置 `telemetry.port`：

```bash
cd server && CONFIG_PATH=config/config.yaml go run ./cmd/collector
# 输出: telemetry server listening addr=:8081 tls=true
```

### 4.2 验证 Receiver 可用

```bash
# 健康检查
curl -sS https://<telemetry-domain>/health
# {"status":"ok"}

# TLS 检查
openssl s_client -connect <telemetry-domain>:443 -servername <telemetry-domain> </dev/null

# WebSocket Upgrade 检查
curl -i --http1.1 \
  -H 'Connection: Upgrade' \
  -H 'Upgrade: websocket' \
  -H 'Sec-WebSocket-Version: 13' \
  -H 'Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==' \
  https://<telemetry-domain>/telemetry/tesla
```

### 4.3 配置 Tesla 推送

用户在小程序中完成 virtual key 配对后，点击"配置 Fleet Telemetry"触发：

```
GET /api/v1/car/fleet/configure-telemetry
```

底层调用 `ConfigureFleetTelemetry`，服务端用 partner 私钥（`private_key_file`）签发 JWS（Tesla.SS256 Schnorr/P256 签名，通过 `vehicle-command` SDK），然后 POST 到 Tesla 的 `fleet_telemetry_config_jws` 端点。

如果 `private_key_file` 未配置，会回退到直接调用 `fleet_telemetry_config`（仅适用于 CSR 注册的旧应用）。

常见错误排查：
- **`VIRTUAL_KEY_NOT_PAIRED`** → 用户未完成 virtual key 配对
- **`400: endpoint must be called through Vehicle Command HTTP Proxy`** → `private_key_file` 未配置或加载失败，检查日志中的 `failed to load fleet private key` 警告
- **签名错误** → 确认 `private-key.pem` 是 ECDSA P-256 格式且与 `public-key.pem` 配对

成功后 Tesla 会开始将车辆数据通过 mTLS WebSocket 推送到 `wss://<telemetry-domain>/telemetry/tesla`。

### 4.4 验证数据接收

```sql
-- 检查新的 telemetry 位置记录（power 列应有值，来自 PackVoltage × PackCurrent）
SELECT date, latitude, longitude, speed, power, battery_level
FROM positions WHERE car_id = <car_id> ORDER BY date DESC LIMIT 5;

-- 检查充电记录（charge_energy_added 和 conn_charge_cable 应有值）
SELECT date, battery_level, charger_power, charge_energy_added, conn_charge_cable
FROM charges ORDER BY date DESC LIMIT 5;

-- 检查状态转换
SELECT * FROM states WHERE car_id = <car_id> ORDER BY start_date DESC LIMIT 5;
```

---

## 故障排查

### 现象 A：OAuth 成功，但没有 telemetry 数据

1. Virtual Key 未配对
2. Telemetry TLS / mTLS 配置错误
3. `telemetry_base_url` 不正确
4. 反向代理未透传 WebSocket Upgrade/Connection 头
5. `ConfigureFleetTelemetry` 未调用或失败

### 现象 B：Telemetry 不通，但 REST 轮询有数据

Fleet token 和只读链路正常，问题集中在：Virtual Key / telemetry receiver / configure telemetry。

### 现象 C：REST 轮询也没有数据

1. Token 是否有效（是否已过期且刷新失败）
2. Region 是否选错
3. Fleet 账号下是否有车
4. Collector 是否已启动
5. Fleet API 只读权限是否足够

---

## 端到端检查清单


| #   | 检查项          | 验证方法                                    | 通过标准                       |
| --- | ------------ | --------------------------------------- | -------------------------- |
| 1   | 公钥可访问        | `curl https://<domain>/.well-known/...` | 返回 PEM 内容                  |
| 2   | Partner 已注册  | 执行注册脚本无报错                               | 成功或已注册                     |
| 3   | OAuth 绑定     | 浏览器走完绑定流程                               | session status = succeeded |
| 4   | 车辆入库         | 查 `cars` 表                              | api_type = fleet，VIN 正确    |
| 5   | REST 轮询      | Collector 日志 + `positions` 表            | 有持续新数据                     |
| 6   | Virtual Key  | Tesla App 中完成配对                         | 后续 commands 可用             |
| 7   | Receiver 健康  | `GET /health`                           | `{"status":"ok"}`          |
| 8   | TLS 正常       | `openssl s_client`                      | 握手成功                       |
| 9   | WS 升级        | curl + Upgrade header                   | 返回 101                     |
| 10  | Telemetry 配置 | `ConfigureFleetTelemetry()`             | configured_vehicles 包含 VIN |
| 11  | 数据入库         | `positions` / `charges` 表               | 有 telemetry 来源的记录          |
| 12  | Token 刷新     | 等 token 过期                              | 自动刷新 + 持久化                 |


---

## 建议测试顺序

1. 公钥部署验证
2. Partner 注册
3. OAuth 绑定 → 检查车辆和凭证
4. 先验证 REST 轮询可用（不依赖 Virtual Key / Telemetry）
5. Virtual Key 配对
6. 启动 Telemetry Receiver → 验证 health / TLS / WS
7. 配置 Fleet Telemetry
8. 验证 Telemetry 数据入库

