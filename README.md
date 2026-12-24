<p align="center">
  <img src="https://raw.githubusercontent.com/DGZSbot/ai-icon/refs/heads/main/WorkBuddy.png" alt="WorkBuddy2API" width="112">
</p>

<h1 align="center">WorkBuddy2API Panel <sub><code>1.13.1-zhima</code></sub></h1>

<p align="center">
  <b>把腾讯 WorkBuddy / CodeBuddy 账号变成多协议 AI API 的轻量级个人多账号网关 · 内嵌极简 Web 控制台</b>
</p>

<p align="center">
  <img alt="Version" src="https://img.shields.io/badge/version-1.13.1--zhima-2f81f7?style=flat-square">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white&style=flat-square">
  <img alt="Protocols" src="https://img.shields.io/badge/Protocols-OpenAI%20%7C%20Anthropic%20%7C%20Responses%20%7C%20Gemini-6E4AFF?style=flat-square">
  <img alt="Search" src="https://img.shields.io/badge/Search-WebSearch%20%7C%20MCP-0DBD8B?style=flat-square">
  <img alt="Deploy" src="https://img.shields.io/badge/Deploy-Docker%20%7C%20Single_Binary-2496ED?style=flat-square">
  <img alt="License" src="https://img.shields.io/badge/License-MIT-555555?style=flat-square">
</p>

<p align="center">
  <a href="#-项目定位与上游渊源">上游渊源</a> ·
  <a href="#-本项目二开特性">二开特性</a> ·
  <a href="#-web-管理面板">Web 控制台</a> ·
  <a href="#-快速开始">快速开始</a> ·
  <a href="#-api-与多协议接入">API 与多协议</a> ·
  <a href="#-配置与运维">配置与运维</a> ·
  <a href="#-安全与合规">安全合规</a>
</p>

---

> [!NOTE]
> **维护与上游说明**：本项目自 `v1.12.0-zhima` 起**独立维护**（`1.11.x` 为上游基线时代，`-zhima` 为本分支版本后缀），发版记录见 [Releases](https://github.com/MOONKEY0510/workbuddy_api/releases)。
> 基线源自 [linguo2625469/workbuddy2api-panel](https://github.com/linguo2625469/workbuddy2api-panel)（其本身为 [Sliverkiss/workbuddy2api](https://github.com/Sliverkiss/workbuddy2api) 的增强分支）。
> 深度参考文档：[控制台界面说明](docs/ui.md) · [成长任务与活动体系](docs/tasks.md) · [核心行为语义](docs/behavior.md) · [上游基线沿革](docs/upstream.md) · [常见问题](docs/faq.md)

---

## 📌 项目定位与上游渊源

**WorkBuddy2API Panel** 是一个面向**个人多账号自托管**的反向代理网关，将腾讯 WorkBuddy / CodeBuddy 账号通过 OAuth 设备授权接入，统一暴露为 OpenAI / Anthropic / Responses / Gemini 兼容 API，并自带单二进制内嵌 Web 管理面板。

### 继承自上游基线的核心能力

在 [Sliverkiss/workbuddy2api](https://github.com/Sliverkiss/workbuddy2api) 与 [linguo2625469/workbuddy2api-panel](https://github.com/linguo2625469/workbuddy2api-panel) 的基础上，本项目完整保留并持续维护以下基础能力：

| 模块 | 继承自上游的基础能力 |
|---|---|
| **多账号池调度** | 三因子加权随机选号（积分占比 ×10 + 闲置补偿 + 成功率 ×3）、Top-5 候选防惊群、在途租约限流、单号故障自动轮转 |
| **熔断与冷却** | 429 账号软冷却指数退避、402 积分不足硬冷却至次日 04:00、404 短冷却、连续失败熔断、快过期积分优先消耗分桶 |
| **会话粘性与持久化** | `conversation_id` 粘性路由（TTL 滚动续期、失败解绑）、池状态本地原子落盘 + 可选 Upstash Redis 异步镜像 |
| **定时自动化排程** | 六类独立排程与热开关：每日签到（09/21 点，CN 末尾跑连登管家兑换/抽奖）、活跃上报（10 点）、猫猫旅行（09/21 点）、Token 保活（22 点）、夜猫子补足（23 点）、成长任务队列（01 点） |
| **成长任务一键完成** | 18 项成长任务中 **17 项**可纯 API 一键完成并自动领奖（新号约 +1950 credits +78 能量），另支持 5 项 2026-11 活动专家任务与开学季小程序活动（详见 [docs/tasks.md](docs/tasks.md)） |
| **提示词与推理兼容** | `passthrough` / `custom` / `append` 三档系统提示词与拦截降级重试、DeepSeek 思维链注入与 `reasoning_content` 回填、指纹黑名单脱敏 |

> [!WARNING]
> 本项目为**非官方**网关，仅限**本人授权账号**在个人 / 私有环境测试使用。详见 [安全与合规](#-安全与合规)。

---

## ✨ 本项目二开特性

在保持「个人自用、配置轻量、操作清晰」的前提下，本项目在**网关内核**与**管理面板**两侧进行了持续二次开发（每一项均可在 `git log` 中核对）：

### 1. 多协议入口、模型路由与联网搜索

| 特性 | 核心能力 |
|---|---|
| **四协议统一入口** | 除原生 `/v1/chat/completions` 外，新增 **Anthropic Messages**（`/v1/messages` + `count_tokens`）、**OpenAI Responses**（`/v1/responses`）、**Gemini**（`/v1beta/models/{model}:*`），共享同一套选号、轮转、路由与用量统计管线；Claude Code 与 Codex 接入 CLIProxyAPI 翻译层，支持 `thinking` / `output_config.effort` 与 custom tool 往返 |
| **模型路由与回退** | 新增 `internal/modelroute`：支持别名改写、`*` 通配匹配、最多 16 个多候选按序回退（命中 429 限流冷却候选时自动切下一个可用候选）、`override_catalog` 与模型隐藏/屏蔽名单；四个协议入口统一先路由再翻译，保存热生效 |
| **联网搜索与 MCP** | 复用账号池调用桌面端 `POST /agenttool/v1/search`：① 自动拦截 Claude Code 服务端 `web_search_*` 工具；② 提供通用入口 `POST /v1/search/messages`；③ 提供无状态 Streamable HTTP MCP 服务 `POST /mcp`（暴露 `web_search` 工具供 Codex 等客户端直连），不扣模型 token 且记入调用记录 |

### 2. 国际版双站支持、四态签到与活跃上报

| 特性 | 核心能力 |
|---|---|
| **`codebuddy.ai` + `workbuddy.ai` 双国际站** | 同时识别官方国际站 `www.codebuddy.ai` 与桌面端国际版 `www.workbuddy.ai`，按账号签发域自动分流 chat / billing / register 域名；面板支持国内版 CN / 国际站 `codebuddy.ai` / 国际版 `workbuddy.ai` 三站点 OAuth 登录 |
| **国际版全链路签到 + 四态回执** | 定时、面板单号、登录/导入、CLI 全链路支持国际版每日签到：先查 `/billing/meter/checkin-activity-status`（无 `/v2` 优先，404 回落 `/v2`），查询失败 fail-closed 不盲发写请求，仅活动开启且当日未签才签并刷新余额解冻；新增 `CheckinReceipt` 四态分类（`checked` 含真实到账积分 / `already` / `pending` / `failed`），失败硬词优先于「已签到」防误判；同步修复 `cmd/signin` 刷新窗口单位问题 |
| **国际版活跃上报** | `runActivity` 不再跳过国际版个人号（仅跳过企业号），并对国际版跳过 CN 专属 streak 回读保持日志干净 |

### 3. 账号治理、托管 API 密钥与精准限流

| 特性 | 核心能力 |
|---|---|
| **精细化账号治理** | 支持账号暂停/恢复选号、优先级（0–99，越小越优先）、账号分组 CRUD、单号/组级不接模型（支持 `*` 通配）以及多选批量设置 |
| **托管 API 密钥策略** | 与面板主密钥解耦（最多 50 枚，落盘 `data/api_keys.json`）：支持到期时间、每日/总量请求数·Token·积分限额、模型白名单、允许/默认上游（国内/国际）与账号分组范围；失败退还请求次数，托管密钥仅授权 `/v1/*`、`/mcp`、`/status`，**不可登录管理面板** |
| **6004 模型级精确冷却** | 6004 仅锁「账号 × 模型」，直接采信上游「将在 … 重置」墙钟（不再被账号级 `soft_rate_max` 截断，另提供可选 `cooldown.model_rate_max`）；该模型全池受限时返回 `429` 与恢复时间提示，并在账号池逐行展示受限模型与解冻时间 |

### 4. 流式自动续接、出站指纹对齐与稳定性加固

| 特性 | 核心能力 |
|---|---|
| **流式断流自动续接** | 新增 `internal/server/continue.go`：`finish_reason == "length"`（无 `tool_calls`、未设小 `max_tokens`）自动无缝续写最多 2 段并合并跨段 `usage`；中途无 `[DONE]`/`finish_reason` 异常断流自动盲重试 1 次；续写段正文开始后自动剥离 `reasoning_content`；修复注释行粘帧与重复 `upstream_truncated` 帧 |
| **官方桌面端出站与连接池隔离** | 对齐官方桌面端指纹（CN `5.13.1` / CLI `2.185.0`，Global `5.12.4` / CLI `2.181.0`）、Electron 37 / Node 22 uTLS ClientHello（可关闭）、gzip/br 解压、单飞刷新 + 401 重放一次；新增**按账号凭据隔离出站连接池**（单号空闲预算 4/2，上限 512 池 LRU 淘汰，失败单独清池）与**官方 HTTP 头大小写 / 发送顺序对齐**（TLS 握手后连接层重排，Keep-Alive 自动复位） |
| **工具配对自愈与精准归因** | 针对 11148 工具调用错配做请求级 call id 去重、顺序重排、残缺 JSON 参数剔除及首次剥离工具历史自愈重试；流式结局明确区分上游 error 帧 / 客户端断开 `client_abort`（499，不喂连败降权）/ 空流 / 断流；新增国内受限网络构建版 `Dockerfile.cn` |

<details>
<summary>📋 展开查看历史关键缺陷修复清单（12 项）</summary>

- **调用记录精准归因**：`chatStatsReader` 采集 `[DONE]` / error 帧 / 内容增量，区分流内 error 帧、`client_abort`（499）、`upstream_parse`（空流）与 `upstream_truncated`（断流），消除大量无详情空失败行。
- **Codex「有输入、没有返回」**：修复 `StreamHint` 断流静默补 `[DONE]`、多协议编码器 error 后仍补完成事件、以及仅报 `prompt_tokens` 被误判为正常收尾三处成因。
- **连败降权「自己解不了封」**：客户端主动断开（`client_abort`）与请求内容错误（11148 / 11115）不再喂连败计数；面板「解冻」同步清理 `consecutiveFails` 与 `degradeUntil`。
- **批量导入账号防错**：导入前自动创建 `auth_dir`；跳过原因同时写入服务端日志并在前端展示前 3 条。
- **安全与并发加固**：首次生成配置不再在日志回显 `api_key` 明文；脱敏开关热更新改为互斥读写消除数据竞争；恢复 `server.max_body_mb`（默认 128MB）防大请求体内存放大。
- **静态资源缓存与样式修复**：面板静态资源改用预压缩（br/gzip）+ 强 ETag + `no-cache`（升级不留旧前端、未变回 304）；修复主按钮悬停变白、弹窗底角溢出与到期分布轨道宽度异常。

</details>

---

## 🖥️ Web 管理面板

控制台内嵌于 Go 单二进制（`internal/panel`，无外部构建步骤），服务启动后访问 **`http://127.0.0.1:7863/panel/`**。

- **简约清晰的界面**：中性灰阶为底、1px 描边分层，支持明暗主题自动跟随与切换；桌面侧栏可折叠，窄屏/手机自动切换卡片布局与抽屉导航；`Ctrl/⌘+K` 随时唤起命令面板（跳转视图、搜账号、触发批量操作）。
- **轻量高性能**：静态资源预压缩（brotli / gzip）+ 强 ETag；轮询接口走条件请求（304 不重绘）；账号列表按 `uid` 增量更新 DOM；切换视图自动取消在途请求。
- **权限与安全边界**：`api_key` 非空时面板**仅认主密钥**（常量时间校验，托管密钥无法进入管理面）；全站带 CSP / `X-Frame-Options: DENY` / `nosniff` 安全头。

### 九大视图导览

| 分组 | 视图 | 核心功能与交互亮点 |
|---|---|---|
| **概览** | **账号池** | 积分总览、状态分布与账号列表（昵称/UID 搜索、状态与分组筛选、表头排序、多选批量设置）；单号支持**设置抽屉 / 四态签到（显示真实到账积分）/ 余额 / 任务弹窗 / 解冻 / 禁用 / 移除**；6004 模型限流逐行显示受限模型与恢复时刻；顶部「**添加账号**」支持**三站点浏览器 OAuth 登录**（免重启热加载，国际版自动激活/领试用/签到）与**拖拽导入 JSON** |
| **概览** | **用量** | 支持 24h / 3d / 7d / 30d / 全部时间窗；自绘纯 SVG 面积折线趋势图（悬停十字线与浮卡）；聚合请求数、失败数、输入/输出、**缓存命中与写入**、**思考 token**、**实扣积分**、延迟与 TPS，并按域 / 账号 / 模型下钻 |
| **概览** | **调用记录** | 纯内存最近 300 条逐请求流水（时间 / 账号 / 域 / 模型 / 状态 / 耗时 / 输入 / 缓存命中 / 思考 / 输出 / 合计 / 积分）；支持按字段过滤、全部/成功/失败快捷筛选、分页切换，**点击失败行展开错误分类与上游原文** |
| **运营** | **积分构成** | 三段式展示：**账号对比**（来源分组卡，点开看逐包明细）→ **积分到期分布**（横向分段柱状图，≤30 天逐天展示、悬停信息卡）→ **包明细**（按需加载，≤3 天标红 / ≤7 天标黄） |
| **运营** | **任务中心** | 全账号成长任务待办扫描、执行队列（自动节流与限流退避重试）、开学季活动状态卡；账号行内「任务」弹窗支持一键完成 **17 项成长任务 + 5 项活动专家任务** |
| **运营** | **模型与档位** | 顶部**模型路由编辑器**（别名 / 多候选回退 / 覆盖目录 / 隐藏与屏蔽模型，保存热生效）；下方实时展示上游模型目录、积分倍率、思考档位、上下文与**实测输出上限钳制告警** |
| **系统** | **密钥管理** | 托管 API 密钥全生命周期管理（弹窗命名创建 / 掩码复制 / 策略编辑 / 重置 / 停用 / 删除，立即生效）；同页管理**账号分组**与组级模型屏蔽 |
| **系统** | **配置** | 在线深合并编辑 `config.json`：密钥、六类定时排程与开关、账号池与冷却、上游超时/UA/`cache_retention`/`tls_fingerprint`、提示词模式、脱敏与粘性开关；绝大多数参数**保存即热生效** |
| **系统** | **运行日志** | 最近 500 行服务日志与请求表格日志，支持自动滚动开关及按「任务 / 对话 / 系统」频道筛选 |

> [!TIP]
> **热生效范围**：`api_key`、`cooldown.*`、`features.sanitize_blacklist_fingerprints`、`model_routes` / `models.*`、`pool.*`、`schedule.*`、`upstream.cache_retention` / `tls_fingerprint` 保存后立即生效；仅端口、目录、超时、Upstash 与装配期 UA/设备 token 等字段需重启生效（保存时面板会明确提示）。

---

## 🚀 快速开始

### 方式一：Docker Compose（推荐服务器部署）

```bash
git clone https://github.com/MOONKEY0510/workbuddy_api.git
cd workbuddy_api
cp config.example.json config.json   # 建议设置 api_key；留空则首次启动自动生成随机密钥
docker compose up -d --build
curl -s http://localhost:7863/healthz
```

> [!TIP]
> - 默认仅绑定 `127.0.0.1:7863`；如需远程访问，在 `docker-compose.yml` 改为 `"7863:7863"`，**务必设置 `api_key` 并前置 HTTPS 反代**。
> - 国内 / 受限网络构建可用：`docker build -f Dockerfile.cn -t workbuddy2api .`（走 `goproxy.cn` + USTC Alpine 镜像）。
> - 免克隆直接拉取 GHCR 镜像：`ghcr.io/moonkey0510/workbuddy_api:latest`（多架构 `amd64` / `arm64`，挂载 `./auths`、`./data`、`./config.json`）。

### 方式二：单文件二进制 / 源码运行

```bash
# 下载 Release 对应平台二进制，或从源码构建（需要 Go >= 1.26）
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o wb2api ./cmd/server
./wb2api -config config.json
```

启动后打开 **`http://127.0.0.1:7863/panel/`** → 点击右上角「**添加账号**」选择站点并完成浏览器登录，凭证自动落盘 `auths/workbuddy-<uid>.json` 并**免重启热加载进池**。

<details>
<summary>🔧 展开查看命令行登录脚本、全量二进制编译与接口验证命令</summary>

```bash
# 命令行登录（Linux / macOS，依赖 bash + python3）
./login.sh

# 编译全部 CLI 工具
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o wb2api ./cmd/server
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o signin_bin ./cmd/signin
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o login ./cmd/login
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o credit ./cmd/credit

# 跑测试与校验
go vet ./... && go test ./...

# 快速验证 API
curl -s http://localhost:7863/v1/models -H "Authorization: Bearer your-api-key"
curl -s http://localhost:7863/status    -H "Authorization: Bearer your-api-key"
curl -sN http://localhost:7863/v1/chat/completions \
  -H "Authorization: Bearer your-api-key" -H "Content-Type: application/json" \
  -d '{"model":"deepseek-v4-flash","messages":[{"role":"user","content":"hi"}],"stream":true}'
```

</details>

---

## 🔌 API 与多协议接入

### 端点总览

| 端点 | 鉴权方式 | 说明 |
|---|---|---|
| `POST /v1/chat/completions` | `Bearer` | OpenAI 兼容补全（流式/非流式，内置 `length`/断流自动续接） |
| `POST /v1/messages`<br>`POST /v1/messages/count_tokens` | `x-api-key` / `Bearer` | Anthropic Messages 协议（Claude Code / Anthropic SDK），自动拦截服务端 `web_search_*` |
| `POST /v1/responses` | `Bearer` | OpenAI Responses 协议（Codex CLI，支持函数工具与 `custom_tool_call` 往返） |
| `POST /v1beta/models/{model}:generateContent`<br>`POST /v1beta/models/{model}:streamGenerateContent` | `x-goog-api-key` / `?key=` / `Bearer` | Gemini 协议（Google SDK / Gemini CLI；`?alt=sse` 返回 SSE） |
| `POST /v1/search/messages` | `x-api-key` / `Bearer` | Anthropic 服务端联网搜索形状入口（不计模型 token，记入调用记录） |
| `POST /mcp` | `Bearer` / `x-api-key` | 无状态 Streamable HTTP MCP 服务，提供 `web_search` 工具（`query` / `allowed_domains` / `blocked_domains` / `freshness`） |
| `GET /v1/models` · `GET /status` | `Bearer` | 动态模型目录（含路由别名与上下文/思考档位元数据）· 账号池状态 |
| `GET /healthz` · `GET /readyz` | 无 | 存活探针（带 `"service":"workbuddy2api"` 与 `X-Service` 头）· 优雅停机就绪探针 |

> 鉴权说明：`/v1/*`、`/mcp`、`/status` 同时接受**主密钥**与启用的**托管密钥**（`api_key` 为空时直接放行）；`/panel/api/*` **仅认主密钥**。

### 常见客户端接入

```bash
# 1. Claude Code / Anthropic SDK（自带 WebSearch 自动走网关联网搜索）
export ANTHROPIC_BASE_URL=http://127.0.0.1:7863
export ANTHROPIC_AUTH_TOKEN=<api_key>

# 2. Gemini SDK / Gemini CLI
curl "http://127.0.0.1:7863/v1beta/models/<model>:generateContent?key=<api_key>" \
  -H 'Content-Type: application/json' \
  -d '{"contents":[{"role":"user","parts":[{"text":"你好"}]}]}'
```

```toml
# 3. Codex CLI（~/.codex/config.toml：Responses 对话 + MCP 联网搜索）
[model_providers.wb2api]
base_url = "http://127.0.0.1:7863/v1"

[mcp_servers.wb2api]
url = "http://127.0.0.1:7863/mcp"
```

<details>
<summary>📖 展开查看多协议转换映射、已知边界与流式行为细节</summary>

#### 协议转换要点
| 方向 | 映射规则 |
|---|---|
| **Anthropic → OpenAI** | `system` → system；`tool_use`/`tool_result` → `tool_calls`/`tool`；`image`/base64 → `image_url` data URI；`thinking` → `reasoning_content`；`output_config.effort` 透传 |
| **Responses → OpenAI** | `instructions` → system；`input` 还原为 messages；扁平 `tools` → `tools[].function`；`reasoning.effort` → `reasoning_effort`；`max_output_tokens` → `max_tokens` |
| **Gemini → OpenAI** | `systemInstruction` → system；`role: model` → assistant；`functionCall`/`functionResponse` 配对为 `tool_calls`/`tool`；`inlineData`/`fileData` → `image_url` |
| **响应编码** | Anthropic：`message_start → content_block_* → message_delta → message_stop`；Responses：`response.created → output_item/*_delta → response.completed`；Gemini：`candidates[].content.parts` |

#### 已知边界
- Responses 的 `previous_response_id` 与 `store` 不支持（无服务端响应存储，需客户端发送完整 `input`）；Codex 原生 `web_search` / `file_search` 宿主工具在转换时跳过，联网搜索请接 `/mcp`。
- `/v1/messages/count_tokens` 为字符数 `/4` 粗略估算，非真实分词。
- 客户端可用 `cn:` / `global:` 前缀显式指定域；配置「模型路由」后四个协议入口统一先路由再翻译。

#### 流式行为细节
- 出站强制 `stream:true`，SSE 帧按 OpenAI 白名单规范化重建，注释行自动补空行防粘帧。
- `finish_reason == "length"`（无 `tool_calls`、未设 `<32000` 的小 `max_tokens`）自动续写最多 2 段并合并跨段 `usage`；中途无 `[DONE]`/`finish_reason`/`error` 帧异常断流自动盲重试 1 次；续写段正文开始后剥离 `reasoning_content`。
- 保证恰好一个 `data: [DONE]`；空流补 `empty upstream stream` error 帧；流内已透传 `error` 帧时不重复补 `upstream_truncated`。非流式由本地聚合完整 SSE 流。

</details>

---

## 🏗️ 架构与目录结构

```mermaid
flowchart LR
    Client["客户端 / SDK\nOpenAI · Anthropic · Responses · Gemini · MCP"] --> H

    subgraph GW["WorkBuddy2API Panel :7863"]
        H["HTTP 层\n鉴权 · 密钥策略 · 模型路由 · 多协议桥接 · 流式续接"] --> P
        H --> S["会话粘性"]
        P["账号池\n三因子加权 · 分组治理 · 6004 模型冷却 · 熔断"] --> U
        T["定时调度\n签到(CN+国际) · 活跃 · 旅行 · 保活 · 夜猫子 · 成长队列"] --> P
        U["上游 Client\n按账号隔离连接池 · uTLS · 头序对齐 · 搜索"]
        W["内嵌 Web 面板 /panel/\n9 视图 · 热配置 · 调用记录"] -.-> P
    end

    P -. "auths/*.json (0600)" .-> AUTH[("本地凭证")]
    S -. "可选镜像" .-> REDIS[("Upstash Redis")]
    U -->|"CN"| CN["workbuddy.cn / copilot.tencent.com"]
    U -->|"Global"| GL["codebuddy.ai / workbuddy.ai"]
```

<details>
<summary>📁 展开查看仓库目录结构</summary>

```text
├── cmd/
│   ├── server/                       # 网关主服务（配置加载 / 组件装配 / 热生效）
│   ├── signin/ · login/ · credit/    # 批量签到 / OAuth 登录 / 积分日报 CLI
│   └── trial/                        # global trial 加油包一次性批量领取
├── internal/
│   ├── auth/                         # 凭证解析、realm 判定（CN / codebuddy.ai / workbuddy.ai）
│   ├── pool/                         # 账号池：加权选号 / 6004 模型冷却 / 熔断 / 在途 / 分组治理
│   ├── scheduler/                    # 定时排程：签到（含 checkin_global）/ 活跃 / 旅行 / 保活 / 夜猫子 / 成长队列
│   ├── server/                       # HTTP 层：鉴权 / 密钥策略 / 模型路由 / 流式续接 / 搜索 / MCP / 日志
│   ├── convert/                      # 多协议互转（Anthropic / Responses / Gemini ⇄ OpenAI）
│   ├── modelroute/                   # 模型路由规则编译与目录可见性
│   ├── upstream/                     # 上游客户端：按账号连接池 / uTLS / 头大小写与头序 / 四态签到 / 搜索 / 任务链
│   ├── keys/ · calls/ · usage/       # 托管密钥库 / 300 条调用流水 / 用量聚合台账
│   ├── panel/                        # 内嵌 Web 控制台（index.html + app.js + ui/）
│   ├── prompt/ · session/ · redisstore/ · httpauth/ · livecfg/ · logfmt/
├── scripts/                          # 诊断与探测脚本（probe_active.py / probe_max_tokens.py / task_*.py）
├── docs/                             # 深度文档（ui / tasks / behavior / upstream / faq）
├── config.example.json · Dockerfile · Dockerfile.cn · docker-compose.yml
```

</details>

---

## ⚙️ 配置与运维

完整示例见 [`config.example.json`](config.example.json)（占位值，不含真实密钥）。核心超时分三段独立控制：

| 超时项 | 作用对象 | 默认 | 说明 |
|---|---|---|---|
| `upstream.timeout_seconds` | 短 RPC（刷新 / 签到 / 余额 / 目录） | `120` | 总时长硬上限，超时走换号/熔断 |
| `upstream.header_timeout_seconds` | 聊天 SSE **首字节前** | `120` | 等待响应头上限，超时换号重发 |
| `upstream.idle_timeout_seconds` | 聊天 SSE **流中空闲** | `300` | 有输出即续命，静默超时才断流（聊天流无总时长上限） |

<details>
<summary>⚙️ 展开查看全部配置字段速查与 WB2A_* 环境变量</summary>

| 字段 | 默认 | 说明 |
|---|---|---|
| `listen` / `api_key` | `:7863` / 空 | 监听地址与主密钥（空 = 不鉴权，公网必填） |
| `auth_dir` / `state_file` | `./auths` / `./data/state.json` | 凭证目录与池状态文件 |
| `server.max_body_mb` | `128` | 请求体上限（MB），超限 413；`0` = 不限（需重启） |
| `cooldown.soft_rate` / `soft_rate_max` | `600s` / `2h` | 账号级 429 软冷却基数与退避封顶 |
| `cooldown.model_rate_max` | 空（不封顶） | 6004 模型级冷却可选封顶，默认直接采信上游重置墙钟 |
| `schedule.*_hours` / `*_enabled` | 见下 | `checkin`([9,21])、`travel`([9,21])、`activity`([10])、`keepalive`([22])、`blackcat`([23])、`growth`([1]) 及各自开关；`balance_refresh_enabled`(true) / `balance_refresh_minutes`(5) |
| `global.enabled` | `true` | `false` = 锁死纯 CN 逃生门 |
| `global.chat_base` / `billing_base` | 空 | 国际版上游覆盖；空 = 按账号签发域自动路由 `codebuddy.ai` / `workbuddy.ai`（默认回落 `workbuddy.ai`） |
| `upstream.user_agent` / `client_version` / `cli_version` | 官方默认 | 默认 CN `5.13.1`/`2.185.0`、Global `5.12.4`/`2.181.0` |
| `upstream.cache_retention` / `tls_fingerprint` | `long` / `true` | 缓存策略（`long`/`short`/`off`）与 Electron/Node uTLS 指纹开关 |
| `upstream.client_name` / `device_token*` / `passthrough_ip` | 空 / 空 / `false` | 归属头（`SaaS` 关闭）、设备风控头与 IP 透传开关 |
| `model_routes` / `models.hidden` / `models.blocked` | `[]` | 路由别名与回退规则、精确隐藏与带前缀通配屏蔽 |
| `features.sanitize_blacklist_fingerprints` | `true` | 出站请求体指纹脱敏 |
| `prompt.mode` / `prompt.file` | `passthrough` / 空 | `passthrough` / `custom` / `append` 与自定义提示词文件 |
| `pool.max_in_flight` / `max_in_flight_global` | `3` / `2` | 单号在途上限（CN / Global） |
| `pool.degrade_*` / `breaker_*` / `expiring_soon` / `idle_weight_*` / `cost_explore_interval` | 见示例 | 连败降权（5 次 / 10m–2h）、熔断（3 次 / 30m–6h）、快过期窗口（168h）、闲置补偿与低价号探索 |
| `session_sticky.*` / `upstash.*` | `true` 30m / 空 | 会话粘性 TTL/GC 与可选 Upstash Redis 镜像 |

**环境变量覆盖**（非空覆盖 JSON）：`WB2A_LISTEN` · `WB2A_API_KEY` · `WB2A_AUTH_DIR` · `WB2A_STATE_FILE` · `WB2A_SOFT_RATE` · `WB2A_SOFT_RATE_MAX` · `WB2A_MODEL_RATE_MAX` · `WB2A_TIMEOUT_SECONDS` · `WB2A_HEADER_TIMEOUT_SECONDS` · `WB2A_IDLE_TIMEOUT_SECONDS` · `WB2A_USER_AGENT` · `WB2A_CLIENT_VERSION` · `WB2A_CLI_VERSION` · `WB2A_CACHE_RETENTION` · `WB2A_TLS_FINGERPRINT` · `WB2A_CLIENT_NAME` · `WB2A_DEVICE_TOKEN` · `WB2A_DEVICE_TOKEN_FILE` · `WB2A_PASSTHROUGH_IP` · `WB2A_SANITIZE_FINGERPRINTS` · `WB2A_PROMPT_MODE` · `WB2A_PROMPT_FILE` · `WB2A_EXPIRING_SOON`

</details>

### 常用工具脚本与发版

| 工具 | 用途 |
|---|---|
| `./login.sh` · `./signin.sh` · `./credit.sh` | 命令行 OAuth 登录 · 批量签到（过期先刷新）· 积分日报（支持 `-json`） |
| `python3 scripts/probe_active.py` | 活跃上报手动诊断 / 补跑（写操作默认 dry-run，需 `--yes`） |
| `python3 scripts/probe_max_tokens.py` | 探测模型真实输出上限，`--panel-out data/output_probes.json` 写入后在「模型与档位」实时展示钳制告警（免重启） |
| `go run ./cmd/trial` | 批量领取国际版 trial 加油包（幂等，自动跳过 CN） |

- **数据备份**：备份 `auths/`（凭证）、`data/state.json`（池状态）与 `data/api_keys.json`（托管密钥）即可。
- **CI 发版流程**：递增 `cmd/server/main.go` 中 `appVersion`（`-zhima` 后缀）→ 提交 → 打 `v*` tag 并推送，自动触发五平台二进制 Release（按提交类型生成中文更新日志）与 GHCR 多架构镜像。

---

## 🔒 安全与合规

- **凭据与密钥隔离**：`auths/`、`data/`、`config.json` 均已加入 `.gitignore`，切勿提交仓库；token 刷新与 `api_keys.json` 均以 `0600` 原子写盘；日志与调用记录**不含**任何明文 token / 密钥 / 请求正文。
- **网络暴露边界**：容器默认仅绑 `127.0.0.1:7863`，服务本身无内置 TLS，**公网部署请务必前置 HTTPS 反向代理**并设置强 `api_key`。
- **合规与免责**：本项目仅供个人学习研究，使用本人授权账号在私有环境测试；不得共享、转售或用于违反目标平台服务条款的用途。作者不对账号封禁、条款违约或任何直接/间接损失负责。

### 高频问答

- **账号被 Disable 后如何恢复？** 在面板用「添加账号」重新登录覆盖凭证即可自动热加载复活，或在账号池点击「解冻」（同时清掉降权计数）。
- **系统提示词被拦截怎么办？** 默认 `prompt.mode=passthrough` 遇拦截会自动切换中性提示词重试一次；想彻底隔离客户端 system 可改为 `custom` 或 `append`。
- **更多排错**（6004 冷却语义、多图 413、Docker 权限等）见 **[docs/faq.md](docs/faq.md)**。

---

## License

采用 [MIT License](LICENSE) 开源。再分发时请保留原 MIT 版权声明及原始出处（`Sliverkiss/workbuddy2api`、`linguo2625469/workbuddy2api-panel`）。本项目不授予任何上游服务或接口权利。
