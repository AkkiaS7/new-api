# selfhost 镜像发布

仓库维护者在启用 Actions 前须逐项停用 main 继承的发布与同步工作流。每次快进 main 前复核新增工作流。若无法枚举或确认停用状态，保持 Actions 关闭。

1. 对 main、selfhost 禁止强推与删除。selfhost 要求通过 PR 合入、至少一名独立评审批准，并要求以下 GitHub Actions 检查通过。
   - Backend vet, build, and test
   - Frontend typecheck and test
   - Selfhost image
2. 为 `v*-selfhost.*` 限制创建者，仅允许发布维护者创建。另设无豁免规则禁止更新与删除。标签会选择执行的工作流版本，创建者须在推送前确认目标是已审核的 selfhost 最新合入提交。
3. 等待该提交的 Selfhost CI push 运行成功。使用轻量标签，例如 `git tag v1.0.0-rc.53-selfhost.1 origin/selfhost`，核对远端分支头后执行 `git push origin refs/tags/v1.0.0-rc.53-selfhost.1`。版本支持三段数字和可选预发布标识，selfhost 序号从 1 开始。
4. [发布工作流](workflows/selfhost-release.yml) 核验保护状态、分支头、已合入 PR 和 CI，写入 VERSION，构建 linux/amd64 并推送同名版本。检查失败时查看 verify 日志，修复后使用新序号。可运行 `bash .github/test-release.sh` 离线检查门禁。
5. 核对 GHCR 包公开可见性，用空 Docker 配置按推送摘要拉取 `ghcr.io/akkias7/new-api@sha256:<摘要>`，检查 OCI 来源、提交、版本标签及程序版本。发布不触发部署。
