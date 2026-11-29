# OpenAI 兼容预设：唯一由用户填写端点的预设

状态：已接受

## 背景

「API key」页的 34 项预设把端点写死在 `internal/presets/presets.go` 里，页面只展示、不允许编辑。用户手里的中转、自建网关（new-api、one-api、LiteLLM、局域网里的推理服务）没有内置条目，只能手改 `config.yaml`。

配置层本身不缺这个能力：`openai-compatibility` 的 `base-url` 是任意值，缺它才被丢弃（`internal/config/config_normalization.go` 的 `SanitizeOpenAICompatibility`）。缺的是应用层：`ApplyPresetCard` 每次写入都用注册表变体的 `BaseURL`，卡片上的 `baseURL` 只用于回显，所以手改的地址会在下一次保存时被改回预设值。

## 决定

- 注册表新增一项 `openai-compatible`（分区 `openai-compatibility`，按量分组），用 `Preset.UserURL` 标记，变体的 `BaseURL` 为空。
- 显示名不进注册表：这一项不是厂商品牌，其余 34 项都是英文厂商名。注册表只存英文名 `OpenAI Compatible`，界面层用 `presetNameSource` 按预设 ID 换成当前语言的翻译源串（中文「OpenAI 兼容」、英文「OpenAI Compatible」），其余 34 项原样显示注册表名称。这样注册表里不出现任何语言的界面文案，切换界面语言也不需要改注册表或重启。
- 端点来源收在一处：`Preset.Endpoint(variant, typed)` 对内置预设返回变体地址、对 `UserURL` 预设返回 `NormalizeBaseURL(typed)`。`ApplyPresetCard`、`ProbePresetModels` 都经这个函数取地址，不再各自判断。
- 校验在库代码里（`internal/presets/endpoint.go`）：只收 http/https、必须有主机名、拒绝 URL 内嵌凭据、拒绝查询参数与片段，写入前去尾斜杠。
- `http`、`127.0.0.1`、本机名和内网地址都允许：本机网关是常规用法，不设 https-only。
- 卡片保存沿用同一条 `akproxy-preset:openai-compatible` 条目，地址写回 `base-url`；读回时 `VariantID` 为空，因为这项预设没有变体可选。
- 删除路径跳过校验：最后一把 key 被删掉时照常移除条目，坏地址不会让卡片卡死。
- 模型清单没有内置来源，走已有规则：先拉 `<base-url>/models`，失败则要求手填；保存后仍可用「刷新模型」用已存端点更新。
- 只支持 OpenAI 兼容一条协议。产品定位是把订阅账号接到只认 OpenAI 接口的工具上，Anthropic Messages 侧的自定义端点不在这一项里。

## 备选

- 让每个预设卡片的端点都可编辑。注册表的固定端点随之失去意义，预设地址一改就和内置模型目录、线路表脱节，也会让归属隔离依赖用户没改过的地址。
- 在注册表之外单独做一张「自定义卡片」。需要另一套列表、读回、归属与删除逻辑，与现有 `PresetCard` 流程重复。
- 把浏览器登录账号的 `attributes.base_url` 也做成可填。SDK 支持，但对订阅账号几乎没有用途，且要改账号文件格式，超出本特性范围。
- 只允许 https。会挡掉最常见的 `http://127.0.0.1:11434/v1` 一类本机网关。

## 后果

- 用户填的地址就是 key 被发往的地址。校验只保证格式，不判断对端是谁；这是用户自己的选择，界面不回显明文 key。
- 这 35 项之外的地址无法在这里维护：手写在 `config.yaml` 的其它 `openai-compatibility` 条目仍不展示、不改动。
- 一个地址一张卡片：同一中转的第二个端点需要另建，因为归属索引按预设 ID 而不是按地址区分。
- 注册表数量断言（Go 测试里的 35 项、21 订阅 / 14 按量）随这一项变化。

## 验证

- `internal/presets/endpoint_test.go`：地址归一化表、拒绝表、`Preset.Endpoint` 只对 `UserURL` 预设取用户输入、注册表里只有一项要求用户填写端点。
- `internal/desktop/preset_endpoint_test.go`：写盘后 `config.yaml` 的 `base-url` 是归一化后的用户地址、改地址写回同一条件、非法地址不写文件、探测与刷新都发往已存地址、删除不受坏地址阻挡。
- 回退验证：把 `Preset.Endpoint` 改回无条件返回变体地址、或把 `NormalizeBaseURL` 改成直接 trim，以上用例转红。
