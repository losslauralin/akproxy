# API key 预设上游的存储分区与归属隔离

状态：已接受

## 背景与约束

产品需求 `docs/prd/api-key-presets.md` 引入 34 项 API key 预设上游，并提出四项刚性约束：

1. **单一配置事实来源**：延续 `docs/adr/config-file-source-of-truth.md`，上游凭据与路由配置必须写入 `config.yaml`，以便内嵌 CLIProxyAPI v8 SDK 消费与热重载。
2. **一厂商一分区（多线路厂商除外）**：每家预设只写一个最匹配分区，避免同一把 key 被重复写入多个分区导致路由冲突或重复计费。
   唯一的例外是同一厂商在不同 base URL 上服务不同线路的预设：`command-code` 的 chat/responses 在 `https://api.commandcode.ai/provider/v1`、Anthropic Messages 在 `https://api.commandcode.ai/provider`，一个分区表达不了两条 base URL，所以它必须写两个分区。例外不破坏约束，因为两个分区的模型集合按 `supported_endpoints` 分开且互不重叠，同一个模型名不会出现在两处，也就没有重复路由或重复计费。
3. **同厂商多把 key 共享配置**：一厂商一张卡片，多把 key 共享固定端点与模型清单，交由设置页路由策略（`round-robin`、`weighted-round-robin`、`fill-first`）调度。
4. **严格归属隔离（硬不变量）**：本页绝不展示、修改或删除用户手写在 `config.yaml` 中的 `openai-compatibility` 或原生 key 条目。

来自 CLIProxyAPI v8 SDK（`sdk/config`）与现有代码的结构约束：

- `OpenAICompatibility`（YAML 键 `openai-compatibility`）具备 `name`、`base-url`、`api-key-entries`（数组）和必填 `models`（数组）字段。
- `ClaudeKey`（YAML 键 `claude-api-key`）等原生分区条目是按单把 key 平铺的数组元素，具备 `api-key`、`base-url`、`models` 字段，但**没有 `name` 或自定义元信息字段**；且 `config.LoadConfig` 会丢弃未知 YAML 字段，不能往 `config.yaml` 塞私有标记。
- 应用已有独立偏好与状态文件 `app.json`（位于 `Paths.Root`，见 `docs/adr/update-prefs.md`），不参与 `config.yaml` 解析。

## 决定

### 1. 分区映射规则

每家预设在静态注册表中声明唯一目标分区：

- **具备 OpenAI 兼容端点的 32 项预设**：统一写入 `config.yaml` 的 `openai-compatibility` 分区。每家已添加厂商对应一条 `OpenAICompatibility` 记录：
  - `name` 固定为 `akproxy-preset:<preset-id>`（例如 `akproxy-preset:deepseek`、`akproxy-preset:zhipu`、`akproxy-preset:kimi-code`）。
  - `base-url` 为当前所选预设（或其区域/套餐变体）的只读固定端点。
  - `api-key-entries` 保存该厂商卡片内的全部 key；写入时按 `api-key` 字符串保留已有条目上的未暴露附加字段（如 `proxy-url`）。
  - `models` 保存该厂商的模型列表，写入时每项 `alias` 默认等于 `name`。
- **同时服务两条线路的预设（当前仅 `command-code`）**：写入两个分区。`openai-compatibility` 的 `name` 仍是 `akproxy-preset:command-code`，`base-url` 是 chat 线基准端点；`claude-api-key` 的每把 key 一条记录，`base-url` 是 messages 线基准端点（父路径，不带 `/v1`）。哪一侧拿到哪些模型由预设的线路表决定：只有线路集合仅为 `/messages` 的模型进 `claude-api-key`，其余（含同时支持 chat 与 /messages 的模型）进 `openai-compatibility`，两侧集合互不重叠。若卡片里的模型没有一个落在 messages 线，则不写 `claude-api-key` 条目（并清掉索引归属），避免出现零模型的无效条目。
- **无 OpenAI 兼容端点的原生预设（当前仅 `anthropic`）**：写入对应原生分区 `claude-api-key`。该厂商卡片内的每把 key 对应一条 `ClaudeKey` 记录，共享相同的预设 `base-url` 与 `models`（按 `api-key` 匹配已有条目以保留未暴露附加字段如 `priority`、`weight`、`headers`、`proxy-url`）。

### 2. 双轨归属隔离机制

为保证绝不误改或误删用户手写条目，按分区结构采用两套互补的归属标记：

- **`openai-compatibility` 分区：固定名称前缀**
  - 仅 `strings.HasPrefix(item.Name, "akproxy-preset:")` 且后缀属于已知预设 ID（当前 35 项，含 `openai-compatible`）的条目视为本页归属条目。
  - 读取本页卡片时只过滤上述条目；写回 `config.yaml` 时保留所有非该前缀的 `openai-compatibility` 条目（包括用户手写项及历史 `kimi` / `kimi-ai` 条目）及其原相对顺序与注释。
  - 若某预设存在区域/套餐变体，切换变体仍更新同一 `akproxy-preset:<id>` 条目的 `base-url`，不改变条目 `name`。
- **原生分区（如 `claude-api-key`）：`presets.json` 归属索引**
  - 归属索引单独存放在应用配置目录的 `presets.json`（位于 `Paths.Root`，与 `config.yaml`、`app.json` 同目录，权限 0600），按预设 ID 记录三件事：`partition`（这把 key 落在哪个原生分区）、`variantId`（已选的区域/套餐变体，可为空）、`apiKeys`（本页管理的 `api-key` 集合）。`partition` 字段即分区的反查依据。
  - 同一文件的 `modelLines` 段记录每个预设最近一次刷新得到的模型线路表（模型 ID → 它被服务在哪些线路）。它不属于归属，但同样是本应用自有的运行期状态：`config.yaml` 没有字段能表达"某个模型属于哪条线路"，而写入分流必须知道这一点。它先于 `presets.json` 的归属记录独立保存，因此即使某个预设的 messages 侧模型被删空、归属记录消失，刷新过的线路表也不会丢。
  - 读取本页原生预设卡片时，仅从 `config.yaml` 的对应原生分区中提取存在于归属索引内的条目。
  - 写入或删除本页原生预设时，仅替换或移除归属索引内的条目；`config.yaml` 中不在索引内的原生条目全部原样保留。
  - 若用户在外部手工编辑 `config.yaml` 删掉了索引中某把 key，下次读取/写入时自动清理索引中的悬空项；若用户向原生分区追加了手写 key，由于不在索引中，本页既不展示也不触碰。
  - 若用户在「API key」页尝试添加一把已存在于 `config.yaml` 同分区但属于用户手写（不在索引中）的相同 `api-key`，拒绝接管并提示该密钥已在配置中手动存在，避免静默抢占归属。

### 3. 写入一致性与校验

- 所有 `config.yaml` 写入复用 `Runtime.edit` 互斥锁，执行 `loadConfig` → 局部修改 → `atLeastOneClientKey` 与 `auth-dir` 不变量检查 → `SaveConfigPreserveComments` 保留注释写回。
- 涉及原生分区归属索引的变更，采用**先写 `config.yaml`、成功后更新 `presets.json`**的顺序，并在同一把编辑锁内完成：
  - 若 `config.yaml` 写入失败，不改 `presets.json`，外部状态无变化。
  - 若 `config.yaml` 写入成功但 `presets.json` 写入失败，向前端返回错误提示；由于手写隔离策略对未知条目采取保守不删原则，最坏结果仅是该新条目暂时不被本页接管，不会造成任何数据丢失或误删用户配置。
- 删除厂商或更新 key 列表时，若某 `openai-compatibility` 条目 key 数为 0，则直接从 `openai-compatibility` 中移除该预设条目；不允许写入无 key 或无模型的 `openai-compatibility` 条目。

## 备选方案

- **把 Anthropic 也强行塞进 `openai-compatibility`**：Anthropic 官方仅提供原生 Messages 协议，不提供标准 OpenAI Chat Completions 端点，无法在 `openai-compatibility` 下正常工作；放弃。
- **在 `config.yaml` 条目中加自定义字段（如 `x-managed-by: akproxy`）**：CLIProxyAPI 的 `config.LoadConfig` 反序列化到强类型结构体时会丢弃未知字段，`SaveConfigPreserveComments` 也无法持久维护自定义元字段；放弃。
- **把归属索引并入 `app.json`**：`app.json` 是 `AppPrefs`，由关于页的 `SaveUpdatePrefs` 从前端 payload 整份回写（`updates-scheduler.go` 的 `Save` → `WriteAppPrefs`），前端没有携带的字段会被零值覆盖；`AppPrefs` 还需保持可比较结构（现有测试用 `==` 与默认值比较），加 map 或 slice 字段两者都会破坏。归属索引会随一次偏好保存被清空，放弃。
- **以 `app.json` 或 SQLite 作为上游 key 事实来源，每次整份生成 `config.yaml`**：违背 `config-file-source-of-truth.md`，会破坏用户手写配置与注释，并引入双份事实来源同步问题；放弃。
- **把 `command-code` 拆成两个预设（如 `command-code` 与 `command-code-messages`）**：用户会在页面上看到同一家厂商的两张卡片、两处 key 输入，而实际上是一把 key 服务两条线；而且两卡片之间无法保证模型集合不重叠。放弃。
- **只把 `command-code` 写进 `openai-compatibility`，Anthropic 原生请求靠协议转换走 chat 线**：12 个只服务 `/messages` 的模型会整体不可用，105 个模型里丢掉 12 个，用户还要在别处手工配置才能用它们。放弃。
- **不做归属隔离，直接接管整个 `openai-compatibility` 和 `claude-api-key` 分区**：会破坏已有用户手写配置，直接违反产品硬不变量；放弃。

## 权衡与后果

- **优点**：`config.yaml` 保持对 CLIProxyAPI SDK 100% 兼容，注释与手写字段完好无损；热重载无需额外适配；双轨归属在无 `name` 字段的原生分区上也做到了零侵入隔离。
- **代价与限制**：
  - `openai-compatibility` 中本页条目的 `name` 带 `akproxy-preset:` 前缀，用户在直接查看 `config.yaml` 时会看到该前缀；界面展示时映射为预设友好名称。
  - 如果 `presets.json` 被手动删除或损坏，原由本页创建的原生分区条目（如 `claude-api-key`）会退化为「未索引的手写条目」：它们仍在 `config.yaml` 中继续为代理服务工作，但不会出现在「API key」页列表中。这是有意选择的保守安全边界（宁可不认领，绝不误删）。
  - 同一预设的原生分区 key 若被用户手动改写内容，将脱离索引不再被本页管理。

## 边界与验证

- `go test ./internal/desktop/` 须覆盖：
  - 32 项 `openai-compatibility` 预设写入 `akproxy-preset:<id>` 前缀条目与多 key 合并、去重及空模型拦截。
  - `anthropic` 写入 `claude-api-key` 并在 `presets.json` 维护归属索引，索引里 `partition` 记为 `claude-api-key`。
  - 归属隔离不变量：混合存在用户手写 `openai-compatibility` 条目（含普通名称、`kimi`/`kimi-ai`）、手写 `claude-api-key` 条目及注释/附加字段时，对本页预设执行增、改、切变体、删操作后，手写条目与注释完全不变。
  - `presets.json` 缺失或损坏时，不阻断启动且不误删 `config.yaml` 中的原生 key 条目。
  - `command-code` 一次写入同时落到 `openai-compatibility` 与 `claude-api-key`，两侧模型集合按线路表互不重叠；刷新保存 `supported_endpoints` 后按同一规则重新分流；messages 侧模型删空后不留零模型的 `claude-api-key` 条目，也不留悬空归属记录。
  - 尝试添加与手写原生 key 相同的密钥时拒绝接管并报错。
  - 写入后仅触发配置热重载，不改变已绑定监听状态。
