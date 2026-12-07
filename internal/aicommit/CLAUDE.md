# aicommit/
> L2 | 父级: ../../CLAUDE.md

AI Commit 的核心（2026-12-07）：从已审阅的变更起草提交信息，经任意 OpenAI 兼容端点。它是本应用唯一会让代码离开这台机器的地方，所以每一步都有界、可见、可测：`Build` 在发送之前就决定「发什么、不发什么」，界面据此先让用户看；请求只由 `Payload` 构造；客户端只走 HTTPS（本机回环允许 HTTP）；key 只在钥匙串。无界面、无自己的 Git（快照来自 `gitworkbench`）。默认关闭，由 Settings → AI Commit 打开。

成员清单
- `config.go`：`Config`（`settings.AISettings` 解析默认值）、预设表（openai / deepseek / openrouter / ollama（免 key）/ custom）、`DefaultExcludes`、`Account`（每个端点一个钥匙串账户，换服务商不会把 A 的 key 发给 B）、`Ready`、`ValidEndpoint`。
- `payload.go`：`Build`——范围（仅文件名 / 已暂存 / 暂存+未暂存）、内置的敏感路径（`.env*`、密钥、`.ssh`、凭据…）永远排除，再叠加用户的模式；被排除的文件只出现在本地「Left out」，**永远不进请求**；总量上限 16 KiB，超出的文件降级为按文件概括，绝不截断半个 diff；最近 5 条提交标题作风格示例。
- `prompt.go`：系统消息（固定的「Always applied」规则 + 风格）与唯一的用户消息（只含 Payload）；`Tweak`（更短 / 更详细）。
- `client.go` / `errors.go` / `draft.go`：`Client.Generate` / `Test`（Test 只发一个固定词，不含代码）；拒绝跨主机或降级的重定向（key 不会被带走）；错误里洗掉 key；`Classify` 把失败分成 `Reason`（超时 / 密钥被拒 / 找不到 / 限流 / 其他状态 / 没有 key / 端点无效 / 不安全 / 取消…）让界面用 App 语言说；`Describe` 是同一分类的英文一行话（日志与测试用）；取消（Stop）是静默的；`ParseDraft` 去掉围栏与引号，首行为标题。
- `secret.go` / `keychain_darwin.go` / `keychain_other.go`：`Secrets` 接口、`MemorySecrets`（测试）、`Keychain`（`/usr/bin/security -i` 从 stdin 读命令，key 不进 argv；存成 `v1:`+hex 因为 `security -w` 会把非 ASCII 密码打印成 hex；写后读回校验）。
- `aicommit_test.go`：默认关闭、排除规则、范围、被排除文件不进请求、大 diff 概括、请求即 Payload、仅 https、chat-completions 协议、免 key 不发鉴权头、失败一行且不泄漏 key、Stop 静默、重定向不带 key、Test 只发固定探针、ParseDraft、账户按端点；`SOLCOGIT_KEYCHAIN_TEST=1` 才跑真实钥匙串往返。

[PROTOCOL]: 变更时更新此头部，然后检查 ../../CLAUDE.md
