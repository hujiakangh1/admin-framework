---
name: git-push
description: 规范化提交与推送代码到远程仓库（origin/gitee）。需要执行 git add/commit/push 或推送前合规检查时使用。
---

# Git 推送规范

适用：把本地变更提交并推送到远程仓库时，按本规范执行。规则来源于 `aiDoc/relations/development-workflow.md` 与 `aiDoc/relations/licensing-and-branding.md`，冲突时以那两份为准。

## 推送前检查（必做）

1. `git status` 确认工作区状态与待提交文件
2. `git branch --show-current` 确认当前分支符合分支策略
3. 复核暂存内容，确认不含敏感信息（见安全红线）
4. 若涉及版权 / 许可证 / 品牌文件，遵守 `licensing-and-branding.md`：不删除、不弱化、不绕过版权声明与署名

## 分支策略

- `main`：生产分支（主分支名用 `main`，不用 `master`）
- `develop`：开发分支
- `feature/*`：功能分支
- `hotfix/*`：热修复分支

## 提交规范

- 格式：`type(scope): description`
- type：`feat` `fix` `docs` `style` `refactor` `test` `chore`
- 描述简明、聚焦；避免 `first commit` `update` 等无信息量 message
- 一次提交只做一件事

## 标准流程

```bash
git status
git add <具体文件>                      # 确认无敏感文件后再 add
git commit -m "type(scope): 描述"
git pull --rebase origin <分支>          # 同步远程，避免无谓 merge commit
git push -u origin <分支>                # 首次推送带 -u；后续去掉
```

## 推送规则

- 首次推送用 `git push -u origin <分支>` 设置上游
- 禁止 `--force` 推 `main` / `develop`；确需覆盖历史用 `--force-with-lease`，且仅限自己的 feature 分支
- 推送前先 `git pull --rebase` 同步

## 安全红线

- 不提交：`.env*`、密钥、token、本地凭据、`node_modules/`、构建产物、IDE 私有配置
- 不提交客户数据、生产连接串
- 不为"去指纹"删改版权声明、署名、LICENSE、品牌标识
- 大文件 / 二进制走 LFS 或外部存储，不入库

## 远程配置

- 当前 origin：`https://gitee.com/hu-jiakang11/enterprise.git`
- 添加：`git remote add origin <url>`
- 更换：`git remote set-url origin <url>`
- 查看：`git remote -v`

## 认证

- gitee https 推送需用户名 + 密码或 token；若 push 报认证失败，在会话输入框用 `! git push -u origin main` 自行执行（支持交互输入凭据）
- 推荐配置凭据缓存或 SSH key
