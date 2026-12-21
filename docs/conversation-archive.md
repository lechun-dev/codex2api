# 会话存档（conversation archive）

把用户与 AI 的**纯文本**对话归档到 `conversation_records`，并提供管理端与内部（AI / lechun-tools）
查询接口，用于后续分析。

## 1. 能力范围

| 项 | 说明 |
| --- | --- |
| 采集端点 | `POST /v1/chat/completions`、`/v1/responses`、`/v1/messages`、`/v1beta/models/*`（Gemini 原生） |
| 不采集 | 图片/视频/实时通道、`/v1/models` 等非推理请求；Codex 内部 guardian/审批/分类会话（`session_id` 以 `guardian:` 或 `guardian-v` 开头）；上下文压缩/交接提示（`CONTEXT CHECKPOINT COMPACTION`、`Another language model started...`） |
| 协议 | OpenAI Chat Completions、OpenAI Responses、Anthropic Messages、Gemini generateContent，流式与非流式都支持（SSE 自动拼接） |
| 只存文本 | 图片、附件、`tool_use`/`function_call`、`thinking`/`reasoning` 内容全部丢弃；`<environment_context>` 作为续轮处理，不冒充用户消息 |
| 体积上限 | 请求体 1 MiB、响应体 4 MiB、单条文本 64K 字符；超限截断并置 `truncated=true` |
| 写入方式 | 异步单协程队列（容量 1024），队列满直接丢弃并计数；**绝不阻塞请求**；按用户轮次归档：带新用户消息的请求新建一行，同轮工具续轮合并到该行，孤立续轮不落库 |
| token 用量 | 从响应（含 SSE 末尾 usage 帧）解析 `input_tokens`/`output_tokens` |
| 保留策略 | 永久保留，不自动清理 |

> 存档**始终开启**，没有关闭开关，也没有保留天数限制；落库的是用户原文，属于敏感数据，请做好访问控制。

## 2. 配置

```dotenv
# 排除项：命中的请求完全不采集（可留空）
CODEX_CONVERSATION_EXCLUDE=machine:92217c0d-827d-4af6-845e-dbe2d49b693e
# 给 AI/lechun-tools 的内部接口：与 sub2api 共用同一套签名头与共享密钥
INTERNAL_IDENTITY_ENABLED=true
INTERNAL_IDENTITY_SECRET=请换成与 sub2api 相同的随机长密钥
INTERNAL_IDENTITY_MAX_SKEW_SECONDS=300
```

会话记录始终开启；启动时会自动建表/补列（`conversation_records.stream/truncated`、`api_keys.owner_email`），可重复执行。

## 2.1 排除项（`CODEX_CONVERSATION_EXCLUDE`）

用于把「某些来源的对话不归档」白名单化，典型场景是运维/开发自己在用的机器。
命中排除项的请求**完全不采集**：不解析正文、不旁路复制响应、不落库，也不写客户端统计。

格式：逗号 / 分号 / 空白分隔，四种前缀可混用；不带前缀的取值按机器码处理（本身是合法 IP 时按 IP 处理）。

| 前缀 | 匹配对象 | 取值来源 | 稳定性 |
| --- | --- | --- | --- |
| `machine:` | 机器码 | `X-Codex-Turn-Metadata` 的 `installation_id`，其次 `X-Codex-Installation-Id` 头、请求体 `client_metadata.x-codex-installation-id` / `client_metadata.installation_id` | 同一客户端安装不变，换网络/换 Key 都不变 |
| `client:` | 客户端标识 | `X-Client-Id` 头（客户端显式声明）；派生指纹（`auto:…`）也参与匹配，但它含来源 IP，换网络就变 | 显式声明时稳定 |
| `ip:` | 来源 IP / 网段 | 按可信代理规则解析出的 `ClientIP`，支持单地址与 CIDR | 固定出口 IP 时稳定，动态 IP / NAT 会漂移 |
| `key:` | API Key ID | 鉴权结果，只有鉴权之后才知道 | 专用 Key 时最稳、最不易误伤 |

```dotenv
# 只排除本机（Codex 机器码）+ 一个网段 + 某个专用 Key
CODEX_CONVERSATION_EXCLUDE=machine:92217c0d-827d-4af6-845e-dbe2d49b693e, ip:203.0.113.0/24, key:12
```

要点：

- 机器码 / 显式 `X-Client-Id` / 来源 IP 在鉴权**之前**就能判定，命中后直接放行，零额外开销；
  `key:` 与派生 `client_id` 必须等鉴权完成，属后置判定
- 配置项非法（如 `key:abc`、`ip:not-an-ip`）会让进程启动失败，避免排除项静默失效
- 命中日志限流为每分钟最多一条：`[conversation-archive] 命中排除项（machine），本次请求不归档`
- 排除项只影响**新请求**，已落库的历史存档不会删除；需要清理请走管理端/保留策略
- Codex 内部 guardian/审批/分类会话（`session_id` 前缀 `guardian:` 或 `guardian-v`）始终不写入用户会话存档
- 工具续轮（本次请求没有新的用户文本）会合并到同会话最近的用户轮次；找不到用户轮次的孤立续轮直接跳过，不产生 `user_message` 为空的记录
- 如何拿到本机机器码：`~/.codex/.codex-global-state.json` 里的
  `…-installation-id`（Codex Desktop），或抓一次请求看 `X-Codex-Turn-Metadata` 的 `installation_id`


## 3. 表结构

复用 `conversation_records`（PostgreSQL / SQLite / MySQL 5.6 三方言）。关键列：

| 列 | 说明 |
| --- | --- |
| `request_id` | 用户轮次唯一标识；没有请求 ID 或请求 ID 等于 `session_id` 时，为每个用户轮次分配新的唯一 ID；工具续轮不新增行 |
| `session_id` | 会话标识：`Session_id` / `Conversation_id` 头 → body 的会话字段 → 兜底请求上下文 ID |
| `api_key_id` / `api_key_name` | 调用方 API Key |
| `owner_email` | **不在存档里存**：查询时 `LEFT JOIN api_keys` 取 `api_keys.owner_email` |
| `client_id` / `client_ip` | 客户端标识与来源 IP |
| `endpoint` / `model` | 端点与模型 |
| `user_message` / `assistant_message` | 归档正文（列表查询默认不返回）；一个用户轮次只保留该轮用户原文和最新一次可见助手回复，工具续轮的进度会被最终回复更新 |
| `input_tokens` / `output_tokens` | 该用户轮次所有请求累计的 token 用量 |
| `status` / `status_code` / `duration_ms` | 结果与耗时 |
| `stream` / `truncated` | 是否流式、是否被截断 |
| `created_at` / `completed_at` | 时间 |

索引：`(owner_email, created_at)`、`(api_key_id, session_id, created_at)`、`(created_at)` 等。

## 4. 管理端接口（`X-Admin-Key`）

```
GET /api/admin/conversation-archives
GET /api/admin/conversation-archives/:id
PUT /api/admin/keys/:id/owner        # 维护归属人邮箱：{"owner_email":"a@b.c"}
```

列表过滤器（全部可选，AND 组合）：

| 参数 | 说明 |
| --- | --- |
| `api_key_id`、`owner_email` | 归属维度（`owner_email` 大小写不敏感） |
| `client_id`、`session_id`、`request_id` | 会话维度 |
| `model`、`endpoint`、`status`、`status_code` | 请求维度 |
| `stream`、`truncated`（`true`/`false`） | 布尔维度 |
| `keyword` | 同时匹配用户消息与助手回复（大小写不敏感） |
| `from`、`to` | 支持 RFC3339 / `YYYY-MM-DD` / `YYYY-MM-DD HH:MM:SS` / unix 秒 / 毫秒 |
| `order` | `asc` / `desc`（默认 `desc`） |
| `offset`、`limit` | 默认 0 / 50，上限 500 |
| `include_content` | 默认 `false`：列表只返回元数据与 `user_message_len`/`assistant_message_len` |

示例：

```bash
curl -s -H "X-Admin-Key: $ADMIN_SECRET" \
  'http://127.0.0.1:8080/api/admin/conversation-archives?owner_email=a@b.c&keyword=库存&limit=20'

curl -s -H "X-Admin-Key: $ADMIN_SECRET" \
  'http://127.0.0.1:8080/api/admin/conversation-archives/123'
```

读取正文（列表 `include_content=true`、详情、内部接口）都会写安全审计日志：
`ARCHIVE_READ` / `ARCHIVE_LIST` / `INTERNAL_ARCHIVE_ACCESS`。

## 5. 归属人怎么维护

存档**不复制**归属人，查询时 `LEFT JOIN api_keys` 取 `owner_email`，所以：

- 新增/调整某人归属，只需要维护 `api_keys.owner_email`
- **历史存档立刻按新邮箱可查**，不需要回填、重新采集或重建索引

三种维护方式：

1. **管理台**：密钥列表 → 新建/编辑弹窗里的「归属邮箱」字段（列表里也会显示）
2. 管理接口：`POST /api/admin/keys`（`owner_email` 字段）/ `PUT /api/admin/keys/:id`（`owner_email`）/ 专用 `PUT /api/admin/keys/:id/owner`
3. 直接改库：`UPDATE api_keys SET owner_email='alice@lechun.cc' WHERE id=12;`

```bash
# 管理接口
curl -s -X PUT -H "X-Admin-Key: $ADMIN_SECRET" -H 'Content-Type: application/json' \
  -d '{"owner_email":"alice@lechun.cc"}' \
  http://127.0.0.1:8080/api/admin/keys/12/owner

# 2) 直接改库（例如从人力/SSO 导入）
UPDATE api_keys SET owner_email='alice@lechun.cc' WHERE id=12;
```

想按「人名」查时，两种做法都行：把 `owner_email` 存成包含人名的形式（如 `alice@`），或者额外用 `api_key_name` 过滤。`api_keys(owner_email)` 上有索引。

## 6. 内部接口（给 AI / lechun-tools）

```
GET /api/v1/internal/conversation-archives            # 列表
GET /api/v1/internal/conversation-archives/:id        # 详情
GET /api/v1/internal/conversation-archives/stats      # 存档 token 用量聚合
GET /api/v1/internal/usage/stats                      # usage_logs 用量聚合
```

存档统计支持 `group_by=none|user|date|model|protocol|api_key`、`limit`、`order=asc|desc`；
`usage/stats` 的 `group_by` 兼容 tools 的取值（`user`/`api_key` 都映射到 API Key 维度，
`date` 暂不支持，返回空 items + 总计）。

鉴权**完全复用 sub2api 的内部身份断言**，两边配同一个共享密钥即可：

| 项 | 值 |
| --- | --- |
| 头 | `X-Lechun-Email`、`X-Lechun-Timestamp`（unix 秒）、`X-Lechun-Signature` |
| 签名串 | `email + "\n" + timestamp + "\n" + method + "\n" + path` |
| 签名 | `hex(HMAC-SHA256(secret, 签名串))` |
| 时钟窗口 | `INTERNAL_IDENTITY_MAX_SKEW_SECONDS`（默认 300s） |
| 开关 | `INTERNAL_IDENTITY_ENABLED=true` 且密钥非空，否则路由不存在（404） |

与 sub2api 的差异：codex2api 没有用户/角色体系，**这里只验证“调用方持有共享密钥”**，
`X-Lechun-Email` 仅作为调用方声明的身份写审计日志。谁能查全部存档由调用方
（tools）按自己的角色体系判断，codex2api 不重复实现权限模型。

> 建议 codex2api 与 sub2api 使用**两个不同的共享密钥**，任一侧泄露不会波及其它系统。

```bash
EMAIL=alice@lechun.cc
SECRET=...                       # 与 sub2api 相同的密钥
TS=$(date +%s)
PATH_ONLY=/api/v1/internal/conversation-archives
SIG=$(printf '%s\n%s\n%s\n%s' "$EMAIL" "$TS" "GET" "$PATH_ONLY" \
  | openssl dgst -sha256 -hmac "$SECRET" -r | cut -d' ' -f1)
curl -s "http://127.0.0.1:8080${PATH_ONLY}?owner_email=alice@lechun.cc" \
  -H "X-Lechun-Email: ${EMAIL}" \
  -H "X-Lechun-Timestamp: ${TS}" \
  -H "X-Lechun-Signature: ${SIG}"
```

过滤参数与管理端一致（`owner_email`/`api_key_id`/`session_id`/`keyword`/`from`/`to`/`limit` 等），
列表默认不返回正文。

同时兼容 tools 现有的 sub2api 参数契约（无需改 tools 的查询模型）：

| tools 参数 | codex2api 映射 |
| --- | --- |
| `page` / `page_size` | `offset` / `limit` |
| `user_id` | `api_key_id`（codex2api 没有用户体系） |
| `username` | `owner_email` 模糊匹配 |
| `session_key` | `session_id` |
| `protocol` | `openai_chat` → `/v1/chat/completions`、`openai_responses` → `/v1/responses`、`anthropic_messages` → `/v1/messages`、`gemini` → `/v1beta/models/…` |
| `start_time` / `end_time` | `from` / `to` |

## 7. MySQL 5.6 注意

- 补充列/索引走 `ensureMySQLColumn` / `ensureMySQLIndex`（5.6 没有 `ADD COLUMN IF NOT EXISTS`）；
`api_keys(owner_email)` 索引由 `EnsureAPIKeyOwnerEmail` 幂等创建
- 清理用 `DELETE ... ORDER BY id LIMIT n`（5.6 不支持带 `LIMIT` 的 `IN` 子查询）
- 布尔列是 `TINYINT(1)`；正文是 `LONGTEXT`（无默认值）
- 真 5.6 覆盖：`database/mysql_conversation_archive_integration_test.go`（匹配 CI 的 `TestMySQL.*Integration`）

## 8. 与 sub2api 的差异

sub2api 有用户/邮箱体系，接口按用户身份鉴权；codex2api 只有 API Key，因此：

- 归属人是 **API Key 上的邮箱**（`api_keys.owner_email`，查询时 join），不是登录用户
- 内部接口用共享密钥，不再做「邮箱 → 用户 → 是否管理员」这一跳
