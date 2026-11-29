# API key 预设上游的内置模型快照与在线刷新策略

状态：已接受

## 背景与约束

CLIProxyAPI v8 的 `openai-compatibility` 分区要求每个上游条目必须声明非空的 `models` 列表才能完成路由注册；同时，34 项预设上游覆盖三类差异明显的厂商：

1. **标准公开目录厂商**（如 OpenAI、Anthropic、Google、DeepSeek、xAI、Mistral、Groq、Moonshot、Qwen、Zhipu、MiniMax、StepFun、Xiaomi、LongCat、Ollama Cloud、OpenCode Go 等）：模型清单收录在 `models.dev` 公共目录，且普遍提供 `/models` 在线查询接口。
2. **自有多线路厂商**（当前仅 Command Code）：模型清单来自它自己的 `GET https://api.commandcode.ai/provider/v1/models`（免凭证、200、105 个模型），不在 models.dev 目录里；每个模型带 `supported_endpoints`，说明它服务 `/chat/completions`、`/responses`、`/messages` 中的哪几条，而写 config.yaml 时必须按这个信息分流。
3. **订阅/套餐专属或无 `/models` 接口厂商**：部分套餐（如 Alibaba / Qwen / Bailian Token Plan、ClinePass、Tencent Cloud、Huawei Cloud MaaS）拥有独立的静态模型列表或前缀过滤规则（如 ClinePass 仅暴露 `cline-pass/` 前缀模型）；另有部分套餐（如 Baidu Qianfan 套餐、Volcengine Ark 套餐）服务端不提供 `/models` 列表接口；个别厂商（如 Nous Portal）不在 `models.dev` 目录中，需要依赖在线 `/models` 或手动录入。

应用需要做到：离线可立即使用、首次添加零摩擦自动填表、厂商发新模型时能一键在线刷新，且任何时候允许手动兜底增删模型 ID。

## 决定

### 1. 构建时内置 `models.dev` 压缩快照（`go:generate` + `go:embed`）

沿用 `yetone/magpie` 的做法：

- 仓库提供 `go:generate` 生成脚本，从 `models.dev` 的 `api.json` 拉取数据，按 33 项预设（及其区域/套餐变体）实际引用到的 `Catalog` 键裁剪为最小聊天模型清单（剔除无关厂商、非聊天/仅嵌入/重排/音视频生成模型及冗余元数据），以 gzip 压缩后提交至仓库。
- 快照落在 `internal/presets/catalog.json.gz`，由 `go generate ./internal/presets` 重新生成（生成器在 `internal/presets/gen/catalog`）；生成时只保留 34 项预设（及变体）引用到的 `Catalog` 键与其中的聊天模型，其余厂商、非聊天模型与元数据全部剔除。
- 同一命令还会跑第二个生成器 `internal/presets/gen/endpoints`，产出 `internal/presets/endpoints.json.gz`：对每个声明了 `ModelLinesSource` 的预设（当前仅 `command-code`），请求它自己的模型列表，保留模型 ID 与其中的 `supported_endpoints`（只留 `/chat/completions`、`/responses`、`/messages` 三条已知线路）。运行时同样用 `go:embed` 打入二进制，进程内解压缓存，因此首次添加 `command-code` 不需要联网，也不需要预先知道它有哪几类线路组合。
- 运行时通过 `go:embed` 将两个压缩快照打入二进制，在进程内解压缓存，无需访问外部网络即可按预设的 `Catalog` 键（支持按逗号分隔的多键回退顺序，如 `zhipuai-coding-plan, zhipuai`）解析模型 ID 列表。
- 发布或日常维护时由维护者显式执行 `go generate` 刷新内置快照；常规 `go build` / `wails3 task build` 与测试不依赖外网。

### 2. 初始模型填充优先级

首次添加预设厂商，或在卡片内切换区域/套餐变体时，按以下确定优先级生成初始模型清单：

1. **预设/变体静态模型清单**：若当前预设或所选变体在注册表中显式定义了静态聊天模型列表（`Models`），优先使用该列表，并应用预设的 `Only` 前缀过滤（如有）。
2. **内置 `models.dev` 快照**：若无静态清单且声明了 `Catalog` 键，则按声明顺序从内置压缩快照中读取第一个非空聊天模型列表。
2a. **预设自己的线路表**：既无静态清单也无 `Catalog` 键、但存在 `ModelLinesSource` 生成的线路表时（`command-code`），初始清单就是该表里的全部模型 ID。
3. **无内置目录兜底**（如 `nous`）：添加时先使用用户提交的 API key 请求一次在线 `/models`；若在线拉取成功，则以拉取结果作为初始清单落盘；若失败，返回明确错误提示，引导用户在表单中手动输入至少一个模型 ID 后再提交。

切换区域/套餐变体时，若新变体对应不同的端点或模型目录，默认按新变体的优先级重新填充模型清单（保留界面提示，用户随后仍可刷新或手动增删）。

### 3. 一键在线刷新与协议适配

卡片内「刷新模型」使用该厂商卡片当前已保存的有效 API key（多把 key 时依次取首把非空 key；若鉴权失败可按需回退下一把 key）发起在线拉取：

- **OpenAI 兼容预设（32 项）**：请求 `GET <base-url>/models`，携带 `Authorization: Bearer <api-key>`，解析标准 `{ "data": [{ "id": "..." }] }` 响应。
- **Anthropic 原生预设（`anthropic`）**：请求 `GET <base-url>/v1/models`，携带 `x-api-key: <api-key>` 与 `anthropic-version: 2023-06-01`，解析 `{ "data": [{ "id": "..." }] }` 响应。
- **过滤与规范化**：对返回结果去除首尾空白、去重并排序；若预设声明 `Only` 前缀（如 `clinepass` 的 `cline-pass/`），仅保留匹配该前缀的模型 ID。
- **线路表随刷新更新**：响应里带 `supported_endpoints` 时，一并解析成"模型 ID → 线路集合"，写入 `presets.json` 的 `modelLines`，并与内置线路表合并（刷新的覆盖内置的）。写入 `config.yaml` 时的分流规则据此决定：只有线路集合仅为 `/messages` 的模型进 `claude-api-key`，其余进 `openai-compatibility`。线路表里没有的模型（用户手工新增的 ID）默认只进主分区，绝不进 `/messages`，因为无法确认那条线服务它。
- **刷新失败不动线路表**：与模型列表一样，刷新失败时磁盘上的模型列表与线路表都保持刷新前的状态。
- **无列表接口标记（`NoList`）**：对已知无 `/models` 接口的预设或变体（如 Baidu Qianfan 套餐变体、Volcengine Ark 套餐变体），在元数据中标记不支持在线拉取，前端禁用刷新或明确提示使用内置列表与手动增删，不向必然 404 的地址发无效请求。
- **网络边界**：复用 `config.yaml` 中配置的全局出站代理（`proxy-url`），设置合理的请求超时（如 15 秒）与响应体大小上限（如 4 MiB），禁止将完整 API key 写入错误文案或日志。

### 4. 回退策略与手动模型编辑

- **刷新失败不破坏现有配置**：在线刷新遇到网络超时、HTTP 非 200、JSON 解析失败或返回空列表时，通过 toast 提示失败原因，磁盘与界面均保留刷新前的模型列表不变。
- **手动增删与别名规则**：用户随时可在厂商卡片内手动添加或删除单个模型 ID（自动去首尾空白与去重）。为保持表单简洁，不提供别名映射输入，写入 `config.yaml` 时每条模型记录统一设置 `alias = name`。
- **非空底线**：对于 `openai-compatibility` 预设，禁止将模型列表删至零项，防止写入 CLIProxyAPI 无法路由的无效条目。

## 备选方案

- **运行时每次联网拉取 `models.dev/api.json`**：依赖外网与第三方站点可用性，离线环境或受限网络下无法开箱即用，且增加启动/页面打开延迟；放弃。
- **全部 34 家厂商模型纯手工硬编码在 Go 代码里**：维护成本极高，模型列表很快过时，且失去 `models.dev` 社区持续更新的红利；放弃。
- **不提供内置快照，全部靠首次在线拉取或用户手填**：对于无 `/models` 接口的套餐（Baidu Qianfan / Volcengine Ark）或首次填写时网络波动的场景体验极差；放弃。
- **同时提供模型 `alias` 映射表单**：显著增加卡片复杂度，与本页「选厂商、填 key 即可用」的定位冲突；若用户确需高级别名映射，仍可在 `config.yaml` 中手写独立条目。放弃。

## 权衡与后果

- **优点**：首次添加绝大多数预设零网络依赖、零手填成本；裁剪压缩后的快照体积小（数十 KB 级），对二进制体积与冷启动影响可忽略；在线刷新与手动编辑构成完整兜底，即使内置快照滞后于厂商新模型也能即时应对。
- **代价与限制**：
  - 内置快照随应用发版更新，两次发版之间的新模型需依赖用户点击在线刷新或手动添加。
  - 部分厂商 `/models` 返回的列表可能包含少量非聊天模型（如 embedding 或 TTS），用户可通过手动删除微调，不在客户端做脆弱的模型名正则猜测。

## 边界与验证

- `go test ./internal/desktop/` 须覆盖：
  - 内置压缩快照成功解码，且声明了 `Catalog` 的预设均可解析出预期模型列表（声明 `Models` 的项目优先返回静态列表）。第 35 项 `openai-compatible` 不声明 `Catalog`，也不进快照：它的模型清单来自用户手填或在线拉取。
  - `command-code` 的内置线路表解码出 105 个模型，其中 12 个仅服务 `/messages`、93 个服务 chat；分流后两侧模型集合互不重叠。
  - 带 `supported_endpoints` 的刷新响应被完整保存并按线路重新分流；线路表里没有的模型只进主分区。
  - OpenAI 兼容与 Anthropic 原生两种在线刷新协议的模拟上游测试（含 `Authorization` / `x-api-key` 请求头、`Only` 前缀过滤、空结果与 HTTP 错误回退保留原列表）。
  - 标记 `NoList` 的预设/变体拒绝无效在线拉取并返回明确提示。
  - 手动增删模型 ID 的去重、空白校验、`alias == name` 落盘规则及 `openai-compatibility` 零模型拦截。
  - 离线环境下构建与测试全部通过，不访问真实外网。
