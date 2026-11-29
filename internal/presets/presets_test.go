package presets

import (
	"strings"
	"testing"
)

func TestRegistryHasEveryPresetInItsDeclaredPartitions(t *testing.T) {
	all := All()
	if len(all) != 35 {
		t.Fatalf("registry has %d presets, want 35", len(all))
	}
	subscriptions, metered := 0, 0
	seen := map[string]struct{}{}
	claude := make([]string, 0)
	for _, preset := range all {
		if _, ok := seen[preset.ID]; ok {
			t.Fatalf("duplicate preset id %q", preset.ID)
		}
		seen[preset.ID] = struct{}{}
		if strings.TrimSpace(preset.Name) == "" {
			t.Fatalf("preset %q has no display name", preset.ID)
		}
		switch preset.Group {
		case GroupSubscription:
			subscriptions++
		case GroupMetered:
			metered++
		default:
			t.Fatalf("preset %q has an unknown group %q", preset.ID, preset.Group)
		}
		if len(preset.Variants) == 0 {
			t.Fatalf("preset %q has no endpoint", preset.ID)
		}
		for _, variant := range preset.Variants {
			if preset.UserURL {
				// The user types this preset's endpoint; nothing is fixed here.
				if variant.BaseURL != "" {
					t.Fatalf("preset %q takes its endpoint from the user but fixes %q", preset.ID, variant.BaseURL)
				}
				continue
			}
			if !strings.HasPrefix(variant.BaseURL, "https://") {
				t.Fatalf("preset %q variant %q endpoint %q is not https", preset.ID, variant.ID, variant.BaseURL)
			}
		}
		if preset.Partition == PartitionClaude {
			claude = append(claude, preset.ID)
		} else if preset.Partition != PartitionOpenAI {
			t.Fatalf("preset %q has an unknown partition %q", preset.ID, preset.Partition)
		}
	}
	if subscriptions != 21 || metered != 14 {
		t.Fatalf("groups are %d subscription and %d metered, want 21 and 14", subscriptions, metered)
	}
	if len(claude) != 1 || claude[0] != "anthropic" {
		t.Fatalf("presets whose primary partition is native are %v, want [anthropic]", claude)
	}
	for _, preset := range all {
		partitions := preset.Partitions()
		if len(partitions) != 1+len(preset.ExtraRoutes) {
			t.Fatalf("preset %q lists %d partitions", preset.ID, len(partitions))
		}
		for _, route := range preset.ExtraRoutes {
			if route.Partition == preset.Partition {
				t.Fatalf("preset %q declares partition %q twice", preset.ID, route.Partition)
			}
			if !strings.HasPrefix(route.BaseURL, "https://") {
				t.Fatalf("preset %q route %q endpoint %q is not https", preset.ID, route.Partition, route.BaseURL)
			}
			if len(route.Lines) == 0 {
				t.Fatalf("preset %q route %q serves no line", preset.ID, route.Partition)
			}
		}
	}
}

func TestEveryPresetIDThePRDListsIsRegistered(t *testing.T) {
	want := []string{
		"kimi-code", "kimi-code-cn", "qwen-token-plan", "bailian-token-plan", "alibaba-token-plan",
		"qwencloud-token-plan", "zhipu", "zai", "minimax", "minimax-cn", "stepfun", "stepfun-cn",
		"xiaomi", "baidu-qianfan", "tencent-cloud", "huaweicloud", "volcengine", "longcat",
		"opencode-go", "clinepass", "command-code", "anthropic", "openai", "google", "deepseek", "xai",
		"moonshot", "moonshot-cn", "qwen", "qwen-cn", "mistral", "groq", "ollama-cloud", "nous",
		"openai-compatible",
	}
	if len(want) != 35 {
		t.Fatalf("the test list itself holds %d ids, want 35", len(want))
	}
	got := map[string]struct{}{}
	for _, id := range IDs() {
		got[id] = struct{}{}
	}
	for _, id := range want {
		if _, ok := got[id]; !ok {
			t.Fatalf("preset %q is missing from the registry", id)
		}
	}
}

func TestVariantLookupByIDAndURL(t *testing.T) {
	zhipu, ok := Lookup("zhipu")
	if !ok {
		t.Fatal("zhipu is missing")
	}
	coding, ok := zhipu.Variant("coding")
	if !ok {
		t.Fatal("zhipu has no coding variant")
	}
	if coding.BaseURL != "https://open.bigmodel.cn/api/coding/paas/v4" {
		t.Fatalf("coding endpoint is %q", coding.BaseURL)
	}
	if _, ok := zhipu.Variant("nope"); ok {
		t.Fatal("an unknown variant id was accepted")
	}
	fallback, ok := zhipu.Variant("")
	if !ok || fallback.ID != "api" {
		t.Fatalf("empty variant id should pick the default, got %+v", fallback)
	}
	byURL, ok := zhipu.VariantForURL("https://open.bigmodel.cn/api/coding/paas/v4")
	if !ok || byURL.ID != "coding" {
		t.Fatalf("variant by URL = %+v, %v", byURL, ok)
	}
}

func TestCatalogSnapshotDecodes(t *testing.T) {
	byKey, err := loadCatalog()
	if err != nil {
		t.Fatalf("embedded snapshot does not decode: %v", err)
	}
	if len(byKey) == 0 {
		t.Fatal("embedded snapshot holds no provider")
	}
	if ids := byKey["deepseek"]; len(ids) == 0 {
		t.Fatal("embedded snapshot has no deepseek models")
	}
	for key, ids := range byKey {
		if len(ids) == 0 {
			t.Fatalf("provider %q decoded to an empty list", key)
		}
	}
}

func TestEveryDeclaredCatalogKeyResolves(t *testing.T) {
	byKey, err := loadCatalog()
	if err != nil {
		t.Fatalf("embedded snapshot does not decode: %v", err)
	}
	for _, preset := range All() {
		for _, variant := range preset.Variants {
			for _, key := range catalogList(variant.Catalog) {
				if len(byKey[key]) == 0 {
					t.Fatalf("preset %s variant %q names catalog %q with no snapshot entry", preset.ID, variant.ID, key)
				}
			}
		}
	}
	if len(CatalogKeys()) == 0 {
		t.Fatal("no catalog keys are declared")
	}
}

func TestInitialModelsPrefersTheStaticListAndAppliesOnly(t *testing.T) {
	clinepass, _ := Lookup("clinepass")
	models, err := InitialModels(clinepass, "")
	if err != nil {
		t.Fatalf("clinepass models: %v", err)
	}
	if len(models) != 12 {
		t.Fatalf("clinepass starts with %d models, want 12", len(models))
	}
	for _, model := range models {
		if !strings.HasPrefix(model, "cline-pass/") {
			t.Fatalf("model %q escaped the Only prefix", model)
		}
	}
	if models[0] != "cline-pass/deepseek-v4-pro" && models[0] != "cline-pass/deepseek-v4.1-flash" {
		t.Fatalf("static list is not sorted: %v", models)
	}
}

func TestInitialModelsFallsBackToTheSnapshotAndOrder(t *testing.T) {
	stepfun, _ := Lookup("stepfun")
	plan, err := InitialModels(stepfun, "plan")
	if err != nil {
		t.Fatalf("stepfun plan models: %v", err)
	}
	if len(plan) == 0 {
		t.Fatal("stepfun plan has no models")
	}
	api, err := InitialModels(stepfun, "api")
	if err != nil {
		t.Fatalf("stepfun api models: %v", err)
	}
	if len(api) == 0 {
		t.Fatal("stepfun api has no models")
	}
	if _, ok := stepfun.Variant("nope"); ok {
		t.Fatal("an unknown variant id was accepted")
	}
	if _, err := InitialModels(stepfun, "nope"); err == nil {
		t.Fatal("an unknown variant id should fail model resolution")
	}
}

func TestInitialModelsWithoutCatalogFails(t *testing.T) {
	nous, _ := Lookup("nous")
	if _, err := InitialModels(nous, ""); err == nil {
		t.Fatal("nous has no built-in list, so resolution must fail")
	}
}

func TestFilterOnlyTrimsDeduplicatesAndSorts(t *testing.T) {
	got := FilterOnly([]string{" b ", "a", "b", "", "c"}, "")
	want := []string{"a", "b", "c"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("FilterOnly = %v, want %v", got, want)
	}
	got = FilterOnly([]string{"keep-a", "drop-b", "keep-c"}, "keep-")
	if strings.Join(got, ",") != "keep-a,keep-c" {
		t.Fatalf("FilterOnly with a prefix = %v", got)
	}
}

func TestCommandCodeServesTwoBasesAndSplitsByItsModelLines(t *testing.T) {
	preset, ok := Lookup("command-code")
	if !ok {
		t.Fatal("command-code is missing from the registry")
	}
	if preset.Partition != PartitionOpenAI {
		t.Fatalf("primary partition = %q, want openai-compatibility", preset.Partition)
	}
	if got := preset.DefaultVariant().BaseURL; got != "https://api.commandcode.ai/provider/v1" {
		t.Fatalf("chat base = %q", got)
	}
	route, ok := preset.ExtraRoute(PartitionClaude)
	if !ok {
		t.Fatal("command-code has no claude-api-key route")
	}
	if route.BaseURL != "https://api.commandcode.ai/provider" {
		t.Fatalf("messages base = %q, want the parent base without /v1", route.BaseURL)
	}
	if len(route.Lines) != 1 || route.Lines[0] != LineMessages {
		t.Fatalf("route lines = %v, want [/messages]", route.Lines)
	}
	if preset.ModelLinesSource == "" {
		t.Fatal("command-code declares no model list source")
	}

	table := ModelLines("command-code")
	if len(table) != 105 {
		t.Fatalf("built-in line table holds %d models, want 105", len(table))
	}
	if got := len(ModelIDs("command-code")); got != 105 {
		t.Fatalf("ModelIDs = %d ids, want 105", got)
	}
	models, err := InitialModels(preset, "")
	if err != nil {
		t.Fatalf("initial models: %v", err)
	}
	if len(models) != 105 {
		t.Fatalf("command-code starts with %d models, want 105", len(models))
	}

	native, primary := SplitByLines(models, table, route.Lines)
	if len(native) != 12 {
		t.Fatalf("%d models go to claude-api-key, want the 12 served on /messages alone", len(native))
	}
	if len(primary) != 93 {
		t.Fatalf("%d models go to openai-compatibility, want 93", len(primary))
	}
	for _, model := range native {
		if got := table[model]; len(got) != 1 || got[0] != LineMessages {
			t.Fatalf("model %q on /messages alone has lines %v", model, got)
		}
	}
	// Every model the primary route keeps is on a line that route serves, and
	// no model is written to both partitions.
	seen := map[string]struct{}{}
	for _, model := range native {
		seen[model] = struct{}{}
	}
	for _, model := range primary {
		if _, ok := seen[model]; ok {
			t.Fatalf("model %q would be written into both partitions", model)
		}
		if ServedBy(table, model, route.Lines) {
			t.Fatalf("model %q belongs to the messages route but stayed on the primary one", model)
		}
	}
}

func TestServedByNeedsEveryDeclaredLineAndRefusesAnUnknownModel(t *testing.T) {
	table := map[string][]Line{
		"messages-only":      {LineMessages},
		"chat-and-responses": {LineChat, LineResponses},
		"all-three":          {LineChat, LineResponses, LineMessages},
	}
	if !ServedBy(table, "messages-only", []Line{LineMessages}) {
		t.Fatal("a messages-only model must serve /messages")
	}
	for _, model := range []string{"chat-and-responses", "all-three", "unknown"} {
		if ServedBy(table, model, []Line{LineMessages}) {
			t.Fatalf("model %q must not be written to /messages alone", model)
		}
	}
	if !ServedBy(table, "all-three", []Line{LineChat, LineResponses, LineMessages}) {
		t.Fatal("a model on three lines must serve a route of three lines")
	}
}
