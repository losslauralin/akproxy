package presets

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRefreshUsesTheOpenAIProtocol(t *testing.T) {
	var gotPath, gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"b-model"},{"id":"a-model"},{"id":"a-model"}]}`))
	}))
	defer server.Close()

	variant := Variant{BaseURL: server.URL + "/v1"}
	models, err := Client{}.Models(context.Background(), ProtocolOpenAI, variant, variant.BaseURL, "sk-test", "")
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if gotPath != "/v1/models" {
		t.Fatalf("requested %q, want /v1/models", gotPath)
	}
	if gotAuth != "Bearer sk-test" {
		t.Fatalf("Authorization = %q", gotAuth)
	}
	if strings.Join(models, ",") != "a-model,b-model" {
		t.Fatalf("models = %v, want [a-model b-model]", models)
	}
}

func TestRefreshUsesTheAnthropicProtocol(t *testing.T) {
	var gotPath, gotKey, gotVersion string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-api-key")
		gotVersion = r.Header.Get("anthropic-version")
		_, _ = w.Write([]byte(`{"data":[{"id":"claude-sonnet-5"}]}`))
	}))
	defer server.Close()

	variant := Variant{BaseURL: server.URL}
	models, err := Client{}.Models(context.Background(), ProtocolAnthropic, variant, variant.BaseURL, "sk-ant", "")
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if gotPath != "/v1/models" {
		t.Fatalf("requested %q, want /v1/models", gotPath)
	}
	if gotKey != "sk-ant" {
		t.Fatalf("x-api-key = %q", gotKey)
	}
	if gotVersion != AnthropicVersion {
		t.Fatalf("anthropic-version = %q", gotVersion)
	}
	if len(models) != 1 || models[0] != "claude-sonnet-5" {
		t.Fatalf("models = %v", models)
	}
}

func TestRefreshKeepsOnlyThePrefixedModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"cline-pass/glm-5.3"},{"id":"other-model"}]}`))
	}))
	defer server.Close()

	variant := Variant{BaseURL: server.URL, Only: "cline-pass/"}
	models, err := Client{}.Models(context.Background(), ProtocolOpenAI, variant, variant.BaseURL, "k", "")
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if len(models) != 1 || models[0] != "cline-pass/glm-5.3" {
		t.Fatalf("models = %v", models)
	}
}

func TestRefreshReportsHTTPFailuresAndEmptyLists(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/empty/") {
			_, _ = w.Write([]byte(`{"data":[]}`))
			return
		}
		http.Error(w, "boom", http.StatusUnauthorized)
	}))
	defer server.Close()

	variant := Variant{BaseURL: server.URL}
	_, err := Client{}.Models(context.Background(), ProtocolOpenAI, variant, variant.BaseURL, "sk-secret", "")
	var status *StatusError
	if !errors.As(err, &status) {
		t.Fatalf("error = %v, want a StatusError", err)
	}
	if status.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", status.Code)
	}
	if strings.Contains(err.Error(), "sk-secret") {
		t.Fatal("the error repeats the API key")
	}

	empty := Variant{BaseURL: server.URL + "/empty"}
	if _, err := (Client{}).Models(context.Background(), ProtocolOpenAI, empty, empty.BaseURL, "k", ""); !errors.Is(err, ErrEmptyList) {
		t.Fatalf("empty list error = %v, want ErrEmptyList", err)
	}
}

func TestRefreshRefusesAVariantWithoutAList(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
	}))
	defer server.Close()

	variant := Variant{BaseURL: server.URL, NoList: true}
	if _, err := (Client{}).Models(context.Background(), ProtocolOpenAI, variant, variant.BaseURL, "k", ""); !errors.Is(err, ErrNoList) {
		t.Fatalf("error = %v, want ErrNoList", err)
	}
	if requests != 0 {
		t.Fatalf("a NoList variant sent %d requests, want 0", requests)
	}
}

func TestRefreshRefusesAnEmptyKey(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
	}))
	defer server.Close()

	variant := Variant{BaseURL: server.URL}
	if _, err := (Client{}).Models(context.Background(), ProtocolOpenAI, variant, variant.BaseURL, "  ", ""); err == nil {
		t.Fatal("an empty key must be refused")
	}
	if requests != 0 {
		t.Fatalf("an empty key sent %d requests, want 0", requests)
	}
}

func TestTransportHonoursTheConfiguredProxy(t *testing.T) {
	transport := Client{}.transport("http://127.0.0.1:8888")
	asHTTP, ok := transport.(*http.Transport)
	if !ok || asHTTP.Proxy == nil {
		t.Fatalf("proxy transport = %#v", transport)
	}
	request, err := http.NewRequest(http.MethodGet, "https://example.com/v1/models", nil)
	if err != nil {
		t.Fatal(err)
	}
	proxyURL, err := asHTTP.Proxy(request)
	if err != nil || proxyURL == nil || proxyURL.Host != "127.0.0.1:8888" {
		t.Fatalf("proxy = %v, %v", proxyURL, err)
	}
}
