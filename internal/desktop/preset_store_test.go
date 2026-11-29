package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"akproxy/internal/presets"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/config"
)

// handWrittenRelay is a user's own openai-compatibility entry, with a comment,
// an extra per-key field and a non-preset name.
const handWrittenRelay = `# 我自己的中转，不要动
  - name: "my-relay"
    base-url: "https://relay.example.com/v1"
    api-key-entries:
      - api-key: "sk-relay-1"
        proxy-url: "socks5://127.0.0.1:1080"
    models:
      - name: "gpt-4o"
        alias: "gpt-4o"`

// handWrittenLegacy is the kimi-ai entry the Kimi page does not own either.
const handWrittenLegacy = `  - name: "kimi-ai"
    base-url: "https://api.moonshot.ai/v1"
    api-key-entries:
      - api-key: "sk-kimi-legacy"
    models:
      - name: "kimi-k2"
        alias: "kimi-k2"`

// handWrittenClaude is a user's own native claude-api-key entry.
const handWrittenClaude = `  - api-key: "sk-ant-handwritten"
    base-url: "https://api.anthropic.com"
    models:
      - name: "claude-sonnet-4"
        alias: "claude-sonnet-4"`

// newPresetRuntime prepares a runtime over a temp config.yaml holding the
// hand-written entries above.
func newPresetRuntime(t *testing.T) (*Runtime, Paths) {
	t.Helper()
	root := t.TempDir()
	paths := Paths{Root: root, Config: filepath.Join(root, "config.yaml"), Auth: filepath.Join(root, "auths")}
	if err := os.MkdirAll(paths.Auth, 0o700); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`# akproxy 自己的配置。账号目录由应用固定，不要改到别处。
host: "127.0.0.1"
port: 8317
auth-dir: %q
api-keys:
  - "sk-client"
debug: false
routing:
  strategy: "round-robin"
openai-compatibility:
%s
%s
claude-api-key:
%s
`, paths.Auth, handWrittenRelay, handWrittenLegacy, handWrittenClaude)
	if err := os.WriteFile(paths.Config, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime := &Runtime{paths: paths, emit: func(string, any) {}}
	return runtime, paths
}

// readFile is a test helper for the written config.yaml.
func readFile(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestPresetCardsIgnoreHandWrittenEntries(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	cards, err := runtime.PresetCards()
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 0 {
		t.Fatalf("cards = %+v, want none: every entry in the fixture is hand-written", cards)
	}
	if _, err := os.Stat(presetIndexPath(paths.Root)); !os.IsNotExist(err) {
		t.Fatalf("presets.json exists without any managed preset: %v", err)
	}
}

func TestSavePresetLeavesHandWrittenEntriesVerbatim(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	before := readFile(t, paths.Config)

	models, err := runtime.PresetModels("deepseek", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.SavePreset(PresetCard{PresetID: "deepseek", APIKeys: []string{"sk-deepseek-1"}, Models: models}); err != nil {
		t.Fatalf("save deepseek: %v", err)
	}

	after := readFile(t, paths.Config)
	for name, block := range map[string]string{
		"my-relay": handWrittenRelay,
		"kimi-ai":  handWrittenLegacy,
		"claude":   handWrittenClaude,
	} {
		if !strings.Contains(after, block) {
			t.Fatalf("the hand-written %s entry changed after a preset write:\n%s", name, after)
		}
	}
	for _, needle := range []string{"proxy-url: \"socks5://127.0.0.1:1080\"", "api-key: \"sk-ant-handwritten\""} {
		if strings.Count(after, needle) != strings.Count(before, needle) {
			t.Fatalf("%q did not survive the write", needle)
		}
	}
	if !strings.Contains(after, "name: akproxy-preset:deepseek") && !strings.Contains(after, `name: "akproxy-preset:deepseek"`) {
		t.Fatalf("the preset entry is missing:\n%s", after)
	}
	cards, err := runtime.PresetCards()
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 1 || cards[0].PresetID != "deepseek" {
		t.Fatalf("cards = %+v, want only deepseek", cards)
	}
	if strings.TrimSpace(cards[0].BaseURL) != "https://api.deepseek.com/v1" {
		t.Fatalf("base url = %q", cards[0].BaseURL)
	}
	if len(cards[0].APIKeys) != 1 || cards[0].APIKeys[0] != "sk-deepseek-1" {
		t.Fatalf("keys = %v", cards[0].APIKeys)
	}
	if len(cards[0].Models) == 0 {
		t.Fatal("deepseek got no models")
	}
}

func TestTwoKeysForOneVendorShareOneEntry(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	models, err := runtime.PresetModels("zhipu", "coding")
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.SavePreset(PresetCard{PresetID: "zhipu", VariantID: "coding", APIKeys: []string{"sk-zhipu-1"}, Models: models}); err != nil {
		t.Fatal(err)
	}
	first, err := runtime.PresetCards()
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 {
		t.Fatalf("cards = %+v", first)
	}
	card := first[0]
	card.APIKeys = append(card.APIKeys, "sk-zhipu-2")
	if err := runtime.SavePreset(card); err != nil {
		t.Fatalf("add a second key: %v", err)
	}

	cards, err := runtime.PresetCards()
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 1 {
		t.Fatalf("a second key made %d cards, want 1", len(cards))
	}
	if len(cards[0].APIKeys) != 2 {
		t.Fatalf("keys = %v, want two", cards[0].APIKeys)
	}
	if cards[0].VariantID != "coding" {
		t.Fatalf("variant = %q, want coding", cards[0].VariantID)
	}
	after := readFile(t, paths.Config)
	if strings.Count(after, "akproxy-preset:zhipu") != 1 {
		t.Fatalf("zhipu was written more than once:\n%s", after)
	}
	if strings.Count(after, "sk-zhipu-") != 2 {
		t.Fatalf("both keys should be in config.yaml:\n%s", after)
	}

	duplicate := cards[0]
	duplicate.APIKeys = append(duplicate.APIKeys, "sk-zhipu-1")
	if err := runtime.SavePreset(duplicate); err == nil {
		t.Fatal("a duplicate key was accepted")
	}

	other := PresetCard{PresetID: "deepseek", APIKeys: []string{"sk-deepseek-1"}, Models: models}
	if err := runtime.SavePreset(other); err != nil {
		t.Fatalf("save deepseek: %v", err)
	}
	cards, err = runtime.PresetCards()
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 2 {
		t.Fatalf("cards = %+v, want zhipu and deepseek", cards)
	}
}

func TestAnthropicWritesNativeKeysAndAnAttributionIndex(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	models, err := runtime.PresetModels("anthropic", "")
	if err != nil {
		t.Fatal(err)
	}
	card := PresetCard{PresetID: "anthropic", APIKeys: []string{"sk-ant-page-1"}, Models: models}
	if err := runtime.SavePreset(card); err != nil {
		t.Fatalf("save anthropic: %v", err)
	}
	card.APIKeys = append(card.APIKeys, "sk-ant-page-2")
	if err := runtime.SavePreset(card); err != nil {
		t.Fatalf("add the second anthropic key: %v", err)
	}

	after := readFile(t, paths.Config)
	if !strings.Contains(after, handWrittenClaude) {
		t.Fatalf("the hand-written claude entry changed:\n%s", after)
	}
	for _, key := range []string{"sk-ant-page-1", "sk-ant-page-2"} {
		if !strings.Contains(after, key) {
			t.Fatalf("key %q is missing from claude-api-key:\n%s", key, after)
		}
	}

	index := ReadPresetIndex(paths.Root)
	entry, ok := index.Presets["anthropic"]
	if !ok {
		t.Fatal("presets.json has no anthropic entry")
	}
	if entry.Partition != presets.PartitionClaude {
		t.Fatalf("partition = %q, want claude-api-key", entry.Partition)
	}
	if len(entry.APIKeys) != 2 {
		t.Fatalf("indexed keys = %v", entry.APIKeys)
	}
	raw := readFile(t, presetIndexPath(paths.Root))
	if !strings.Contains(raw, `"partition": "claude-api-key"`) {
		t.Fatalf("presets.json does not name the partition:\n%s", raw)
	}
	var decoded PresetIndex
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		t.Fatalf("presets.json is not readable JSON: %v", err)
	}
	if decoded.Presets["anthropic"].Partition != presets.PartitionClaude {
		t.Fatalf("decoded index = %+v", decoded)
	}

	cards, err := runtime.PresetCards()
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 1 || cards[0].PresetID != "anthropic" || len(cards[0].APIKeys) != 2 {
		t.Fatalf("cards = %+v, want one anthropic card with two keys", cards)
	}

	if err := runtime.DeletePreset("anthropic"); err != nil {
		t.Fatalf("delete anthropic: %v", err)
	}
	after = readFile(t, paths.Config)
	if strings.Contains(after, "sk-ant-page-1") || strings.Contains(after, "sk-ant-page-2") {
		t.Fatalf("deleting the preset left its keys:\n%s", after)
	}
	if !strings.Contains(after, handWrittenClaude) {
		t.Fatalf("deleting the preset removed the hand-written claude entry:\n%s", after)
	}
	if _, ok := ReadPresetIndex(paths.Root).Presets["anthropic"]; ok {
		t.Fatal("the attribution index still lists a deleted preset")
	}
}

func TestNativePresetRefusesAHandWrittenKey(t *testing.T) {
	runtime, _ := newPresetRuntime(t)
	models, err := runtime.PresetModels("anthropic", "")
	if err != nil {
		t.Fatal(err)
	}
	err = runtime.SavePreset(PresetCard{PresetID: "anthropic", APIKeys: []string{"sk-ant-handwritten"}, Models: models})
	if err == nil {
		t.Fatal("taking over a hand-written key must fail")
	}
	if !strings.Contains(err.Error(), "手动") {
		t.Fatalf("error = %v, want one saying the key exists by hand", err)
	}
}

func TestPresetEntryVanishesWithItsLastKeyAndEmptyModelsAreRefused(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	models, err := runtime.PresetModels("groq", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.SavePreset(PresetCard{PresetID: "groq", APIKeys: []string{"sk-groq"}, Models: models}); err != nil {
		t.Fatal(err)
	}
	if err := runtime.SavePreset(PresetCard{PresetID: "groq", APIKeys: []string{"sk-groq"}, Models: nil}); err == nil {
		t.Fatal("an openai-compatibility preset with no models was accepted")
	}
	if err := runtime.DeletePreset("groq"); err != nil {
		t.Fatalf("delete groq: %v", err)
	}
	after := readFile(t, paths.Config)
	if strings.Contains(after, "akproxy-preset:groq") {
		t.Fatalf("the deleted entry is still in config.yaml:\n%s", after)
	}
	for _, block := range []string{handWrittenRelay, handWrittenLegacy, handWrittenClaude} {
		if !strings.Contains(after, block) {
			t.Fatalf("deleting a preset changed a hand-written entry:\n%s", after)
		}
	}
}

// roundTripFunc answers every request without touching the network.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

// response builds a canned http response.
func response(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
}

func TestEveryPresetWritesIntoItsOwnPartition(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	for _, preset := range presets.All() {
		models, err := runtime.PresetModels(preset.ID, preset.DefaultVariant().ID)
		if errors.Is(err, presets.ErrNoModels) {
			// nous serves no catalog: the page asks the vendor or the user.
			models = []string{"nous-model"}
		} else if err != nil {
			t.Fatalf("preset %s: %v", preset.ID, err)
		}
		card := PresetCard{PresetID: preset.ID, VariantID: preset.DefaultVariant().ID, APIKeys: []string{"sk-" + preset.ID}, Models: models}
		if preset.UserURL {
			// The one preset with no fixed endpoint needs one typed in.
			card.BaseURL = "https://relay.example.com/v1"
		}
		if err := runtime.SavePreset(card); err != nil {
			t.Fatalf("preset %s: %v", preset.ID, err)
		}
	}
	cards, err := runtime.PresetCards()
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 35 {
		t.Fatalf("cards = %d, want 35", len(cards))
	}
	after := readFile(t, paths.Config)
	for name, block := range map[string]string{"my-relay": handWrittenRelay, "kimi-ai": handWrittenLegacy, "claude": handWrittenClaude} {
		if !strings.Contains(after, block) {
			t.Fatalf("writing all 35 presets changed the hand-written %s entry", name)
		}
	}
	if got := strings.Count(after, "name: akproxy-preset:") + strings.Count(after, `name: "akproxy-preset:`); got != 34 {
		t.Fatalf("config.yaml holds %d prefixed openai-compatibility entries, want 34", got)
	}
	native := ReadPresetIndex(paths.Root).Presets["anthropic"]
	if native.Partition != presets.PartitionClaude || len(native.APIKeys) != 1 {
		t.Fatalf("anthropic index entry = %+v", native)
	}
}

func TestSetPresetVariantMovesTheEndpointAndRefillsModels(t *testing.T) {
	runtime, _ := newPresetRuntime(t)
	models, err := runtime.PresetModels("zhipu", "api")
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.SavePreset(PresetCard{PresetID: "zhipu", VariantID: "api", APIKeys: []string{"sk-zhipu-1"}, Models: models}); err != nil {
		t.Fatal(err)
	}
	card, err := runtime.SetPresetVariant("zhipu", "coding")
	if err != nil {
		t.Fatalf("switch variant: %v", err)
	}
	if card.BaseURL != "https://open.bigmodel.cn/api/coding/paas/v4" {
		t.Fatalf("base url = %q", card.BaseURL)
	}
	if len(card.Models) == len(models) {
		t.Fatalf("coding plan should refill a different list, still %d models", len(models))
	}
	cards, err := runtime.PresetCards()
	if err != nil {
		t.Fatal(err)
	}
	if cards[0].VariantID != "coding" {
		t.Fatalf("stored variant = %q", cards[0].VariantID)
	}
	if _, err := runtime.SetPresetVariant("zhipu", "nope"); err == nil {
		t.Fatal("an unknown variant id was accepted")
	}
}

func TestRefreshKeepsTheSavedModelsWhenItFails(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	models, err := runtime.PresetModels("mistral", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.SavePreset(PresetCard{PresetID: "mistral", APIKeys: []string{"sk-mistral"}, Models: models}); err != nil {
		t.Fatal(err)
	}
	before := readFile(t, paths.Config)

	runtime.presetClient = presets.Client{HTTP: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return response(http.StatusInternalServerError, "boom"), nil
	})}
	if _, err := runtime.RefreshPresetModels("mistral"); err == nil {
		t.Fatal("a 500 answer must fail the refresh")
	}
	after := readFile(t, paths.Config)
	if after != before {
		t.Fatalf("a failed refresh changed config.yaml:\n%s", after)
	}
	cards, err := runtime.PresetCards()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(cards[0].Models, ",") != strings.Join(models, ",") {
		t.Fatalf("models changed after a failed refresh: %v", cards[0].Models)
	}
}

func TestRefreshWritesTheFetchedModels(t *testing.T) {
	runtime, _ := newPresetRuntime(t)
	models, err := runtime.PresetModels("ollama-cloud", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.SavePreset(PresetCard{PresetID: "ollama-cloud", APIKeys: []string{"sk-ollama"}, Models: models}); err != nil {
		t.Fatal(err)
	}
	var gotAuth, gotPath string
	runtime.presetClient = presets.Client{HTTP: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		gotAuth = request.Header.Get("Authorization")
		gotPath = request.URL.Path
		return response(http.StatusOK, `{"data":[{"id":"glm-5.3"},{"id":"kimi-k3"}]}`), nil
	})}
	got, err := runtime.RefreshPresetModels("ollama-cloud")
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if gotPath != "/v1/models" {
		t.Fatalf("requested %q", gotPath)
	}
	if gotAuth != "Bearer sk-ollama" {
		t.Fatalf("Authorization = %q", gotAuth)
	}
	if strings.Join(got, ",") != "glm-5.3,kimi-k3" {
		t.Fatalf("models = %v", got)
	}
	cards, err := runtime.PresetCards()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(cards[0].Models, ",") != "glm-5.3,kimi-k3" {
		t.Fatalf("saved models = %v", cards[0].Models)
	}
}

func TestDanglingIndexEntryStopsBeingOwnedAndIsCleanedUp(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	models, err := runtime.PresetModels("anthropic", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.SavePreset(PresetCard{PresetID: "anthropic", APIKeys: []string{"sk-ant-gone"}, Models: models}); err != nil {
		t.Fatal(err)
	}
	// The user deletes that key in an editor.
	body := readFile(t, paths.Config)
	body = strings.Replace(body, "sk-ant-gone", "sk-ant-somebody-else", 1)
	if err := os.WriteFile(paths.Config, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cards, err := runtime.PresetCards()
	if err != nil {
		t.Fatal(err)
	}
	for _, card := range cards {
		if card.PresetID == "anthropic" {
			t.Fatalf("a dangling index entry still lists the preset: %+v", card)
		}
	}
	cfg, err := loadConfig(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	index := ReadPresetIndex(paths.Root)
	if err := ApplyPresetCard(cfg, &index, PresetCard{PresetID: "anthropic", APIKeys: []string{"sk-ant-new"}, Models: models}); err != nil {
		t.Fatalf("write after the edit: %v", err)
	}
	if got := index.Presets["anthropic"].APIKeys; len(got) != 1 || got[0] != "sk-ant-new" {
		t.Fatalf("index keys = %v, want only the new key", got)
	}
}

func TestPresetIndexSurvivesADamagedFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, presetIndexFileName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	index := ReadPresetIndex(root)
	if len(index.Presets) != 0 {
		t.Fatalf("a damaged index produced %+v", index)
	}
	cfg, err := loadConfig(filepath.Join(root, "missing.yaml"))
	if err == nil {
		t.Fatal("a missing config.yaml should fail to load")
	}
	if cfg != nil {
		t.Fatalf("cfg = %+v", cfg)
	}
	if err := WritePresetIndex(root, newPresetIndex()); err != nil {
		t.Fatalf("rewriting the index: %v", err)
	}
	if _, err := os.Stat(presetIndexPath(root)); err != nil {
		t.Fatalf("presets.json was not written: %v", err)
	}
}

func TestPresetCatalogListsEveryPresetWithItsEndpoints(t *testing.T) {
	catalog := presetCatalog()
	if len(catalog) != 35 {
		t.Fatalf("catalog holds %d presets, want 35", len(catalog))
	}
	for _, info := range catalog {
		if len(info.Variants) == 0 {
			t.Fatalf("preset %q has no endpoint row", info.PresetID)
		}
		for _, variant := range info.Variants {
			if variant.BaseURL == "" && !info.UserURL {
				t.Fatalf("preset %q variant %q has no base url", info.PresetID, variant.ID)
			}
			if variant.BaseURL != "" && info.UserURL {
				t.Fatalf("preset %q takes its endpoint from the user but lists %q", info.PresetID, variant.BaseURL)
			}
		}
	}
}

func TestOwnedPresetIDOnlyAcceptsKnownPrefixedNames(t *testing.T) {
	if id, ok := ownedPresetID("akproxy-preset:deepseek"); !ok || id != "deepseek" {
		t.Fatalf("ownedPresetID = %q, %v", id, ok)
	}
	for _, name := range []string{"my-relay", "kimi", "kimi-ai", "akproxy-preset:nope", "AKPROXY-PRESET:deepseek"} {
		if id, ok := ownedPresetID(name); ok {
			t.Fatalf("ownedPresetID(%q) = %q, want not owned", name, id)
		}
	}
}

func TestProbePresetModelsFetchesWithoutWritingConfig(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	runtime.presetClient = presets.Client{
		HTTP: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.Header.Get("Authorization") != "Bearer sk-nous-probe" {
				t.Fatalf("auth header = %q", req.Header.Get("Authorization"))
			}
			return response(http.StatusOK, `{"data":[{"id":"Hermes-3-Llama-3.1-70B"}]}`), nil
		}),
	}
	before := readFile(t, paths.Config)
	models, err := runtime.ProbePresetModels("nous", "", "sk-nous-probe", "")
	if err != nil {
		t.Fatalf("ProbePresetModels: %v", err)
	}
	if len(models) != 1 || models[0] != "Hermes-3-Llama-3.1-70B" {
		t.Fatalf("models = %v", models)
	}
	if after := readFile(t, paths.Config); after != before {
		t.Fatalf("ProbePresetModels modified config.yaml")
	}
}

// commandCodeModel picks one built-in model per line shape, so the routing
// tests read the same table the write layer does.
func commandCodeModel(t *testing.T, want func(lines []presets.Line) bool) string {
	t.Helper()
	for _, model := range presets.ModelIDs("command-code") {
		if want(presets.ModelLines("command-code")[model]) {
			return model
		}
	}
	t.Fatal("the built-in line table holds no model of that shape")
	return ""
}

// onLine reports whether a line set is exactly this one line.
func onLine(lines []presets.Line, line presets.Line) bool {
	return len(lines) == 1 && lines[0] == line
}

// onChatOnly reports whether a line set carries chat completions and nothing
// the messages route serves.
func onChatOnly(lines []presets.Line) bool {
	hasChat := false
	for _, line := range lines {
		if line == presets.LineMessages {
			return false
		}
		if line == presets.LineChat {
			hasChat = true
		}
	}
	return hasChat
}

func TestCommandCodeWritesBothPartitions(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	models, err := runtime.PresetModels("command-code", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 105 {
		t.Fatalf("command-code starts with %d models, want 105", len(models))
	}
	if err := runtime.SavePreset(PresetCard{PresetID: "command-code", APIKeys: []string{"sk-cc-1"}, Models: models}); err != nil {
		t.Fatalf("save command-code: %v", err)
	}

	cfg, err := loadConfig(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	var openAIEntry *config.OpenAICompatibility
	for i := range cfg.OpenAICompatibility {
		if cfg.OpenAICompatibility[i].Name == presetEntryName("command-code") {
			openAIEntry = &cfg.OpenAICompatibility[i]
		}
	}
	if openAIEntry == nil {
		t.Fatalf("config.yaml has no %s entry:\n%s", presetEntryName("command-code"), readFile(t, paths.Config))
	}
	if openAIEntry.BaseURL != "https://api.commandcode.ai/provider/v1" {
		t.Fatalf("chat base-url = %q", openAIEntry.BaseURL)
	}
	if len(openAIEntry.Models) != 93 {
		t.Fatalf("openai-compatibility holds %d models, want the 93 served on chat", len(openAIEntry.Models))
	}

	native := make([]config.ClaudeKey, 0, 1)
	for _, entry := range cfg.ClaudeKey {
		if entry.APIKey == "sk-cc-1" {
			native = append(native, entry)
		}
	}
	if len(native) != 1 {
		t.Fatalf("claude-api-key holds %d entries for the card's key, want 1", len(native))
	}
	if native[0].BaseURL != "https://api.commandcode.ai/provider" {
		t.Fatalf("messages base-url = %q, want the parent base without /v1", native[0].BaseURL)
	}
	if len(native[0].Models) != 12 {
		t.Fatalf("claude-api-key holds %d models, want the 12 served on /messages alone", len(native[0].Models))
	}
	for _, model := range native[0].Models {
		if !onLine(presets.ModelLines("command-code")[model.Name], presets.LineMessages) {
			t.Fatalf("model %q was written to /messages but its lines are %v", model.Name, presets.ModelLines("command-code")[model.Name])
		}
	}
	for _, model := range openAIEntry.Models {
		if presets.ServedBy(presets.ModelLines("command-code"), model.Name, []presets.Line{presets.LineMessages}) {
			t.Fatalf("model %q was written to chat but serves /messages alone", model.Name)
		}
	}

	after := readFile(t, paths.Config)
	if !strings.Contains(after, handWrittenClaude) {
		t.Fatalf("writing command-code changed the hand-written claude entry:\n%s", after)
	}

	index := ReadPresetIndex(paths.Root)
	entry, ok := index.Presets["command-code"]
	if !ok || entry.Partition != presets.PartitionClaude || len(entry.APIKeys) != 1 {
		t.Fatalf("attribution index entry = %+v", entry)
	}
	if len(index.ModelLines["command-code"]) != 105 {
		t.Fatalf("stored line table holds %d models, want 105", len(index.ModelLines["command-code"]))
	}

	// A second key for the same vendor shares the endpoints and both model
	// lists: one openai-compatibility entry and one native entry per key.
	if err := runtime.SavePreset(PresetCard{PresetID: "command-code", APIKeys: []string{"sk-cc-1", "sk-cc-2"}, Models: models}); err != nil {
		t.Fatalf("add the second key: %v", err)
	}
	cfg, err = loadConfig(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	native = native[:0]
	openAIEntries := 0
	for _, item := range cfg.OpenAICompatibility {
		if item.Name == presetEntryName("command-code") {
			openAIEntries++
			if len(item.APIKeyEntries) != 2 {
				t.Fatalf("the shared entry holds %d keys, want 2", len(item.APIKeyEntries))
			}
		}
	}
	for _, entry := range cfg.ClaudeKey {
		if entry.APIKey == "sk-cc-1" || entry.APIKey == "sk-cc-2" {
			native = append(native, entry)
		}
	}
	if openAIEntries != 1 || len(native) != 2 {
		t.Fatalf("openai-compatibility entries = %d, claude-api-key entries = %d, want 1 and 2", openAIEntries, len(native))
	}
	if native[0].BaseURL != native[1].BaseURL || len(native[0].Models) != len(native[1].Models) {
		t.Fatalf("the two native entries do not share base and models: %+v", native)
	}

	cards, err := runtime.PresetCards()
	if err != nil {
		t.Fatal(err)
	}
	card, ok := findPresetCard(cards, "command-code")
	if !ok {
		t.Fatal("command-code is not listed after writing it")
	}
	if len(card.Models) != 105 {
		t.Fatalf("card lists %d models, want 105 from both partitions", len(card.Models))
	}
	if len(card.ModelLines) != 105 {
		t.Fatalf("card carries %d line entries, want 105", len(card.ModelLines))
	}

	if err := runtime.DeletePreset("command-code"); err != nil {
		t.Fatalf("delete command-code: %v", err)
	}
	cfg, err = loadConfig(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range cfg.OpenAICompatibility {
		if item.Name == presetEntryName("command-code") {
			t.Fatal("the prefixed entry survived deleting the preset")
		}
	}
	for _, entry := range cfg.ClaudeKey {
		if entry.APIKey == "sk-cc-1" {
			t.Fatal("the native entry survived deleting the preset")
		}
	}
	if _, ok := ReadPresetIndex(paths.Root).Presets["command-code"]; ok {
		t.Fatal("the attribution index still lists the deleted preset")
	}
	if !strings.Contains(readFile(t, paths.Config), handWrittenClaude) {
		t.Fatal("deleting command-code removed the hand-written claude entry")
	}
}

func TestCommandCodeRoutesOnlyTheModelsItsLinesServe(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	messagesOnly := commandCodeModel(t, func(lines []presets.Line) bool { return onLine(lines, presets.LineMessages) })
	chatOnly := commandCodeModel(t, onChatOnly)
	allThree := commandCodeModel(t, func(lines []presets.Line) bool {
		return presets.ServedBy(map[string][]presets.Line{"m": lines}, "m", []presets.Line{presets.LineChat, presets.LineResponses, presets.LineMessages})
	})
	card := PresetCard{
		PresetID: "command-code",
		APIKeys:  []string{"sk-cc"},
		Models:   []string{messagesOnly, chatOnly, allThree, "brand-new-model"},
	}
	if err := runtime.SavePreset(card); err != nil {
		t.Fatalf("save: %v", err)
	}
	cfg, err := loadConfig(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	var openAIModels, nativeModels []string
	for _, item := range cfg.OpenAICompatibility {
		if item.Name == presetEntryName("command-code") {
			for _, model := range item.Models {
				openAIModels = append(openAIModels, model.Name)
			}
		}
	}
	for _, entry := range cfg.ClaudeKey {
		if entry.APIKey == "sk-cc" {
			for _, model := range entry.Models {
				nativeModels = append(nativeModels, model.Name)
			}
		}
	}
	if strings.Join(nativeModels, ",") != messagesOnly {
		t.Fatalf("claude-api-key holds %v, want only %q", nativeModels, messagesOnly)
	}
	wantPrimary := presets.FilterOnly([]string{chatOnly, allThree, "brand-new-model"}, "")
	if strings.Join(openAIModels, ",") != strings.Join(wantPrimary, ",") {
		t.Fatalf("openai-compatibility holds %v, want %v", openAIModels, wantPrimary)
	}
}

func TestCommandCodeDropsTheNativeEntriesWhenNoModelNeedsThem(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	chatOnly := commandCodeModel(t, onChatOnly)
	if err := runtime.SavePreset(PresetCard{PresetID: "command-code", APIKeys: []string{"sk-cc"}, Models: []string{chatOnly}}); err != nil {
		t.Fatalf("save: %v", err)
	}
	cfg, err := loadConfig(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range cfg.ClaudeKey {
		if entry.APIKey == "sk-cc" {
			t.Fatal("a card with no messages-only model still wrote a claude-api-key entry")
		}
	}
	if _, ok := ReadPresetIndex(paths.Root).Presets["command-code"]; ok {
		t.Fatal("the index still attributes keys to a partition that holds none")
	}
}

func TestRefreshCommandCodeStoresSupportedEndpointsAndRoutesByThem(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	models, err := runtime.PresetModels("command-code", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.SavePreset(PresetCard{PresetID: "command-code", APIKeys: []string{"sk-cc"}, Models: models}); err != nil {
		t.Fatal(err)
	}
	var gotPath, gotAuth string
	runtime.presetClient = presets.Client{HTTP: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		gotPath = request.URL.Path
		gotAuth = request.Header.Get("Authorization")
		return response(http.StatusOK, `{"data":[
			{"id":"claude-x","supported_endpoints":["/messages"]},
			{"id":"gpt-y","supported_endpoints":["/chat/completions","/responses"]},
			{"id":"both-z","supported_endpoints":["/chat/completions","/messages"]}
		]}`), nil
	})}
	got, err := runtime.RefreshPresetModels("command-code")
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if gotPath != "/provider/v1/models" {
		t.Fatalf("requested %q", gotPath)
	}
	if gotAuth != "Bearer sk-cc" {
		t.Fatalf("Authorization = %q", gotAuth)
	}
	if strings.Join(got, ",") != "both-z,claude-x,gpt-y" {
		t.Fatalf("refreshed models = %v", got)
	}

	cfg, err := loadConfig(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	var openAIModels, nativeModels []string
	for _, item := range cfg.OpenAICompatibility {
		if item.Name == presetEntryName("command-code") {
			for _, model := range item.Models {
				openAIModels = append(openAIModels, model.Name)
			}
		}
	}
	for _, entry := range cfg.ClaudeKey {
		if entry.APIKey == "sk-cc" {
			for _, model := range entry.Models {
				nativeModels = append(nativeModels, model.Name)
			}
		}
	}
	if strings.Join(nativeModels, ",") != "claude-x" {
		t.Fatalf("claude-api-key holds %v, want [claude-x]", nativeModels)
	}
	if strings.Join(openAIModels, ",") != "both-z,gpt-y" {
		t.Fatalf("openai-compatibility holds %v, want [both-z gpt-y]", openAIModels)
	}

	index := ReadPresetIndex(paths.Root)
	lines := index.ModelLines["command-code"]
	if len(lines) != 3 {
		t.Fatalf("stored line table = %v, want the three refreshed models", lines)
	}
	if !onLine(lines["claude-x"], presets.LineMessages) {
		t.Fatalf("claude-x lines = %v", lines["claude-x"])
	}
}
