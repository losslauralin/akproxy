# Gemini 额度来自 Cloud Code 配额摘要

状态：已接受（2026-09-23）

## 背景

Gemini 页保存的是 Antigravity 登录。OpenUsage 用同一类令牌读取 Google Cloud Code 的配额：Gemini 共享池和非 Gemini 共享池各自的 5 小时与每周窗口。本地语言服务、对话库和估算花费不属于「当前可用额度」。

这个页面只有 Antigravity 账号，没有 Gemini API 或 Vertex AI 账号。周额度只存在于 Antigravity 的配额摘要里：参照实现 AxonHub 的 Antigravity 检查器也只认这一个来源，普通 Gemini 渠道没有周额度采集器。

## 决定

- 用该账号已保存的访问令牌请求 `retrieveUserQuotaSummary`。先试 daily 端点，再试正式端点。
- 每个请求带 Antigravity 客户端自己的 `User-Agent`：`antigravity/hub/<version> (aidev_client; os_type=linux; arch=amd64; cl=963137146)`。上游按 UA 里的版本段决定配额视图回哪些池：同一个令牌、同一个 body、同一个端点，版本段 `2.8.0` 及以上回两池四桶（`gemini-weekly`+`gemini-5h` / `3p-weekly`+`3p-5h`），裸 `antigravity`、`hub/1.0.0`、`1.5.13`、`hub/2.0.0`…`hub/2.7.0` 都只回 `3p` 组。实测门槛是 `2.8.0`，尾部的 `(aidev_client; …)` 段不影响结果，只有版本号说话。
- 版本号在运行时取，不写死：抓 `https://antigravity.google/docs/changelog`，正则 `rel-ide-x.y.z`（三段数字），按数值取最大版本，不依赖页面顺序，拼成 `antigravity/hub/<version>`。抓取超时 5 秒，结果按 `{version, fetchedAt}` 缓存 12 小时，缓存文件 `antigravity-version.json` 权限 0600，位置同账号目录。
- 抓取失败（网络、非 2xx、页面里没有版本号）时用缓存里的任何版本，不论多旧：一次网络故障不得让 Gemini 池整块消失。失败后 5 分钟内不再重试，避免每次额度读取都等一次超时。
- 连缓存都没有时发裸 `antigravity`，于是如实只显示上游给出的非 Gemini 池（`claude_5h`/`claude_weekly`），不造 Gemini 行。取舍：不引入编译期版本常量，因为写死的版本会随 Antigravity 升级落到门槛之下，而常量无法证明自己仍在门槛之上；宁可少显示一个池，也不发一个可能已经过期的版本号去假装拿到两池。
- akproxy 保存的 Antigravity 登录里没有项目号字段，先用 `loadCodeAssist` 的 `cloudaicompanionProject` 取一次，再放进摘要请求 body 的 `project`。账号文件里已经有项目号时直接用。项目号不是 Gemini 池出现的前提：UA 改对之后，摘要 body 里带不带 `project` 都回两池四桶；它留给旧接口路径用。
- 池和周期都按 Antigravity 自己给出的名称识别，不靠重置时间反推。池取自 bucket 的 `bucketId`/`id` 与 group 的 `displayName`/`name`：含 `gemini` 的进 Gemini 池，含 `claude`、`gpt`、`3p-` 的进非 Gemini 池。周期取自 bucket 的 `window`、`bucketId`、`displayName`：`5h` 或 `session` 是 5 小时，`7d`、`week`、`weekly`、`7 day` 是每周。按完整词匹配，`15h`、`biweekly`、`semi-weekly` 不算。识别不出池或周期、`disabled`、缺剩余比例的桶都不显示，也不当成用尽或未使用。
- 同一个池和周期出现多条时，保留已用比例最高的那条。剩余比例既认顶层的 `remainingFraction`，也认 `remaining` 里 `case` 为 `remainingFraction` 的 `value`。`resetTime` 接受 RFC3339 字符串和秒、毫秒时间戳。
- 可解析的摘要是权威结果：它报什么就显示什么。摘要缺某个池时不去模型池补行。模型级数据只有 session 剩余比例，永远推不出每周窗口，用它补出 `gemini_5h` 会把「摘要没给 Gemini 池」这个事实掩盖成一张看起来完整的卡片：那正是之前「只有 5 小时、没有每周」却查不出原因的来源。
- 摘要可解析但一个窗口都没有时，同样是权威结果，停在「暂无额度窗口」，不去问模型池。
- 只在摘要端点不可用时才退到旧接口：摘要返回 404 或 501（上游没有这个接口），或返回 2xx 但不是配额响应。摘要返回其他非 2xx（5xx、429 等）算读取失败，报「额度暂时读不到」，不拿旧接口的模型级窗口顶替，也不据此判断没有周额度。
- 退到 `fetchAvailableModels` 后仍没有窗口时，再用 `loadCodeAssist` 的项目号调用 `retrieveUserQuota`。这两条旧路径只产生 5 小时窗口，并按池保留剩余比例最低的模型，不从中推测每周额度。旧路径省略的配额信息按该接口的约定视为该模型已用尽。
- `retrieveUserQuota` 的桶带 `bucketId` 时按这个名字认池和周期（`gemini-weekly` 因此能出每周窗口），只有 `modelId` 的老桶仍按模型名归池、按 session 计时。
- 模型池路径也只按名称分池：模型 key、`model`、`displayName`（都没有时用 key）里含 `gemini` 的进 Gemini 池，含 `claude`、`gpt`、`3p-` 的进非 Gemini 池，都不含的模型不计入。
- 黑名单里的内部模型和预览模型不进池。`fetchAvailableModels` 里的 tab 补全预览（`tab_flash_lite_preview`、`tab_jump_flash_lite_preview`）没有 `displayName`，黑名单挡住它们，免得模型 key 被当成模型名。
- 套餐名来自 `loadCodeAssist`。读取失败只省略套餐名。
- 访问令牌被拒绝且账号带有刷新令牌时，用 Antigravity 安装应用的 OAuth 客户端在内存里换一次访问令牌并重试。额度读取不改账号文件。
- 不连接本机 Antigravity 语言服务，也不扫描本地对话来估算花费。Kimi 仍没有厂商额度接口。

## 备选与后果

- 只读本地语言服务要求 Antigravity 正在运行，而 akproxy 的账号是自己的浏览器登录。
- 把摘要失败后的空结果当成「已用尽」会把缺字段显示成假零。可解析的空摘要停在「暂无额度窗口」。
- 刷新后写回账号文件可能和正在运行的代理抢同一份登录。额度读取只使用内存中的新访问令牌。

## 验证

解析测试覆盖四个桶、缺剩余比例、`disabled` 桶、`remaining` 包装、空摘要、`7d`/`week`/`session`/`five hour` 这些命名、`15h` 与 `biweekly` 不算周期、同一池同一周期取已用更高的一条，以及旧模型响应的分池。额度读取测试覆盖：摘要只有 `3p` 桶时只出 `claude_5h`、`claude_weekly` 两行且不请求模型池（模型级数据不得造出 gemini 行），版本解析测试覆盖页面顺序打乱时取数值最大、抓取失败时用已过期缓存、无缓存时发裸 `antigravity`、缓存文件 0600 与内容；摘要请求带解析出来的版本段 `User-Agent`，摘要 500 时不退到旧接口而报「额度暂时读不到」，摘要与旧接口都是 404 时报「额度响应里没有可用的窗口」，项目号进摘要请求 body（账号文件没有项目号时先用 `loadCodeAssist` 取到），以及上游返回「Gemini Models」组时 `gemini-weekly` 变成每周窗口、四个窗口齐全。前端构建确认 Gemini 卡片能显示这些窗口。
