# selfhost 镜像发布

仓库维护者须逐项停用 main 已注册的上游发布与同步工作流。新 fork 若尚未注册这些工作流，可在确认没有定时或分支推送触发器后，暂停打标签、手动触发和面向 main 的 PR 变更，仅触发 selfhost 的只读 PR 检查。核对运行记录，若出现上游发布或同步任务，立即关闭仓库 Actions 并排查。

首次及后续每次快进 main 前复核工作流与触发条件，快进后复查注册列表。对已注册的 docker-build、docker-image-branch、electron-build、plugin-sync、release 和 sync-release-to-gitcode 工作流逐项禁用并确认 `disabled_manually`。未注册的工作流不视为已禁用。仅对已清理上游发布与同步工作流的 selfhost 提交打发布标签。

1. 对 main、selfhost 禁止强推与删除。selfhost 要求通过 PR 合入、至少一名独立评审批准，并要求以下 GitHub Actions 检查通过。
   - Backend vet, build, and test
   - Frontend typecheck and test
   - Selfhost image
2. 为 `v*-selfhost.*` 限制创建者，仅允许发布维护者创建。另设无豁免规则禁止更新与删除。标签会选择执行的工作流版本，创建者须在推送前确认目标是已审核的 selfhost 最新合入提交。
3. 等待该提交的 Selfhost CI push 运行成功。使用轻量标签，例如 `git tag v1.0.0-rc.53-selfhost.1 origin/selfhost`，核对远端分支头后执行 `git push origin refs/tags/v1.0.0-rc.53-selfhost.1`。版本支持三段数字和可选预发布标识，selfhost 序号从 1 开始。
4. [发布工作流](workflows/selfhost-release.yml) 核验保护状态、分支头、已合入 PR 和 CI，写入 VERSION，构建 linux/amd64 并推送同名版本。检查失败时查看 verify 日志，修复后使用新序号。可运行 `bash .github/test-release.sh` 离线检查门禁。
5. 核对 GHCR 包公开可见性，用空 Docker 配置按推送摘要拉取 `ghcr.io/akkias7/new-api@sha256:<摘要>`，检查 OCI 来源、提交、版本标签及程序版本。发布不触发部署。
