# v3.3.1+ 上游合入与 MySQL 兼容说明

日期：2026-12-22；维护人：lq。

## 合入范围

- 合入上游 `james-6-23/codex2api` 的 main 至 `c5f0b276`（2026-12-22）。
  合入前本地 main 的上游基线是 v3.3.0（`44e1af67`）。
- 35 个上游提交，199 个文件（+14,235 / −1,031）。上游 main 已越过 `v3.3.1-ip-allowlist` 18 个提交。
- 冲突 10 个文件：`CHANGELOG.md`、`admin/handler.go`、`admin/key_usage_public_auth.go`、`database/api_key_usage.go`、
  `database/postgres.go`、`database/usage_compaction_history_test.go`、`frontend/src/pages/APIKeys.tsx`、
  `proxy/handler.go`、`proxy/responses_ws.go`、`proxy/translator.go`。
  - 保留本地：归属邮箱 owner_email 编辑（按上游新的「按字段 diff 拆 patch」结构保留）、Image Studio only 限制、
    最近使用时间有界缓存（loadDisplayStats）、会话记录/归档、各 MySQL 分支等。
  - 接入上游：API Key IP 白名单、codex_ws_fallback 设置、requested_reasoning_effort 列、
    apiKeyLimitsInput、wsTransports、WebSocket→HTTP fallback（video / wsTurn 参数）、prompt cache / tool output 修复等。

## MySQL 兼容

1. 新表（`database/mysql.go`）
   - `image_prompt_sources` / `image_prompt_source_items`：新增 MySQL DDL；5.6 不支持 TEXT DEFAULT，
     `last_error` / `last_warnings` 在建表时 NOT NULL，`InsertImagePromptSource` 的 INSERT 显式补 `''` / `'[]'`。
     索引 `idx_image_prompt_sources_target` 用 5.6 可用的前缀列 `(owner(20),repo(30),ref(40),path(60))`
     代替 PostgreSQL 的 LOWER(...) 表达式唯一索引（仅普通索引，等价性弱于 PG，只能依赖该索引加速查询）。
   - `usage_cleanup_quota`（v3.3.1 过滤清理功能）：加入 `ensureAPIKeyWeeklyResetMySQL` 的建表列表 + 时间索引。
2. 新列
   - `usage_logs.requested_reasoning_effort VARCHAR(100) DEFAULT ''`
   - `system_settings.codex_ws_fallback TEXT NULL`（systemSettingsMySQLDDL + mysql56SystemSettingsColumns +
     GetSystemSettings 的 COALESCE 读取 + 保存参数 $141）
3. `database/usage_cleanup.go` MySQL 分支
   - 指纹时间戳改用 `CAST(u.created_at AS CHAR)`（MySQL 不认 `AS TEXT`）
   - 用 `SELECT id FROM usage_logs ORDER BY id DESC LIMIT 1 FOR UPDATE` 锁最大 id / supremum gap，
     代替 PostgreSQL 的 `LOCK TABLE ... SHARE ROW EXCLUSIVE MODE`（与 ClearUsageLogs 的 MySQL 路径一致）
   - MySQL 临时表不随事务回滚：建表前先 `DROP TEMPORARY TABLE IF EXISTS selected_usage_cleanup`，
     收尾用 `DROP TEMPORARY TABLE`
   - baseline 累计更新改用 `UPDATE ... JOIN (SELECT ...) 派生表`：MySQL 不支持多列行赋值，
     且 TEMPORARY 表在同一语句中只能引用一次
4. `UpdateAPIKey` 里 limits 的 `::jsonb` cast 加 MySQL 保护（`!isSQLite() && !isMySQL()`）。
5. 测试
   - `usageLogInsertColumnCount` 85→86（+requested_reasoning_effort）
   - 系统设置重写占位符 144→146，wantTail 按新的参数顺序更新
   - APIKeys owner_email 源码断言改为 patch 形式 + changedKeyFields diff
   - `TestFilteredUsageCleanup` 增加 mysql 子用例（`CODEX2API_MYSQL_TEST_DSN` 存在时）：执行前按基线+明细重算
     rollup（共享测试库里其它用例可能留下未对齐的累计）

## 验证

- `go build ./...`、`go vet ./...`
- `go test -count=1 ./...`，`CODEX2API_MYSQL_TEST_DSN` 指向本地 MySQL 8.4 的 **utf8mb4 默认库**：全绿
- `go test ./database -run 'TestMySQL.*Integration|TestAPIKeyAuthRevisionMySQL'`：通过
- frontend：`tsc --noEmit`、`npm test`（584/584）、`npm run build`：通过
- 注意：MySQL 8.4 测试库需要 utf8mb4 默认字符集；utf8mb3 默认库会报 3988 collation 错误（CI 用 utf8mb4）。

## 未做

- 未部署、未打 tag。
