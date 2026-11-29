# API key 预设上游

## 问题与背景

当前 akproxy 仅提供 7 个浏览器登录上游页（Codex、Grok、Claude、Gemini、Kimi、Devin、Meta），不包含任何上游 API key 表单。大量用户同时持有厂商官方按量 API key 或订阅/套餐型 API key（如各家 Coding Plan / Token Plan），目前只能手工编辑 `config.yaml` 才能接入，既容易写错端点和模型清单，又难以在窗口内维护多把 key。

本特性参考 `yetone/magpie` 的 `internal/provider/presets.go`，在应用内提供一个专门的「API key」预设上游管理页，精选 34 项主流直连与订阅套餐厂商预设，另加 1 项由用户填写端点的「OpenAI 兼容」条目（共 35 项），让用户选厂商、填 key 即可接入本机代理，同时严格隔离用户手写在 `config.yaml` 中的配置。

## 用户与用户故事

目标用户仍是本机单人使用者，把本地编程工具指向 akproxy。

- 我有某家厂商的 API key（按量或订阅套餐），在侧边栏打开「API key」页，搜索选中预设厂商、粘贴 key 后即可添加，不需要自己查 base URL 和手工拼模型列表。
- 我在同一家厂商下有多把 key，把它们都加到同一张厂商卡片里，共享固定端点和模型清单，由设置页配置的路由策略统一调度。
- 我用的是带区域或套餐变体的厂商（例如智谱 Coding Plan 与按量、火山引擎 Coding Plan 与 Agent Plan、小米 MiMo 不同区域），在卡片内切换预设提供的区域/套餐变体即可更新端点，不必手改 URL。
- 厂商上新模型时，我在卡片里点一次在线刷新即可用当前 key 拉取最新模型列表；如果某款新模型接口还没返回或该套餐没有 `/models` 接口，我也能手动增删模型 ID。
- 我之前在 `config.yaml` 里手写了自定义的 `openai-compatibility` 或原生 key 条目；我在「API key」页里任意增删改预设厂商，都不会影响或删掉我手写的条目。

## 目标

- 在侧边栏新增独立入口，用一个页面收纳全部 35 项预设上游的添加与管理。
- 复用 `config.yaml` 作为上游凭据与路由的唯一事实来源，写入后服务运行中自动热重载生效，无需重启。
- 支持同厂商一卡片多把 key，共享固定端点与模型清单，按设置页路由策略（`round-robin`、`weighted-round-robin`、`fill-first`）分配。
- 内置 34 项的端点固定只读（有区域/套餐变体时提供受控切换）；唯一的「OpenAI 兼容」条目（ID `openai-compatible`）由用户在卡片里填写 base URL，用于中转、自建网关这类没有内置条目的上游。
- 模型清单默认由内置快照或预设静态列表自动填入，并支持一键在线刷新与手动增删模型 ID。
- 硬性隔离本页自建条目与用户手写条目：本页绝不展示、修改或删除用户手写在 `config.yaml` 中的任何 `openai-compatibility` 或原生 key 条目。

## 非目标

- 改动现有 7 个浏览器登录页（Codex、Grok、Claude、Gemini、Kimi、Devin、Meta 仍只有浏览器登录与账号列表，无 API key 表单）。
- 除「OpenAI 兼容」一条之外，再提供更多自由填写 URL 的预设条目；也不为某个具体中转/聚合品牌单独建条目。
- 模型别名映射表单（本页仅管理模型 ID，写入时 `alias` 默认等于 `name`）。
- 纳入以下排除项：
  - 中转与聚合平台（如 OpenRouter、Vercel AI Gateway、GMI Cloud、OpenCode Zen、Kilo Gateway 等）。
  - 云账号特殊鉴权或资源端点型服务（AWS Bedrock、Google Vertex AI、Azure OpenAI 等）。
  - 非聊天模型厂商（如 Voyage AI 仅提供 embedding/rerank）。
  - magpie 自有的 decision-model / Jev 路由决策机制与多模态专用列表（仅保留聊天模型）。
  - 本机推理服务 5 项（如 Ollama 本地、LM Studio、llama.cpp、vLLM 等）与 Remote magpie。
- 上游 API key 额度或余额查询、测试对话调试器。
- 原始 YAML 配置编辑器或接管外部已有配置文件。

Command Code 曾列入上面的中转与聚合平台排除清单，现改为入列（用户明确要求，且它的接法与其他中转不同、可被本页完整表达）：

- 它是单一厂商的订阅型 Provider API，不是多厂商聚合网关：一把 key 同时服务 chat、Responses 与 Anthropic Messages 三条线，模型清单由它自己的 `GET https://api.commandcode.ai/provider/v1/models` 给出，免凭证、200、105 个模型，每个模型带 `supported_endpoints`。
- 接法取自 `yetone/magpie` 的 `internal/provider/presets.go:677-681`：KindRelay，两条基准端点。chat 与 responses 用 `https://api.commandcode.ai/provider/v1`（即 `/v1/chat/completions`、`/v1/responses`），Anthropic 线用父路径 `https://api.commandcode.ai/provider`（即 `/v1/messages`，注意没有 `/v1`）。
- 鉴权只认 `Authorization` 头：OpenAI 两线发 `Bearer`，Anthropic 线 magpie 先同时发 `x-api-key` 与 `Authorization`，被 401 后收敛成单头。本应用的 SDK 对非 `api.anthropic.com` 的 `claude-api-key` 上游只发 `Authorization: Bearer`（`internal/runtime/executor/claude_executor_request.go` 的 `isAnthropicUpstreamURL` 分支），正好是它收敛后的形态。
- 105 个模型的线路分布不齐：chat+responses 76 个、仅 chat 13 个、仅 /messages 12 个、三条全有 3 个、chat+messages 1 个。因此预设必须按模型选线，不能假设所有模型都支持三条线（见下面的写入分区规则）。

## 预设范围（35 项）

入列清单严格限定为以下 35 项（ID 与端点定义取自 `yetone/magpie` 的 `internal/provider/presets.go`，第 35 项「OpenAI 兼容」是本应用自己的条目）：

### 订阅 / 套餐型（21 项）

| 序号 | 预设 ID | 显示名称 | 区域 / 套餐变体 | 写入分区 |
| --- | --- | --- | --- | --- |
| 1 | `kimi-code` | Kimi Code | 无（国际站固定端点） | `openai-compatibility` |
| 2 | `kimi-code-cn` | Kimi Code (China) | 无（中国站固定端点） | `openai-compatibility` |
| 3 | `qwen-token-plan` | Qwen Token Plan | 无（固定端点 + 静态模型清单） | `openai-compatibility` |
| 4 | `bailian-token-plan` | Bailian Token Plan | 无（固定端点 + 静态模型清单） | `openai-compatibility` |
| 5 | `alibaba-token-plan` | Alibaba Cloud Token Plan | 无（固定端点 + 静态模型清单） | `openai-compatibility` |
| 6 | `qwencloud-token-plan` | Qwen Cloud Token Plan | 无（固定端点 + 静态模型清单） | `openai-compatibility` |
| 7 | `zhipu` | Zhipu GLM | 有（Pay as you go / Coding Plan） | `openai-compatibility` |
| 8 | `zai` | Z.ai | 有（Pay as you go / Coding Plan） | `openai-compatibility` |
| 9 | `minimax` | MiniMax | 无（国际站固定端点） | `openai-compatibility` |
| 10 | `minimax-cn` | MiniMax (China) | 无（中国站固定端点） | `openai-compatibility` |
| 11 | `stepfun` | StepFun | 有（Step Plan / Pay as you go） | `openai-compatibility` |
| 12 | `stepfun-cn` | StepFun (China) | 有（Step Plan / Pay as you go） | `openai-compatibility` |
| 13 | `xiaomi` | Xiaomi MiMo | 有（Plan China / Singapore / Europe / Pay as you go） | `openai-compatibility` |
| 14 | `baidu-qianfan` | Baidu Qianfan | 有（Token Plan Personal / Enterprise / Pay as you go） | `openai-compatibility` |
| 15 | `tencent-cloud` | Tencent Cloud | 有（Plan China 等预设变体） | `openai-compatibility` |
| 16 | `huaweicloud` | Huawei Cloud MaaS | 有（Token Plan / Pay as you go） | `openai-compatibility` |
| 17 | `volcengine` | Volcengine Ark | 有（Coding Plan / Agent Plan / Pay as you go 等预设变体） | `openai-compatibility` |
| 18 | `longcat` | LongCat | 无（固定端点） | `openai-compatibility` |
| 19 | `opencode-go` | OpenCode Go | 无（固定端点） | `openai-compatibility` |
| 20 | `clinepass` | ClinePass | 无（固定端点 + `cline-pass/` 前缀过滤与静态模型清单） | `openai-compatibility` |
| 21 | `command-code` | Command Code | 无（两条基准端点：chat/responses 用 `/provider/v1`，Anthropic `/messages` 用 `/provider`） | `openai-compatibility` + `claude-api-key` |

### 按量厂商（14 项）

| 序号 | 预设 ID | 显示名称 | 区域 / 套餐变体 | 写入分区 |
| --- | --- | --- | --- | --- |
| 23 | `anthropic` | Anthropic | 无（原生固定端点 `https://api.anthropic.com`） | `claude-api-key` |
| 22 | `openai` | OpenAI | 无（固定端点） | `openai-compatibility` |
| 24 | `google` | Google Gemini | 无（OpenAI 兼容固定端点） | `openai-compatibility` |
| 25 | `deepseek` | DeepSeek | 无（固定端点） | `openai-compatibility` |
| 26 | `xai` | xAI | 无（固定端点） | `openai-compatibility` |
| 27 | `moonshot` | Kimi | 无（国际站固定端点） | `openai-compatibility` |
| 28 | `moonshot-cn` | Kimi (China) | 无（中国站固定端点） | `openai-compatibility` |
| 29 | `qwen` | Qwen | 无（DashScope 国际站固定端点） | `openai-compatibility` |
| 30 | `qwen-cn` | Qwen (China) | 无（DashScope 中国站固定端点） | `openai-compatibility` |
| 31 | `mistral` | Mistral | 无（固定端点） | `openai-compatibility` |
| 32 | `groq` | Groq | 无（固定端点） | `openai-compatibility` |
| 33 | `ollama-cloud` | Ollama Cloud | 无（固定端点） | `openai-compatibility` |
| 34 | `nous` | Nous Portal | 无（固定端点） | `openai-compatibility` |
| 35 | `openai-compatible` | OpenAI Compatible | 无（端点由用户填写） | `openai-compatibility` |

### OpenAI 兼容（用户填写端点）

`openai-compatible` 是本页唯一不带端点的预设：它代表用户自己的中转、自建网关或其它 OpenAI 兼容服务。

- 顶部添加区选中它后，原来的只读端点位置换成端点输入框；端点必填，格式校验在写盘前完成，失败不写 `config.yaml`。
- 接受的地址：以 `http://` 或 `https://` 开头、带主机名。`http`、`127.0.0.1`、本机名和内网地址都接受（本机网关是常规用法）。末尾斜杠在写入前去掉。
- 拒绝的地址：没有 scheme、scheme 不是 http/https、缺主机名、URL 里内嵌用户名或密码、带查询参数或片段。
- 模型清单没有内置来源：添加时先用填写的 key 对该端点 `GET <base-url>/models` 拉取一次；拉取失败不阻塞保存，改为要求用户手填至少一个模型 ID。保存后仍可用卡片里的「刷新模型」用已存 key 在线更新。
- 卡片里的端点可随时编辑：保存后写回同一条 `akproxy-preset:openai-compatible` 条目的 `base-url`，不会退回任何内置地址。
- 删除最后一把 key 或整张卡片不受端点校验影响，坏地址也总能删掉。

写入分区规则：

- 每家预设写入一个最匹配分区：具备 OpenAI 兼容端点的写入 `openai-compatibility`；无 OpenAI 兼容端点的原生厂商（当前仅 `anthropic`）写入对应原生分区（`claude-api-key`）。
- 唯一例外是 `command-code`：它同时写入 `openai-compatibility`（`base-url: https://api.commandcode.ai/provider/v1`）与 `claude-api-key`（`base-url: https://api.commandcode.ai/provider`）。两条分区的模型集合由 `supported_endpoints` 决定，互不重叠：只有"仅 /messages"的模型写入 `claude-api-key`，其余（chat 或 chat+responses 及其与 /messages 的并集）写入 `openai-compatibility`。因此同一个模型名不会同时出现在两个分区里，路由不会歧义。

## 页面形态与用户流程

### 侧边栏入口

侧边栏在 Meta 之后、「设置」底部固定项之前新增第 9 项「API key」。点击进入单页视图，收纳全部 35 项预设厂商的添加与管理。

### 顶部添加区

- 提供支持关键词搜索的 35 项预设厂商选择器（可按厂商名称、ID、中文/英文常用名检索，并区分订阅/套餐型与按量厂商）。
- 选中带区域或套餐变体的预设时，展示对应的受控变体选择器（默认选中预设首项）。
- 展示所选厂商的端点：内置预设为只读文本、不可编辑；有两条基准端点的预设（`command-code`）两条都展示，并标明各自服务的线路。
- 选中「OpenAI 兼容」时，这一位置换成端点输入框（必填，格式校验同上），并说明支持 http 与本机、内网地址。
- 提供 API key 输入框与「添加」操作。
  - 若该厂商尚未添加，提交后立即创建该厂商卡片、自动填入初始模型清单并写入 `config.yaml`。
  - 若该厂商已存在卡片，提交后将这把新 key 追加到该厂商卡片的 key 列表中（不允许重复 key），而不创建第二张同名厂商卡片。

### 已添加厂商卡片列表

顶部添加区下方列出当前由本页管理的已添加厂商卡片，一厂商一张卡片。卡片内包含：

1. **头部信息**：厂商图标、显示名称、端点（内置预设只读；「OpenAI 兼容」显示用户填写的地址，编辑入口在卡片内）、带变体预设的区域/套餐切换器、删除厂商操作。
2. **API key 列表与状态**：
   - 展示该厂商下已配置的全部 key，默认遮挡显示，提供单行显示/隐藏、复制与删除操作；提供卡片内「添加 key」输入入口。
   - 当卡片存在多把 key 时，它们共享同一端点与模型清单，由设置页配置的路由策略（`round-robin`、`weighted-round-robin`、`fill-first`）调度。
   - 删除该厂商的最后一把 key 等同于移除该厂商条目（须经确认，避免误删）。
3. **模型清单与刷新**：
   - 展示当前写入该厂商的模型 ID 列表；同时写入两个分区的预设（`command-code`）展示两处模型的并集，按线路标注每个模型写入哪个分区。
   - 提供「刷新模型」操作：使用该厂商卡片内已保存的 API key 向预设端点在线拉取最新模型列表并更新。
   - 提供手动添加模型 ID 输入框与单项删除操作；不提供别名映射字段，写入时 `alias` 默认等于 `name`。
4. **删除厂商**：删除前弹出确认对话框；确认后从 `config.yaml` 移除本页管理的该预设条目（并清理对应原生归属索引），正在运行的服务通过热重载停止使用该厂商。

「OpenAI 兼容」卡片另有「端点地址」一栏：输入框 + 「保存端点」。保存后写回同一条目的 `base-url`，服务运行中热重载；格式非法时在卡片上就地提示，不写文件。

### 立即写入与热重载

延续本应用其他配置页的契约：所有合法的增删改操作（添加厂商、增删 key、切换区域/套餐变体、刷新或手动增删模型、删除厂商）立即写入 `config.yaml`，无单独的「保存」按钮，也不拦截切换侧边栏。服务运行中通过热重载即时生效，不改变导航栏「启动 / 停止 / 重启」按钮状态。

### 归属隔离（用户可见行为）

- 本页只列出由本页创建的预设条目。
- 用户手写在 `config.yaml` 中的 `openai-compatibility` 条目或原生 key 条目（如手写的 `claude-api-key`）不会出现在本页列表中，本页的任何新增、修改、刷新或删除操作均不得改动或删除它们。
- 与首页联动：通过本页添加的任意非空上游 API key 均计为有效上游凭据，首页据此进入「启动服务」空状态或运行中的「接入 / 测试」视图；删空全部上游凭据（含浏览器登录账号、本页预设 key 及手写 key）后首页恢复无凭据引导状态。

## 界面状态与失败处理

- **空状态**：尚未通过本页添加任何预设厂商时，顶部添加区保留，下方展示简洁的空状态引导，说明可从上方选择 35 项预设厂商并填写 API key 接入。
- **读取失败**：读取 `config.yaml` 或归属索引失败时，显示错误与重试按钮，不得误显示为空列表。
- **表单校验失败**：
  - key 为空（或仅空白字符）：拦截提交并提示原因，不写入文件。
  - 同一厂商内重复添加相同 key：拦截提交并提示重复，不写入文件。
  - 尝试删除 `openai-compatibility` 厂商的最后一个模型 ID：阻止落盘并提示至少保留一个模型，防止生成 CLIProxyAPI 无法加载的无效配置。
  - 「OpenAI 兼容」的端点为空、没有 http/https scheme、缺主机名、内嵌凭据或带查询参数/片段：拦截提交并提示原因，不写入文件。
- **初始模型为空的预设**：对于内置快照与静态清单均无默认模型的预设（如 `nous`、`openai-compatible`），添加时先尝试用用户填入的 key 在线拉取一次 `/models`（「OpenAI 兼容」拉的是用户填写的端点）；若拉取失败，提示用户手动输入至少一个模型 ID 后再完成写入，不写入无模型的无效 `openai-compatibility` 条目。
- **在线刷新模型失败或不支持**：
  - 网络错误、鉴权失败（如 401/403）、超时或响应格式无效时，通过 toast 提示失败原因，保留刷新前已保存的模型列表不变。
  - 对已知无 `/models` 接口的预设或变体（如 Baidu Qianfan 套餐、Volcengine Ark 套餐），在线刷新入口置为不可用或点击后明确提示该套餐不支持在线拉取模型、请使用内置列表或手动增删。
- **写入失败**：若因文件权限、磁盘错误或客户端密钥不变量等原因写入失败，toast 提示错误原因，界面回滚到磁盘最新状态，不向运行中的服务暴露半成品配置。
- **隐私与直播模式**：key 默认遮挡展示，仅在用户主动切换显示时可见；日志与错误 toast 中不得明文回显完整上游 API key。

## 验收标准

1. 侧边栏第 9 项为「API key」，位于 Meta 之后、「设置」底部固定项之前；原有 7 个浏览器登录页保持不变，仍无 API key 表单。自定义上游只通过本页的「OpenAI 兼容」条目接入，应用不新增独立的 URL 表单页。
2. 顶部选择器准确包含上述 35 项预设（21 订阅/套餐型 + 14 按量厂商），支持关键词搜索，且不包含已明确排除的中转/聚合品牌条目、Bedrock/Vertex/Azure、Voyage、本机服务及 Remote magpie。
3. 选中内置预设后，端点以只读方式展示且不可自由编辑；带区域/套餐变体的预设可切换预设内固定变体，切换后 `config.yaml` 中对应条目的 `base-url` 同步更新。
4. 添加具备 OpenAI 兼容端点的预设（如 `deepseek`、`zhipu`、`kimi-code`）后，`config.yaml` 的 `openai-compatibility` 中写入 `name: "akproxy-preset:<id>"`、预设固定 `base-url`、`api-key-entries` 与自动填充的 `models`（每项 `alias` 等于 `name`）；添加 `anthropic` 后，`config.yaml` 的 `claude-api-key` 中写入对应条目且在应用自管的 `presets.json` 归属索引中记录该条目所在分区与所辖 key。
5. `command-code` 添加后，`config.yaml` 的 `openai-compatibility` 写入 `name: "akproxy-preset:command-code"`、`base-url: https://api.commandcode.ai/provider/v1` 与 93 个 chat 线模型，`claude-api-key` 写入同一把 key、`base-url: https://api.commandcode.ai/provider` 与 12 个仅 /messages 的模型；同一模型名不重复出现在两个分区。
6. `command-code` 的模型清单按 `supported_endpoints` 过滤：只有 `supported_endpoints` 仅含 `/messages` 的模型进入 `claude-api-key`，其余进入 `openai-compatibility`；在线刷新把 `supported_endpoints` 一并保存，刷新后按同一规则重新分流。
7. 同一厂商添加多把 key 时，仅展示一张厂商卡片，卡片内可查看（默认遮挡）、复制、新增和删除单把 key；多把 key 共享端点与模型清单；不允许写入空 key 或重复 key。
8. 模型清单在首次添加时自动由内置快照或静态列表填充；点击在线刷新可使用当前厂商 key 更新模型列表，失败时保留原列表并 toast 提示；支持手动增删模型 ID，阻止把 `openai-compatibility` 厂商删至零模型。
9. 归属隔离：预先在 `config.yaml` 中手写无前缀的 `openai-compatibility` 条目和手写 `claude-api-key` 条目；在「API key」页对任意预设（含 `anthropic`）执行添加、编辑、刷新、删除操作后，手写条目及其注释与附加字段保持原样，且手写条目不出现在本页卡片列表中。
10. 服务运行期间在本页增删改预设后，变更通过热重载生效，导航栏控制按钮不变为「重启」。
11. 在仅有本页预设 API key（无浏览器登录账号）时，首页识别为已有上游凭据；删除全部上游凭据后，首页恢复无凭据引导状态。
12. 「OpenAI 兼容」条目：填 `http://192.168.1.10:3000/v1/` + key + 手填模型后保存，`config.yaml` 的 `openai-compatibility` 写入 `name: "akproxy-preset:openai-compatible"`、`base-url: "http://192.168.1.10:3000/v1"`、该 key 与该模型；改填另一个地址并「保存端点」后同一条目的 `base-url` 跟着变，不会退回任何内置地址。端点为空、缺 scheme、内嵌凭据或带查询参数时提交被拦下且文件不变。
13. 「OpenAI 兼容」的在线拉取请求发往用户填写的端点（`<base-url>/models`）并带该 key；拉取失败时仍可用手填模型完成添加，卡片里的「刷新模型」用已存端点更新模型清单。
