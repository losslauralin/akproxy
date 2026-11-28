package desktop

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"akproxy/internal/presets"
)

// TestCommandCodeLiveLines sends one request on each of Command Code's three
// lines through the embedded service, over a config.yaml the write layer
// produced itself. It needs a working key: without one it skips, because only
// a key can prove the three lines answer.
//
//	AKPROXY_COMMANDCODE_KEY=... CGO_ENABLED=0 go test -mod=mod -run CommandCodeLiveLines ./internal/desktop/
func TestCommandCodeLiveLines(t *testing.T) {
	key := strings.TrimSpace(os.Getenv("AKPROXY_COMMANDCODE_KEY"))
	if key == "" {
		t.Skip("set AKPROXY_COMMANDCODE_KEY to send one request on each line")
	}

	root := t.TempDir()
	paths := Paths{Root: root, Config: filepath.Join(root, "config.yaml"), Auth: filepath.Join(root, "auths")}
	if err := os.MkdirAll(paths.Auth, 0o700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	body := strings.Replace(defaultConfig(paths.Auth, "sk-test"), "port: 8317", "port: "+strconv.Itoa(port), 1)
	body = strings.Replace(body, "request-retry: 3", "request-retry: 0", 1)
	if err := os.WriteFile(paths.Config, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime := &Runtime{paths: paths, emit: func(string, any) {}}

	models, err := runtime.PresetModels("command-code", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.SavePreset(PresetCard{PresetID: "command-code", APIKeys: []string{key}, Models: models}); err != nil {
		t.Fatalf("save command-code: %v", err)
	}
	if err := runtime.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Stop() })

	table := presets.ModelLines("command-code")
	pick := func(want func([]presets.Line) bool) string {
		for _, model := range presets.ModelIDs("command-code") {
			if want(table[model]) {
				return model
			}
		}
		t.Fatal("no built-in model of that shape")
		return ""
	}
	chatModel := pick(func(lines []presets.Line) bool {
		return len(lines) > 0 && lines[0] == presets.LineChat
	})
	responsesModel := pick(func(lines []presets.Line) bool {
		for _, line := range lines {
			if line == presets.LineResponses {
				return true
			}
		}
		return false
	})
	messagesModel := pick(func(lines []presets.Line) bool {
		return len(lines) == 1 && lines[0] == presets.LineMessages
	})

	base := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	client := &http.Client{Timeout: 120 * time.Second}
	defer client.CloseIdleConnections()

	ready := false
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline) && !ready; {
		if listing, err := runtime.HomeModels(); err == nil {
			for _, model := range listing {
				ready = ready || model == chatModel
			}
		}
		if !ready {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if !ready {
		t.Fatal("the embedded service never listed the command-code models")
	}

	cases := []struct {
		name   string
		path   string
		model  string
		body   string
		header map[string]string
	}{
		{
			name:   "chat",
			path:   "/v1/chat/completions",
			model:  chatModel,
			body:   `{"model":` + strconv.Quote(chatModel) + `,"messages":[{"role":"user","content":"Say pong"}],"max_tokens":32}`,
			header: map[string]string{"Authorization": "Bearer sk-test"},
		},
		{
			name:   "responses",
			path:   "/v1/responses",
			model:  responsesModel,
			body:   `{"model":` + strconv.Quote(responsesModel) + `,"input":"Say pong","max_output_tokens":32}`,
			header: map[string]string{"Authorization": "Bearer sk-test"},
		},
		{
			name:   "messages",
			path:   "/v1/messages",
			model:  messagesModel,
			body:   `{"model":` + strconv.Quote(messagesModel) + `,"messages":[{"role":"user","content":"Say pong"}],"max_tokens":32}`,
			header: map[string]string{"x-api-key": "sk-test", "anthropic-version": "2023-06-01"},
		},
	}
	for _, one := range cases {
		request, err := http.NewRequest(http.MethodPost, base+one.path, strings.NewReader(one.body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		for name, value := range one.header {
			request.Header.Set(name, value)
		}
		response, err := client.Do(request)
		if err != nil {
			t.Fatalf("%s line: %v", one.name, err)
		}
		answer, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		response.Body.Close()
		if err != nil {
			t.Fatalf("%s line: %v", one.name, err)
		}
		t.Logf("%s line via %s, model %s: HTTP %d, %d bytes: %.200s", one.name, one.path, one.model, response.StatusCode, len(answer), answer)
		if response.StatusCode != http.StatusOK {
			t.Errorf("%s line returned HTTP %d: %s", one.name, response.StatusCode, answer)
			continue
		}
		var parsed map[string]any
		if err := json.Unmarshal(answer, &parsed); err != nil {
			t.Errorf("%s line returned unreadable JSON: %v: %s", one.name, err, answer)
			continue
		}
		if len(parsed) == 0 {
			t.Errorf("%s line returned an empty object", one.name)
		}
	}
}
