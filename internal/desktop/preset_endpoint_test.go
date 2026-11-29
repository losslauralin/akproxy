package desktop

import (
	"net/http"
	"strings"
	"testing"

	"akproxy/internal/presets"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/config"
)

// compatibleCard is an OpenAI-compatible card: one key, one model and the
// endpoint the user typed.
func compatibleCard(baseURL string) PresetCard {
	return PresetCard{
		PresetID: "openai-compatible",
		BaseURL:  baseURL,
		APIKeys:  []string{"sk-relay-1"},
		Models:   []string{"gpt-4o-mini"},
	}
}

// compatibleEntry returns the one openai-compatibility entry this preset owns.
func compatibleEntry(t *testing.T, path string) config.OpenAICompatibility {
	t.Helper()
	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range cfg.OpenAICompatibility {
		if entry.Name == presetEntryName("openai-compatible") {
			return entry
		}
	}
	t.Fatalf("config.yaml has no %s entry:\n%s", presetEntryName("openai-compatible"), readFile(t, path))
	return config.OpenAICompatibility{}
}

func TestCompatibleCardWritesTheTypedEndpointAndReadsItBack(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	if err := runtime.SavePreset(compatibleCard("  http://192.168.1.10:3000/v1/  ")); err != nil {
		t.Fatalf("save: %v", err)
	}
	entry := compatibleEntry(t, paths.Config)
	if entry.BaseURL != "http://192.168.1.10:3000/v1" {
		t.Fatalf("base-url = %q, want the normalized address the user typed", entry.BaseURL)
	}
	if len(entry.APIKeyEntries) != 1 || entry.APIKeyEntries[0].APIKey != "sk-relay-1" {
		t.Fatalf("api-key-entries = %+v", entry.APIKeyEntries)
	}
	if len(entry.Models) != 1 || entry.Models[0].Name != "gpt-4o-mini" {
		t.Fatalf("models = %+v", entry.Models)
	}

	cards, err := runtime.PresetCards()
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 1 {
		t.Fatalf("cards = %d, want the one compatible card", len(cards))
	}
	if cards[0].BaseURL != "http://192.168.1.10:3000/v1" {
		t.Fatalf("card base url = %q", cards[0].BaseURL)
	}
	if cards[0].VariantID != "" {
		t.Fatalf("card variant = %q, want none: this preset has no fixed variant", cards[0].VariantID)
	}

	// A second save moves the card to the new address. Nothing falls back to a
	// registry endpoint, because this preset has none.
	if err := runtime.SavePreset(compatibleCard("https://relay.example.com/v2")); err != nil {
		t.Fatalf("move: %v", err)
	}
	if got := compatibleEntry(t, paths.Config).BaseURL; got != "https://relay.example.com/v2" {
		t.Fatalf("base-url after moving = %q", got)
	}

	if err := runtime.DeletePreset("openai-compatible"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	after := readFile(t, paths.Config)
	if strings.Contains(after, presetEntryName("openai-compatible")) {
		t.Fatalf("the deleted entry is still in config.yaml:\n%s", after)
	}
	for _, block := range []string{handWrittenRelay, handWrittenLegacy, handWrittenClaude} {
		if !strings.Contains(after, block) {
			t.Fatalf("deleting the compatible card changed a hand-written entry:\n%s", after)
		}
	}
}

func TestCompatibleCardRefusesAnUnusableEndpoint(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	before := readFile(t, paths.Config)
	for _, raw := range []string{
		"",
		"   ",
		"relay.example.com/v1",
		"ftp://relay.example.com/v1",
		"https://user:secret@relay.example.com/v1",
		"https://relay.example.com/v1?key=secret",
	} {
		if err := runtime.SavePreset(compatibleCard(raw)); err == nil {
			t.Fatalf("endpoint %q was accepted", raw)
		}
		if after := readFile(t, paths.Config); after != before {
			t.Fatalf("config.yaml changed after refusing %q:\n%s", raw, after)
		}
	}

	// Removing the card works whatever the address field holds, so a browser
	// state with a stale or bad address can always clean up after itself.
	if err := runtime.SavePreset(compatibleCard("http://127.0.0.1:8080/v1")); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := runtime.SavePreset(PresetCard{PresetID: "openai-compatible", BaseURL: "not a url"}); err != nil {
		t.Fatalf("removing a card with an unusable address: %v", err)
	}
	if strings.Contains(readFile(t, paths.Config), presetEntryName("openai-compatible")) {
		t.Fatal("the card survived its removal")
	}
}

func TestCompatibleProbeUsesTheTypedEndpoint(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	seen := make([]string, 0, 2)
	runtime.presetClient = presets.Client{HTTP: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		seen = append(seen, req.URL.String()+" "+req.Header.Get("Authorization"))
		return response(http.StatusOK, `{"data":[{"id":"gpt-4o-mini"},{"id":"gpt-4o"}]}`), nil
	})}
	before := readFile(t, paths.Config)

	models, err := runtime.ProbePresetModels("openai-compatible", "", "sk-probe", "http://10.0.0.5:8080/v1/")
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if len(seen) != 1 || seen[0] != "http://10.0.0.5:8080/v1/models Bearer sk-probe" {
		t.Fatalf("probe request = %v, want the typed address and the key", seen)
	}
	if len(models) != 2 || models[0] != "gpt-4o" || models[1] != "gpt-4o-mini" {
		t.Fatalf("models = %v", models)
	}
	if after := readFile(t, paths.Config); after != before {
		t.Fatal("probing wrote to config.yaml")
	}

	// No address, no request: the page reports it before touching the network.
	if _, err := runtime.ProbePresetModels("openai-compatible", "", "sk-probe", "  "); err == nil {
		t.Fatal("a probe with no address was accepted")
	}
	if len(seen) != 1 {
		t.Fatalf("a probe with no address still went out: %v", seen)
	}

	// A preset with a fixed endpoint ignores the typed address entirely.
	if _, err := runtime.ProbePresetModels("nous", "", "sk-nous", "http://evil.example.com/v1"); err != nil {
		t.Fatalf("probe nous: %v", err)
	}
	if len(seen) != 2 || !strings.HasPrefix(seen[1], "https://inference-api.nousresearch.com/v1/models ") {
		t.Fatalf("fixed-endpoint probe = %v, want the registry address", seen)
	}
}

func TestCompatibleRefreshUsesTheStoredEndpoint(t *testing.T) {
	runtime, paths := newPresetRuntime(t)
	if err := runtime.SavePreset(compatibleCard("http://192.168.1.10:3000/v1")); err != nil {
		t.Fatalf("save: %v", err)
	}
	seen := make([]string, 0, 1)
	runtime.presetClient = presets.Client{HTTP: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		seen = append(seen, req.URL.String())
		return response(http.StatusOK, `{"data":[{"id":"qwen3"},{"id":"qwen3-mini"}]}`), nil
	})}
	models, err := runtime.RefreshPresetModels("openai-compatible")
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if len(seen) != 1 || seen[0] != "http://192.168.1.10:3000/v1/models" {
		t.Fatalf("refresh request = %v, want the stored address", seen)
	}
	if len(models) != 2 || models[0] != "qwen3" || models[1] != "qwen3-mini" {
		t.Fatalf("models = %v", models)
	}
	if got := compatibleEntry(t, paths.Config).BaseURL; got != "http://192.168.1.10:3000/v1" {
		t.Fatalf("refreshing moved the endpoint to %q", got)
	}
}
