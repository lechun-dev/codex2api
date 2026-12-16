# GitLab CI 发布

codex2api 的 GitLab 仓库为 `lechun/backend/codex2api`，发布流水线定义在 [`.gitlab-ci.yml`](../.gitlab-ci.yml)。

流水线阶段：

1. `verify:frontend`：构建前端、类型检查，并保留 `frontend/dist`
2. `verify:backend`：执行会话存档保护检查与 Go 测试
3. `build:binary`：构建 Linux amd64 二进制
4. `deploy:binary`：手动触发，按 release 目录发布到 codexProxyNew 并重启 systemd 服务

MySQL 5.6 集成测试目前仍由 GitHub Actions 执行；GitLab 共享 Runner 拉取 `mysql:5.6` 镜像不稳定，暂未纳入 GitLab 必需阶段。

## 需要的 GitLab 变量

在 `lechun/backend/codex2api` 的 `Settings -> CI/CD -> Variables` 中配置：

| 变量 | 说明 |
| --- | --- |
| `CODEXPROXYNEW_DEPLOY_USER` | codexProxyNew 的 SSH 用户，例如 `deployuser` |
| `CODEXPROXYNEW_DEPLOY_SSH_KEY` | 可登录该用户的 SSH 私钥内容，建议设为 masked |
| `CODEXPROXYNEW_SSH_KNOWN_HOSTS` | 可选；服务器主机公钥记录。未配置时使用工作流内置的已核验公钥 |
| `CODEXPROXYNEW_HEALTHCHECK_URL` | 可选；发布后的外部健康检查 URL |

这些值与 GitHub Actions 工作流使用的 `CODEXPROXYNEW_DEPLOY_USER`、`CODEXPROXYNEW_DEPLOY_SSH_KEY` 一致，需要从 GitHub Secrets 复制到 GitLab 变量；GitHub 的 secret 值无法通过 API 读取。

部署路径沿用：

- 运行目录：`/deploy/codex2api/current`
- 历史版本：`/deploy/codex2api/releases/<pipeline-iid>-<sha>`
- systemd 服务：`codex2api`

`deploy:binary` 在 `main` 和 tag 上显示为手动任务；没有配置 SSH 变量时不会生成该任务。GitHub Actions 的二进制发布流程保持不变。
