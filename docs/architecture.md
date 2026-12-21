# CyberEcho 系统架构

## 1. 总体设计

CyberEcho 将后端拆分为两个独立进程，共享同一套领域模型与数据访问层，但运行时完全隔离：

- **`cyberecho-api`**（`server/cmd/api`）：基于 CloudWeGo Hertz 的 HTTP 服务，负责微信登录、JWT 鉴权、Tesla OAuth 绑定、车辆管理及历史行程/充电/统计查询。
- **`cyberecho-collector`**（`server/cmd/collector`）：后台采集进程，为每辆车维护一个独立的状态机 goroutine，并内嵌 Fleet Telemetry WebSocket（TLS/mTLS）接收服务。

两个进程之间不做直接 RPC 调用，全部通过 PostgreSQL 协作：
- `api → collector`：用户绑定/同步/暂停车辆时写库并发送 `pg_notify('collector_cmd', ...)`，`collector` 监听并动态启停对应车辆的采集 goroutine。
- `collector → api`：采集进程持续写入时序与汇总表，API 侧直接读库响应。

## 2. 数据模型

核心业务表参考 TeslaMate 的 PostgreSQL schema 设计，并补充了多用户与凭证管理表：

### 车辆与时序数据表

| 表名 | 用途 | 核心字段 |
|---|---|---|
| `cars` | 车辆基础信息 | `eid`, `vid`, `vin`, `name`, `model`, `api_type`, `efficiency` |
| `positions` | GPS 与实时快照 | `latitude`, `longitude`, `speed`, `power`, `battery_level`, `module_temp_max/min`, `tpms_*` |
| `drives` | 行程汇总 | 起终点位置/地址、距离、时长、能耗、极速 |
| `charging_processes` | 充电过程汇总 | 起止电量、`charge_energy_added`、`charge_energy_used`、`cost`、时长 |
| `charges` | 充电明细（时间序列） | `battery_level`, `charger_power`, `voltage`, `current`, `module_temp_max/min` |
| `states` | 车辆状态区间 | `state`（online/offline/asleep）、`start_date`、`end_date` |
| `addresses` | 逆地理编码缓存 | `display_name`, `city`, `country`, `latitude`, `longitude` |
| `geofences` | 地理围栏 | `name`, `latitude`, `longitude`, `radius`, `billing_type`, `cost_per_unit` |
| `updates` | 固件更新记录 | `version`, `start_date`, `end_date` |
| `car_settings` | 采集与计费配置 | `suspend_min`, `use_streaming_api`, `use_fleet_telemetry`, `default_cost_per_kwh`, `enabled` |

### 账号与绑定表

- `users`：微信 `openid`/`unionid` 与基础信息
- `user_cars`：用户与车辆的归属及当前选中车辆（`is_active`）
- `tesla_credentials`：AES-256 加密存储的 Tesla OAuth Token 与 `region`（`cn` / `global`）
- `tesla_bind_sessions`：Fleet OAuth PKCE 绑定会话状态

## 3. 统一采集状态机与数据源切换

每辆车仅运行**一个**状态机 goroutine，覆盖 `Start`、`Online`、`Driving`、`Charging`、`Updating`、`Suspended`、`Asleep`、`Offline` 等状态：

```text
Telemetry WS ──▶ handleTelemetryEvent()
                      │
                      ├── te.Timestamp <= dataWatermark ──▶ 丢弃（防止旧事件覆盖）
                      └── te.Timestamp >  dataWatermark ──▶ accumulator.Merge()
                                                            推进 dataWatermark / lastTelemetryAt
                                                                  │
                                                                  ▼
tick() ──▶ fetchData() ── 遥测新鲜 (< state interval) ──▶ accumulator.Latest()
                      │
                      └── 遥测超时 (≥ state interval) ──▶ REST GetVehicleData 降级
                                                           ReplaceWithREST (保留 telemetry-only 字段)
```

关键特性：
- **Fleet Telemetry 优先且与 Owner Streaming 互斥**：开启 `use_fleet_telemetry` 时不建立 Owner Streaming 连接。
- **透明 REST 降级**：遥测中断时按当前状态间隔自动切回 REST `GetVehicleData` 兜底，并保留 REST 不返回的 telemetry-only 字段（如电池模组温度、AC 墙侧输入能量）。
- **行程与充电细节处理**：
  - 5 分钟内接续行程自动复用上一个 `drive_id`；
  - DC 充电与 AC 充电能量分离统计，避免能量重复计算；
  - 充电结束时根据 `car_settings.default_cost_per_kwh` 自动结算费用，并支持在详情页手动修改。

## 4. API 概览

所有业务接口均定义在 `server/idl/*.proto`，采用统一的 JSON 信封格式：

```json
{"code": 0, "message": "ok", "data": {}}
```

主要模块：
- **认证与绑定**：`/api/v1/auth/wechat-login`、`/api/v1/auth/refresh`、`/api/v1/auth/tesla/bind-sessions`、`/api/v1/car/fleet/configure-telemetry`
- **车辆管理**：`/api/v1/cars`、`/api/v1/cars/select/:id`、`/api/v1/cars/sync`、`/api/v1/car/summary`
- **行程**：`/api/v1/car/drives`、`/api/v1/car/drives/:id`、`/api/v1/car/drives/:id/gpx`、`/api/v1/car/drives/stats`
- **充电**：`/api/v1/car/charges`、`/api/v1/car/charges/:id`、`/api/v1/car/charges/:id/cost`、`/api/v1/car/charges/stats`
- **统计与电池**：`/api/v1/car/battery/health`、`/api/v1/car/stats/efficiency`、`/api/v1/car/stats/mileage`、`/api/v1/car/stats/overview`、`/api/v1/car/stats/today`
- **地理围栏与设置**：`/api/v1/geofences`、`/api/v1/car/settings`、`/api/v1/car/logging/suspend`、`/api/v1/car/logging/resume`

修改 `server/idl/*.proto` 后，在 `server/` 目录下执行 `make gen_api` 即可通过 `hz` 重新生成路由与模型。

## 5. 小程序前端结构（`miniapp/`）

- `pages/index/`：概览首页（电量、续航、实时状态、位置地图、车门/温度）
- `pages/drives/`：行程列表与详情（腾讯地图轨迹回放 + AntV F2 速度/功率曲线）
- `pages/charges/`：充电列表与详情（充电功率/SOC 曲线 + 费用编辑）
- `pages/stats/`：能耗、里程与电池健康统计
- `pages/geofence/`：地理围栏增删改查
- `pages/cars/` & `pages/settings/`：多车切换与采集参数设置
- `pages/tesla-bind/` & `pages/fleet-pairing/`：Tesla OAuth 绑定与 Virtual Key 配对流程
