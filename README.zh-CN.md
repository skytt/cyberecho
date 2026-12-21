# CyberEcho

[English](./README.md) | **简体中文**

开源、可自部署的 **Tesla 车辆数据采集与分析平台**，由 **Go 服务端**（`api` + `collector` 双进程）与 **微信小程序前端** 组成。

参考 TeslaMate 的 PostgreSQL 数据模型与状态机设计，采用 Go 重写采集与 API 层，原生内嵌 **Tesla Fleet Telemetry**（WebSocket + Protobuf + mTLS）并支持本地 JWS 签发配置，无需单独部署 Vehicle Command Proxy。

[![License: AGPL v3](https://img.shields.io/badge/License-AGPL_v3-blue.svg)](./LICENSE)

## 界面预览

<table>
  <tr>
    <td align="center"><img src="./docs/images/overview.png" width="190" alt="概览"/><br/><sub><b>车辆概览</b></sub></td>
    <td align="center"><img src="./docs/images/drives-list.png" width="190" alt="行程记录"/><br/><sub><b>行程记录</b></sub></td>
    <td align="center"><img src="./docs/images/battery-charges.png" width="190" alt="电池与充电"/><br/><sub><b>电池健康与充电</b></sub></td>
    <td align="center"><img src="./docs/images/settings.png" width="190" alt="设置"/><br/><sub><b>车辆与采集设置</b></sub></td>
  </tr>
  <tr>
    <td align="center"><img src="./docs/images/drive-detail-map.png" width="190" alt="行程轨迹与能耗"/><br/><sub><b>行程轨迹与能耗</b></sub></td>
    <td align="center"><img src="./docs/images/drive-detail-charts.png" width="190" alt="速度与功率曲线"/><br/><sub><b>速度功率与分布</b></sub></td>
    <td align="center"><img src="./docs/images/drive-detail-tpms.png" width="190" alt="胎压变化曲线"/><br/><sub><b>胎压变化曲线</b></sub></td>
    <td align="center"><img src="./docs/images/charge-detail.png" width="190" alt="充电详情"/><br/><sub><b>充电曲线与费用</b></sub></td>
  </tr>
</table>

## 核心特性

- **双进程故障隔离**：`collector`（数据采集写入）与 `api`（HTTP 对外服务）解耦，通过 PostgreSQL `NOTIFY/LISTEN` 协调，互不影响。
- **原生 Fleet Telemetry**：`collector` 内嵌 TLS WebSocket 服务，解析 44 个 Protobuf 遥测字段，支持按车自动合并部分事件并在断联时透明降级到 REST 轮询。
- **免代理 JWS 签名**：基于官方 `vehicle-command` SDK 本地完成 `Tesla.SS256`（Schnorr/P-256）JWS 签名下发 `fleet_telemetry_config_jws`，无需额外维护 Vehicle Command Proxy。
- **双 API 兼容 & 分区配置**：支持 Tesla Fleet API（`cn` / `global` 独立配置）与 Owner API 兼容回退。
- **精细化行程与充电记录**：5 分钟内接续行程自动合并、DC/AC 充电能量分离、默认电价自动算费、电池模组温度追踪、高德/腾讯地图逆地理编码、地理围栏管理。
- **微信小程序全栈配套**：TypeScript + Less + AntV F2，涵盖实时车况、行程轨迹与速度/功率图表、充电曲线与费用编辑、统计报表、地理围栏、Tesla OAuth 与 Virtual Key 配对引导。

## 系统架构

```text
               Tesla Fleet Telemetry (WebSocket + Protobuf + mTLS)
                                       │
┌──────────────────────────────────────▼───┐          ┌─────────────────────────┐
│            cyberecho-collector           │          │      cyberecho-api      │
│                                          │   PG     │                         │
│ • VehicleManager (per-car goroutine)     │◀─NOTIFY──│ • Hertz HTTP Handlers   │
│ • Unified State Machine                  │          │ • WeChat Login & JWT    │
│ • Fleet Telemetry WS Server (embedded)   │          │ • Tesla OAuth & Pairing │
│ • Accumulator + Automatic REST Fallback  │          │ • Drives / Charges API  │
└────────────────────┬─────────────────────┘          └────────────┬────────────┘
                     │                                             │
                     └──────────────────────┬──────────────────────┘
                                            ▼
                                       PostgreSQL
                                            ▲
                                            │ HTTPS
                                   ┌────────┴────────┐
                                   │  WeChat Miniapp │
                                   │   (miniapp/)    │
                                   └─────────────────┘
```

更详细的状态机、数据模型与接口说明请查看 [docs/architecture.md](./docs/architecture.md)。

## 目录结构

```text
cyberecho/
├── server/                 # Go 服务端（api + collector 双进程）
│   ├── biz/                # Hertz 路由、Handler、Proto 生成模型
│   ├── cmd/                # api 与 collector 入口
│   ├── config/             # 配置文件样例（config.example.yaml）
│   ├── idl/                # Protobuf 接口定义
│   ├── internal/           # 状态机、Telemetry、Tesla API、Repository、Service
│   ├── migrations/         # PostgreSQL 迁移 SQL
│   ├── scripts/            # 运维/本地调试工具（seed、地址回填、telemetry 配置）
│   ├── Dockerfile          # 多阶段构建（collector / api）
│   └── Makefile            # 构建、测试、Proto 代码生成
├── miniapp/                # 微信小程序源码（TypeScript + Less + AntV F2）
├── deploy/                 # 自部署 Docker Compose 与环境变量模板
├── docs/                   # 架构文档与 Tesla Fleet 接入指南
└── LICENSE                 # GNU AGPL-3.0
```

## 快速开始

### 1. 准备服务端配置

```bash
cp server/config/config.example.yaml server/config/config.yaml
cp deploy/.env.example deploy/.env
```

编辑 `server/config/config.yaml`，至少填好以下配置：

- `database.url`：PostgreSQL 连接串
- `encryption_key`：64 位十六进制字符串（`openssl rand -hex 32`），用于加密存储 Tesla Token
- `jwt_secret`：JWT 签名密钥
- `wechat.app_id` / `wechat.app_secret`：微信小程序凭证（仅本地调试也可先用 `seed` 脚本签发测试 JWT）
- `tesla_fleet`：按 `cn` / `global` 填写 Tesla Developer 应用凭证及密钥路径（详见 [docs/tesla-fleet-setup.md](./docs/tesla-fleet-setup.md)）
- `geocoding`（可选）：高德或腾讯地图逆地理编码 Key

### 2. 启动 PostgreSQL 并执行数据库迁移

使用 Docker Compose 启动数据库（或使用已有 PostgreSQL 16+ 实例）：

```bash
docker compose -f deploy/docker-compose.yml up -d postgres
```

按顺序执行 `server/migrations/` 下的 `.up.sql` 迁移脚本：

```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cyberecho?sslmode=disable"
for f in server/migrations/*.up.sql; do
  psql "$DATABASE_URL" -f "$f"
done
```

### 3. 启动服务端

**方式 A：Docker Compose 一键构建运行**

```bash
docker compose -f deploy/docker-compose.yml up -d --build
```

**方式 B：本地 Go 运行（适合开发调试）**

```bash
cd server
make test
go run ./cmd/api
# 另开终端运行采集进程
go run ./cmd/collector
```

如需本地不经过微信登录直接测试接口，或使用 Owner API `refresh_token` 绑定车辆：

```bash
cd server
go run ./scripts/seed -jwt
go run ./scripts/seed -bind -token <tesla_refresh_token> -region cn -user 1
```

### 4. 启动微信小程序

1. 安装依赖：
   ```bash
   cd miniapp
   npm install
   ```
2. 修改 `miniapp/config/config.ts` 中的后端 `baseUrl`（本地开发默认 `http://localhost:8080`，生产环境填写你的 HTTPS API 域名）。
3. 使用 **微信开发者工具** 导入 `miniapp/` 目录，将 `project.config.json` 中的 `appid` 替换为你的小程序 AppID（本地体验也可保持测试号）。
4. 在微信开发者工具中执行 **工具 → 构建 npm**，即可编译预览。

## Tesla Fleet API 与 Telemetry 接入

Fleet API 涉及 ECDSA P-256 密钥对、`.well-known` 公钥托管、Partner 注册、Virtual Key 配对以及 Telemetry TLS/mTLS 接收配置，完整端到端步骤见：

- [docs/tesla-fleet-setup.md](./docs/tesla-fleet-setup.md)

## 文档索引

- [docs/architecture.md](./docs/architecture.md)：系统架构、数据模型、状态机与 API 概览
- [docs/tesla-fleet-setup.md](./docs/tesla-fleet-setup.md)：Tesla Fleet API 与 Fleet Telemetry 端到端配置与排查指南

## 开源协议

本项目采用 **[GNU Affero General Public License v3.0 (AGPL-3.0)](./LICENSE)** 协议开源。

- 欢迎个人自部署、学习交流与提交 PR。
- 如果你修改了本项目代码并通过网络对外提供服务（例如托管运营或向第三方提供小程序/SaaS 服务），必须按照 AGPL-3.0 协议向用户公开修改后的完整源代码。
