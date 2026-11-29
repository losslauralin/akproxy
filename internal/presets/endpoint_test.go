package presets

import (
	"errors"
	"testing"
)

func TestNormalizeBaseURLAcceptsGatewaysAndTrims(t *testing.T) {
	cases := map[string]string{
		"https://api.example.com/v1":       "https://api.example.com/v1",
		"  https://api.example.com/v1/  ":  "https://api.example.com/v1",
		"https://api.example.com/v1///":    "https://api.example.com/v1",
		"http://127.0.0.1:8080/v1":         "http://127.0.0.1:8080/v1",
		"http://192.168.1.10:3000":         "http://192.168.1.10:3000",
		"http://gateway.local:11434/v1":    "http://gateway.local:11434/v1",
		"HTTP://Gateway.Example.com/v1":    "http://Gateway.Example.com/v1",
		"https://relay.example.com":        "https://relay.example.com",
	}
	for raw, want := range cases {
		got, err := NormalizeBaseURL(raw)
		if err != nil {
			t.Fatalf("NormalizeBaseURL(%q): %v", raw, err)
		}
		if got != want {
			t.Fatalf("NormalizeBaseURL(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestNormalizeBaseURLRejectsWhatCannotBeAGateway(t *testing.T) {
	cases := map[string]string{
		"":                                  "请填写端点地址",
		"   ":                               "请填写端点地址",
		"api.example.com/v1":                "端点地址需要以 http:// 或 https:// 开头",
		"ftp://api.example.com/v1":          "端点地址需要以 http:// 或 https:// 开头",
		"file:///etc/passwd":                "端点地址需要以 http:// 或 https:// 开头",
		"https://":                          "端点地址缺少主机名",
		"http://:8080/v1":                   "端点地址缺少主机名",
		"https://user:secret@example.com/v1": "端点地址不能包含用户名或密码",
		"https://example.com/v1?key=secret": "端点地址不能带查询参数或片段",
		"https://example.com/v1#frag":       "端点地址不能带查询参数或片段",
	}
	for raw, want := range cases {
		got, err := NormalizeBaseURL(raw)
		if err == nil {
			t.Fatalf("NormalizeBaseURL(%q) = %q, want an error", raw, got)
		}
		if err.Error() != want {
			t.Fatalf("NormalizeBaseURL(%q) error = %q, want %q", raw, err.Error(), want)
		}
	}
}

func TestPresetEndpointTakesTheTypedAddressOnlyWhereAsked(t *testing.T) {
	compatible, ok := Lookup("openai-compatible")
	if !ok {
		t.Fatal("openai-compatible is missing from the registry")
	}
	if !compatible.UserURL {
		t.Fatal("openai-compatible must take its endpoint from the user")
	}
	if compatible.Partition != PartitionOpenAI {
		t.Fatalf("openai-compatible partition = %q, want openai-compatibility", compatible.Partition)
	}
	if got := compatible.DefaultVariant().BaseURL; got != "" {
		t.Fatalf("openai-compatible fixes the endpoint %q", got)
	}
	got, err := compatible.Endpoint(compatible.DefaultVariant(), " http://192.168.1.10:3000/v1/ ")
	if err != nil {
		t.Fatalf("endpoint: %v", err)
	}
	if got != "http://192.168.1.10:3000/v1" {
		t.Fatalf("endpoint = %q, want the normalized typed address", got)
	}
	if _, err := compatible.Endpoint(compatible.DefaultVariant(), "relay.example.com"); err == nil {
		t.Fatal("a typed address without a scheme was accepted")
	}

	// Every preset with its own endpoint ignores whatever the card carries.
	fixedPreset, ok := Lookup("deepseek")
	if !ok {
		t.Fatal("deepseek is missing from the registry")
	}
	got, err = fixedPreset.Endpoint(fixedPreset.DefaultVariant(), "http://elsewhere.example.com/v1")
	if err != nil {
		t.Fatalf("fixed endpoint: %v", err)
	}
	if got != "https://api.deepseek.com/v1" {
		t.Fatalf("fixed endpoint = %q, want the registry address", got)
	}
}

func TestOnlyTheCompatiblePresetAsksForAnEndpoint(t *testing.T) {
	asking := make([]string, 0)
	for _, preset := range All() {
		if preset.UserURL {
			asking = append(asking, preset.ID)
		}
	}
	if len(asking) != 1 || asking[0] != "openai-compatible" {
		t.Fatalf("presets asking for a typed endpoint = %v, want [openai-compatible]", asking)
	}
}

func TestCompatiblePresetHasNoBuiltInModelList(t *testing.T) {
	compatible, _ := Lookup("openai-compatible")
	if _, err := InitialModels(compatible, ""); !errors.Is(err, ErrNoModels) {
		t.Fatalf("initial models = %v, want ErrNoModels so the page asks the vendor or the user", err)
	}
}
