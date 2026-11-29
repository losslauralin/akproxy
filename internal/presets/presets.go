// Package presets holds the API key presets: their fixed endpoints, the
// models.dev catalog keys behind them, and the model lists they start with.
//
// A preset carries a fixed endpoint. A preset with more than one variant (a
// plan beside pay as you go, a region beside another) picks its endpoint from
// that closed list alone. The single exception is openai-compatible, whose
// variants hold no URL at all: the user types the address and the stored card
// carries it.
package presets

import "strings"

// Group sorts presets in the picker.
type Group string

const (
	// GroupSubscription is a vendor's subscription or member plan.
	GroupSubscription Group = "subscription"
	// GroupMetered is a vendor billed by usage.
	GroupMetered Group = "metered"
)

// Partition is the config.yaml section a preset's keys are written to.
type Partition string

const (
	// PartitionOpenAI is openai-compatibility: an OpenAI-compatible endpoint.
	PartitionOpenAI Partition = "openai-compatibility"
	// PartitionClaude is claude-api-key: Anthropic's native Messages API.
	PartitionClaude Partition = "claude-api-key"
)

// Variant is one fixed endpoint of a preset. A preset without several
// endpoints has exactly one variant, with an empty ID.
type Variant struct {
	// ID names the variant in stored state; empty on a single-endpoint preset.
	ID string
	// Name is the variant's own label, empty on a single-endpoint preset.
	Name string
	// BaseURL is the endpoint written to config.yaml.
	BaseURL string
	// Catalog is the models.dev provider id to read models from, or several
	// in fallback order separated by commas.
	Catalog string
	// Models is the preset's own chat model list. It wins over Catalog.
	Models []string
	// Only keeps the model ids carrying this prefix and drops the rest.
	Only string
	// NoList marks a variant that serves no /models endpoint, so its Models
	// are the whole list and an online refresh is refused.
	NoList bool
}

// Route is a second partition a preset writes beside its primary one, on a
// base URL of its own. A vendor whose relay serves Anthropic's Messages API on
// another base than chat completions needs one: config.yaml routes by model
// name, and each partition carries its own base URL.
type Route struct {
	// Partition is the config.yaml section the route writes into.
	Partition Partition
	// BaseURL is the endpoint that section gets for this preset.
	BaseURL string
	// Lines are the wire endpoints the route serves. A model joins the route
	// only when every line it declares is one of these.
	Lines []Line
}

// Preset is one vendor the API key page can add.
type Preset struct {
	ID        string
	Name      string
	Group     Group
	Partition Partition
	// Variants is never empty; the first one is the default.
	Variants []Variant
	// ExtraRoutes are the further partitions this preset writes on their own
	// base URLs, keyed by partition. Empty for every single-partition preset.
	ExtraRoutes []Route
	// ModelLinesSource is the URL of the vendor's own model list when its
	// models are not in models.dev, so that the per-model line table for
	// ExtraRoutes can be generated from it. Empty when the preset has none.
	ModelLinesSource string
	// UserURL marks the one preset whose endpoint the user types. Its variants
	// carry no BaseURL, so the endpoint comes from the stored card instead.
	UserURL bool
}

// ExtraRoute returns the preset's route into this partition.
func (p Preset) ExtraRoute(partition Partition) (Route, bool) {
	for _, route := range p.ExtraRoutes {
		if route.Partition == partition {
			return route, true
		}
	}
	return Route{}, false
}

// Partitions lists every config.yaml section the preset writes, primary first.
func (p Preset) Partitions() []Partition {
	out := make([]Partition, 0, 1+len(p.ExtraRoutes))
	out = append(out, p.Partition)
	for _, route := range p.ExtraRoutes {
		out = append(out, route.Partition)
	}
	return out
}

// Endpoint returns the base URL a card writes: the address the user typed on a
// UserURL preset, the variant's fixed endpoint on every other preset.
func (p Preset) Endpoint(variant Variant, typed string) (string, error) {
	if !p.UserURL {
		return variant.BaseURL, nil
	}
	return NormalizeBaseURL(typed)
}

// DefaultVariant is the endpoint a preset starts on.
func (p Preset) DefaultVariant() Variant { return p.Variants[0] }

// Variant returns the variant with this ID, the default when id is empty.
func (p Preset) Variant(id string) (Variant, bool) {
	if id == "" {
		return p.DefaultVariant(), true
	}
	for _, variant := range p.Variants {
		if variant.ID == id {
			return variant, true
		}
	}
	return Variant{}, false
}

// VariantForURL returns the variant that serves this endpoint.
func (p Preset) VariantForURL(baseURL string) (Variant, bool) {
	baseURL = strings.TrimSpace(baseURL)
	for _, variant := range p.Variants {
		if strings.TrimSpace(variant.BaseURL) == baseURL {
			return variant, true
		}
	}
	return Variant{}, false
}

// CatalogKeys lists every models.dev provider id any preset refers to, in
// registry order and without repeats. The go:generate snapshot keeps these
// and nothing else.
func CatalogKeys() []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, 64)
	for _, preset := range All() {
		for _, variant := range preset.Variants {
			for _, key := range catalogList(variant.Catalog) {
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}
				out = append(out, key)
			}
		}
	}
	return out
}

// catalogList splits a variant's comma-separated fallback order.
func catalogList(catalog string) []string {
	parts := strings.Split(catalog, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// Lookup returns the preset with this ID.
func Lookup(id string) (Preset, bool) {
	for _, preset := range All() {
		if preset.ID == id {
			return preset, true
		}
	}
	return Preset{}, false
}

// IDs lists the preset ids in registry order.
func IDs() []string {
	all := All()
	out := make([]string, 0, len(all))
	for _, preset := range all {
		out = append(out, preset.ID)
	}
	return out
}

// alibabaPlanModels is the text model list the four Alibaba Token Plans serve.
var alibabaPlanModels = []string{
	"auto", "qwen4-max", "qwen4-max-preview", "qwen3.8-max", "qwen3.8-flash", "qwen3.7-max",
	"qwen3.7-plus", "qwen3.6-flash", "deepseek-v4.1-flash", "deepseek-v4.1-flash-1017",
	"deepseek-v4-pro", "deepseek-v4-pro-0813", "deepseek-v4-flash-0731", "glm-5.3", "glm-5.2",
}

// arkPlanModels is the text model list Volcengine Ark's two plans serve.
var arkPlanModels = []string{
	"ark-code-latest", "doubao-seed-evolving", "doubao-seed-2.1-pro", "doubao-seed-2.1-lite",
	"doubao-seed-2.0-mini", "minimax-m3", "glm-5.3", "glm-5.3-flash", "deepseek-v4.1-flash",
	"deepseek-v4.1-flash-economy", "deepseek-v4-flash", "deepseek-v4-pro", "kimi-k2.8-preview",
	"kimi-k3", "kimi-k3.1-pro",
}

var baiduQianfanModels = []string{
	"qianfan-code-latest", "deepseek-v4.1-flash", "deepseek-v4-pro", "deepseek-v4-pro-0813",
	"deepseek-v4-flash", "deepseek-v4-flash-0731", "deepseek-v3.2", "glm-5.3", "glm-5.3-flash",
	"glm-5.2", "glm-5.1", "glm-5",
}

var tencentPlanModels = []string{
	"tc-code-latest", "auto", "hy4", "hy4-flash", "hy3", "glm-5.4", "glm-5.3", "glm-5.3-flash",
	"glm-5.3-flashx", "glm-5.2", "kimi-k3.1-pro", "kimi-k3.1-pro-highspeed", "kimi-k3",
	"kimi-k2.7-code", "kimi-k2.7-code-highspeed", "kimi-k2.6", "deepseek-v4.1-flash-1017",
	"deepseek-v4.1-flash", "deepseek-v4-pro", "deepseek-v4-pro-0813", "deepseek-v4-pro-202606",
	"minimax-m3.1-flash", "minimax-m3", "mimo-v2.6-pro", "mimo-v2.6-flash",
}

var tencentEnterpriseModels = []string{
	"auto", "hy4", "hy4-flash", "glm-5.3", "glm-5.3-flash", "glm-5.3-flashx", "glm-5.2",
	"kimi-k3.1-pro", "kimi-k3.1-pro-highspeed", "kimi-k3", "kimi-k2.7-code",
	"kimi-k2.7-code-highspeed", "deepseek-v4.1-flash-1017", "deepseek-v4.1-flash",
	"deepseek-v4-pro", "deepseek-v4-pro-0813", "deepseek-v4-pro-202606", "minimax-m3.1-flash",
	"minimax-m3", "mimo-v2.6-pro", "mimo-v2.6-flash",
}

var huaweiModels = []string{
	"glm-5.3", "glm-5.1", "kimi-k2.6", "deepseek-v4.1-flash", "deepseek-v4-flash",
}

var clinePassModels = []string{
	"cline-pass/glm-5.3", "cline-pass/glm-5.3-flash", "cline-pass/kimi-k3",
	"cline-pass/deepseek-v4-pro", "cline-pass/deepseek-v4.1-flash", "cline-pass/mimo-v2.5",
	"cline-pass/mimo-v2.5-pro", "cline-pass/minimax-m3", "cline-pass/muse-spark-1.3-contributor",
	"cline-pass/qwen3.8-max", "cline-pass/qwen3.7-max", "cline-pass/qwen3.7-plus",
}

// fixed builds a preset with one endpoint.
func fixed(id, name string, group Group, baseURL string, rest Variant) Preset {
	rest.ID = ""
	rest.Name = ""
	rest.BaseURL = baseURL
	return Preset{ID: id, Name: name, Group: group, Partition: PartitionOpenAI, Variants: []Variant{rest}}
}

// all is the registry, in picker order: subscription and plan presets first,
// then the vendors billed by usage.
var all = []Preset{
	// Subscription and plan presets.
	fixed("kimi-code", "Kimi Code", GroupSubscription, "https://api.kimi.ai/coding/v1",
		Variant{Catalog: "kimi-code-plan-global"}),
	fixed("kimi-code-cn", "Kimi Code (China)", GroupSubscription, "https://api.kimi.com/coding/v1",
		Variant{Catalog: "kimi-code-plan-cn"}),
	fixed("qwen-token-plan", "Qwen Token Plan", GroupSubscription, "https://token-plan.maas.qianwenaiapi.com/compatible-mode/v1",
		Variant{Models: alibabaPlanModels}),
	fixed("bailian-token-plan", "Bailian Token Plan", GroupSubscription, "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1",
		Variant{Models: alibabaPlanModels}),
	fixed("alibaba-token-plan", "Alibaba Cloud Token Plan", GroupSubscription, "https://token-plan.ap-southeast-1.maas.aliyuncs.com/compatible-mode/v1",
		Variant{Models: alibabaPlanModels}),
	fixed("qwencloud-token-plan", "Qwen Cloud Token Plan", GroupSubscription, "https://token-plan.maas.qwencloudapi.com/compatible-mode/v1",
		Variant{Models: alibabaPlanModels}),
	{ID: "zhipu", Name: "Zhipu GLM", Group: GroupSubscription, Partition: PartitionOpenAI, Variants: []Variant{
		{ID: "api", Name: "Pay as you go", BaseURL: "https://open.bigmodel.cn/api/paas/v4", Catalog: "zhipuai"},
		{ID: "coding", Name: "Coding Plan", BaseURL: "https://open.bigmodel.cn/api/coding/paas/v4", Catalog: "zhipuai-coding-plan, zhipuai"},
	}},
	{ID: "zai", Name: "Z.ai", Group: GroupSubscription, Partition: PartitionOpenAI, Variants: []Variant{
		{ID: "api", Name: "Pay as you go", BaseURL: "https://api.z.ai/api/paas/v4", Catalog: "zhipuai"},
		{ID: "coding", Name: "Coding Plan", BaseURL: "https://api.z.ai/api/coding/paas/v4", Catalog: "zai-coding-plan, zhipuai"},
	}},
	fixed("minimax", "MiniMax", GroupSubscription, "https://api.minimax.io/v1",
		Variant{Catalog: "minimax"}),
	fixed("minimax-cn", "MiniMax (China)", GroupSubscription, "https://api.minimaxi.com/v1",
		Variant{Catalog: "minimax"}),
	{ID: "stepfun", Name: "StepFun", Group: GroupSubscription, Partition: PartitionOpenAI, Variants: []Variant{
		{ID: "plan", Name: "Step Plan", BaseURL: "https://api.stepfun.ai/step_plan/v1", Catalog: "stepfun-ai-step-plan, stepfun-ai"},
		{ID: "api", Name: "Pay as you go", BaseURL: "https://api.stepfun.ai/v1", Catalog: "stepfun-ai"},
	}},
	{ID: "stepfun-cn", Name: "StepFun (China)", Group: GroupSubscription, Partition: PartitionOpenAI, Variants: []Variant{
		{ID: "plan", Name: "Step Plan", BaseURL: "https://api.stepfun.com/step_plan/v1", Catalog: "stepfun-step-plan, stepfun"},
		{ID: "api", Name: "Pay as you go", BaseURL: "https://api.stepfun.com/v1", Catalog: "stepfun"},
	}},
	{ID: "xiaomi", Name: "Xiaomi MiMo", Group: GroupSubscription, Partition: PartitionOpenAI, Variants: []Variant{
		{ID: "plan-cn", Name: "Plan China", BaseURL: "https://token-plan-cn.xiaomimimo.com/v1", Catalog: "xiaomi-token-plan-cn, xiaomi"},
		{ID: "plan-sgp", Name: "Plan Singapore", BaseURL: "https://token-plan-sgp.xiaomimimo.com/v1", Catalog: "xiaomi-token-plan-sgp, xiaomi"},
		{ID: "plan-ams", Name: "Plan Europe", BaseURL: "https://token-plan-ams.xiaomimimo.com/v1", Catalog: "xiaomi-token-plan-ams, xiaomi"},
		{ID: "api", Name: "Pay as you go", BaseURL: "https://api.xiaomimimo.com/v1", Catalog: "xiaomi"},
	}},
	{ID: "baidu-qianfan", Name: "Baidu Qianfan", Group: GroupSubscription, Partition: PartitionOpenAI, Variants: []Variant{
		{ID: "personal", Name: "Token Plan Personal", BaseURL: "https://qianfan.baidubce.com/v2/tokenplan/personal", Models: baiduQianfanModels, NoList: true},
		{ID: "team", Name: "Token Plan Enterprise", BaseURL: "https://qianfan.baidubce.com/v2/tokenplan/team", Models: baiduQianfanModels, NoList: true},
		{ID: "api", Name: "Pay as you go", BaseURL: "https://qianfan.baidubce.com/v2", Models: baiduQianfanModels},
	}},
	{ID: "tencent-cloud", Name: "Tencent Cloud", Group: GroupSubscription, Partition: PartitionOpenAI, Variants: []Variant{
		{ID: "plan", Name: "Plan China", BaseURL: "https://tokenhub.tencentmaas.com/plan/v3", Models: tencentPlanModels, NoList: true},
		{ID: "cn", Name: "Pay as you go China", BaseURL: "https://tokenhub.tencentmaas.com/v1", Catalog: "tencent-tokenhub"},
		{ID: "intl", Name: "Pay as you go Global", BaseURL: "https://tokenhub-intl.tencentmaas.com/v1", Catalog: "tencent-tokenhub"},
		{ID: "enterprise-intl", Name: "Enterprise plan Global", BaseURL: "https://tokenhub-intl.tencentmaas.com/plan/v3", Models: tencentEnterpriseModels, NoList: true},
	}},
	{ID: "huaweicloud", Name: "Huawei Cloud MaaS", Group: GroupSubscription, Partition: PartitionOpenAI, Variants: []Variant{
		{ID: "plan", Name: "Token Plan", BaseURL: "https://api.modelarts-maas.com/plan/v2", Models: huaweiModels},
		{ID: "api", Name: "Pay as you go", BaseURL: "https://api.modelarts-maas.com/openai/v1", Models: huaweiModels},
	}},
	{ID: "volcengine", Name: "Volcengine Ark", Group: GroupSubscription, Partition: PartitionOpenAI, Variants: []Variant{
		{ID: "coding", Name: "Coding Plan", BaseURL: "https://ark.cn-beijing.volces.com/api/coding/v3", Models: arkPlanModels, NoList: true},
		{ID: "agent", Name: "Agent Plan", BaseURL: "https://ark.cn-beijing.volces.com/api/plan/v3", Models: arkPlanModels, NoList: true},
		{ID: "api", Name: "Pay as you go", BaseURL: "https://ark.cn-beijing.volces.com/api/v3"},
	}},
	fixed("longcat", "LongCat", GroupSubscription, "https://api.longcat.chat/openai/v1",
		Variant{Catalog: "longcat"}),
	fixed("opencode-go", "OpenCode Go", GroupSubscription, "https://opencode.ai/inference/go/openai/v1",
		Variant{Catalog: "opencode-go"}),
	fixed("clinepass", "ClinePass", GroupSubscription, "https://api.cline.bot/api/v1",
		Variant{Only: "cline-pass/", Models: clinePassModels}),
	// Command Code's Provider API serves chat completions and Responses on one
	// base and Anthropic's Messages API on the parent base, without /v1. Its
	// Claude models are served on /messages alone and the rest on chat and
	// Responses, so the model list itself decides which partition a model goes
	// to; the two model sets do not overlap, so no model is routed twice.
	{
		ID:               "command-code",
		Name:             "Command Code",
		Group:            GroupSubscription,
		Partition:        PartitionOpenAI,
		Variants:         []Variant{{BaseURL: "https://api.commandcode.ai/provider/v1"}},
		ExtraRoutes:      []Route{{Partition: PartitionClaude, BaseURL: "https://api.commandcode.ai/provider", Lines: []Line{LineMessages}}},
		ModelLinesSource: "https://api.commandcode.ai/provider/v1/models",
	},

	// Vendors billed by usage.
	//
	// openai-compatible is the one preset with no endpoint of its own: a relay,
	// a self-hosted gateway, or any other service that speaks OpenAI's API on a
	// base URL the user types. Its single variant is empty on purpose. The name
	// is not a vendor brand, so the renderer localizes it by preset id instead
	// of showing this string: "OpenAI 兼容" in Chinese, "OpenAI Compatible" in
	// English.
	{ID: "openai-compatible", Name: "OpenAI Compatible", Group: GroupMetered, Partition: PartitionOpenAI,
		UserURL: true, Variants: []Variant{{}}},
	{ID: "anthropic", Name: "Anthropic", Group: GroupMetered, Partition: PartitionClaude, Variants: []Variant{
		{BaseURL: "https://api.anthropic.com", Catalog: "anthropic"},
	}},
	fixed("openai", "OpenAI", GroupMetered, "https://api.openai.com/v1",
		Variant{Catalog: "openai"}),
	fixed("google", "Google Gemini", GroupMetered, "https://generativelanguage.googleapis.com/v1beta/openai",
		Variant{Catalog: "google"}),
	fixed("deepseek", "DeepSeek", GroupMetered, "https://api.deepseek.com/v1",
		Variant{Catalog: "deepseek"}),
	fixed("xai", "xAI", GroupMetered, "https://api.x.ai/v1",
		Variant{Catalog: "xai"}),
	fixed("moonshot", "Kimi", GroupMetered, "https://api.moonshot.ai/v1",
		Variant{Catalog: "moonshotai"}),
	fixed("moonshot-cn", "Kimi (China)", GroupMetered, "https://api.moonshot.cn/v1",
		Variant{Catalog: "moonshotai"}),
	fixed("qwen", "Qwen", GroupMetered, "https://dashscope-intl.aliyuncs.com/compatible-mode/v1",
		Variant{Catalog: "alibaba"}),
	fixed("qwen-cn", "Qwen (China)", GroupMetered, "https://dashscope.aliyuncs.com/compatible-mode/v1",
		Variant{Catalog: "alibaba"}),
	fixed("mistral", "Mistral", GroupMetered, "https://api.mistral.ai/v1",
		Variant{Catalog: "mistral"}),
	fixed("groq", "Groq", GroupMetered, "https://api.groq.com/openai/v1",
		Variant{Catalog: "groq"}),
	fixed("ollama-cloud", "Ollama Cloud", GroupMetered, "https://ollama.com/v1",
		Variant{Catalog: "ollama-cloud"}),
	fixed("nous", "Nous Portal", GroupMetered, "https://inference-api.nousresearch.com/v1", Variant{}),
}

// All returns the registry in picker order.
func All() []Preset { return all }
