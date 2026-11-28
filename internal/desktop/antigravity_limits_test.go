package desktop

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseAntigravityQuotaSummaryReadsBothPools(t *testing.T) {
	body := []byte(`{"groups":[
		{"buckets":[
			{"bucketId":"3p-weekly","remainingFraction":1,"resetTime":"2026-07-06T07:00:00Z"},
			{"bucketId":"3p-5h","remainingFraction":0.4,"resetTime":"2026-07-02T15:30:00Z"}
		]},
		{"buckets":[
			{"bucketId":"gemini-5h","remainingFraction":0.75,"resetTime":"2026-07-02T16:00:00Z"},
			{"bucketId":"gemini-weekly","remainingFraction":0.9,"resetTime":"2026-07-06T07:00:00Z"}
		]}
	]}`)
	windows, ok := parseAntigravityQuotaSummary(body)
	wrapped, wrappedOK := parseAntigravityQuotaSummary([]byte(`{"response":` + string(body) + `}`))
	if !ok || !wrappedOK {
		t.Fatal("summary did not parse")
	}
	if len(windows) != 4 || len(wrapped) != 4 {
		t.Fatalf("windows: %+v wrapped: %+v", windows, wrapped)
	}
	want := []UsageWindow{
		{Kind: "gemini_5h", Used: 25, ResetsAt: "2026-07-02T16:00:00Z", DurationSeconds: antigravitySessionSeconds},
		{Kind: "gemini_weekly", Used: 10, ResetsAt: "2026-07-06T07:00:00Z", DurationSeconds: antigravityWeekSeconds},
		{Kind: "claude_5h", Used: 60, ResetsAt: "2026-07-02T15:30:00Z", DurationSeconds: antigravitySessionSeconds},
		{Kind: "claude_weekly", Used: 0, ResetsAt: "2026-07-06T07:00:00Z", DurationSeconds: antigravityWeekSeconds},
	}
	for i := range want {
		if windows[i] != want[i] || wrapped[i] != want[i] {
			t.Fatalf("window %d: got %+v wrapped %+v", i, windows[i], wrapped[i])
		}
	}
}

func TestParseAntigravityQuotaSummaryDropsIncompleteBuckets(t *testing.T) {
	body := []byte(`{"groups":[{"buckets":[
		"junk",
		{"bucketId":"3p-5h","remainingFraction":"lots"},
		{"bucketId":"gemini-5h","remainingFraction":0.4,"disabled":true},
		{"bucketId":"gemini-5h","resetTime":"2026-07-02T16:00:00Z"},
		{"bucketId":"unmetered","remainingFraction":0.1},
		{"bucketId":"gemini-15h","remainingFraction":0.1},
		{"bucketId":"gemini-biweekly","remainingFraction":0.1},
		{"bucketId":"gemini-5h","remaining":{"case":"remainingFraction","value":0.25}},
		{"bucketId":"gemini-weekly","remainingFraction":0.5,"resetTime":"2026-07-06T07:00:00Z"},
		{"bucketId":"gemini-weekly","remainingFraction":0.1}
	]}]}`)
	windows, ok := parseAntigravityQuotaSummary(body)
	want := []UsageWindow{
		{Kind: "gemini_5h", Used: 75, DurationSeconds: antigravitySessionSeconds},
		{Kind: "gemini_weekly", Used: 90, DurationSeconds: antigravityWeekSeconds},
	}
	if !ok || len(windows) != len(want) || windows[0] != want[0] || windows[1] != want[1] {
		t.Fatalf("incomplete summary: ok=%v windows=%+v", ok, windows)
	}
	if _, ok := parseAntigravityQuotaSummary([]byte(`{}`)); ok {
		t.Fatal("groupless body was treated as a summary")
	}
	windows, ok = parseAntigravityQuotaSummary([]byte(`{"groups":[]}`))
	if !ok || len(windows) != 0 {
		t.Fatalf("empty summary: ok=%v windows=%+v", ok, windows)
	}
}

func TestParseAntigravityQuotaSummaryReadsNamedCadences(t *testing.T) {
	body := []byte(`{"groups":[
		{"displayName":"Gemini models","buckets":[
			{"bucketId":"gemini-7d","remainingFraction":0.6},
			{"window":"5h","displayName":"Five Hour Limit Remaining","remainingFraction":0.2}
		]},
		{"displayName":"Claude and GPT models","buckets":[
			{"bucketId":"3p-week","remainingFraction":0.3,"resetTime":1753000000},
			{"bucketId":"3p-session","remainingFraction":0.9}
		]}
	]}`)
	windows, ok := parseAntigravityQuotaSummary(body)
	if !ok {
		t.Fatal("named cadences did not parse")
	}
	want := []UsageWindow{
		{Kind: "gemini_5h", Used: 80, DurationSeconds: antigravitySessionSeconds},
		{Kind: "gemini_weekly", Used: 40, DurationSeconds: antigravityWeekSeconds},
		{Kind: "claude_5h", Used: 10, DurationSeconds: antigravitySessionSeconds},
		{Kind: "claude_weekly", Used: 70, ResetsAt: "2025-07-20T08:26:40Z", DurationSeconds: antigravityWeekSeconds},
	}
	if len(windows) != len(want) {
		t.Fatalf("windows: %+v", windows)
	}
	for i := range want {
		if windows[i] != want[i] {
			t.Fatalf("window %d: got %+v want %+v", i, windows[i], want[i])
		}
	}
}

func TestParseAntigravityModelPoolsKeepsWorstFraction(t *testing.T) {
	body := []byte(`{"models":{
		"gemini-3-pro":{"displayName":"Gemini 3 Pro (High)","quotaInfo":{"remainingFraction":0.8,"resetTime":"2026-07-02T16:00:00Z"}},
		"gemini-flash":{"label":"Gemini Flash","quotaInfo":{"remainingFraction":0.25,"resetTime":"2026-07-02T17:00:00Z"}},
		"claude":{"displayName":"Claude Opus","quotaInfo":{"remainingFraction":0.5,"resetTime":"2026-07-02T18:00:00Z"}},
		"hidden":{"displayName":"Gemini Hidden","model":"MODEL_PLACEHOLDER_M9","quotaInfo":{"remainingFraction":0}},
		"internal":{"displayName":"Gemini Internal","isInternal":true,"quotaInfo":{"remainingFraction":0}}
	}}`)
	windows := parseAntigravityModelPools(body)
	if len(windows) != 2 || windows[0].Kind != "gemini_5h" || windows[0].Used != 75 || windows[0].ResetsAt != "2026-07-02T17:00:00Z" {
		t.Fatalf("gemini pool: %+v", windows)
	}
	if windows[1].Kind != "claude_5h" || windows[1].Used != 50 || windows[1].DurationSeconds != antigravitySessionSeconds {
		t.Fatalf("claude pool: %+v", windows[1])
	}
}

func TestFormatAntigravityPlan(t *testing.T) {
	if got := formatAntigravityPlan("Google AI Pro"); got != "Pro" {
		t.Fatalf("google ai: %q", got)
	}
	if got := formatAntigravityPlan("Gemini Code Assist in Google One AI Pro"); got != "Pro" {
		t.Fatalf("code assist: %q", got)
	}
	if got := parseAntigravityPlan([]byte(`{"paidTier":{"name":"Google AI Ultra"},"currentTier":{"name":"Free"}}`)); got != "Ultra" {
		t.Fatalf("paid tier: %q", got)
	}
}

func TestFetchAntigravityLimitsStopsAfterEmptySummary(t *testing.T) {
	var sawModels bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:retrieveUserQuotaSummary":
			w.Write([]byte(`{"groups":[]}`))
		case "/v1internal:loadCodeAssist":
			w.Write([]byte(`{"paidTier":{"name":"Google AI Pro"}}`))
		default:
			sawModels = true
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	previous := antigravityQuotaBases
	antigravityQuotaBases = []string{server.URL}
	t.Cleanup(func() { antigravityQuotaBases = previous })

	usage, err := fetchAntigravityLimits(t.Context(), map[string]any{"access_token": "token"})
	if err != nil || len(usage.Windows) != 0 || usage.Plan != "Pro" || sawModels {
		t.Fatalf("usage=%+v err=%v sawModels=%v", usage, err, sawModels)
	}
}

func TestFetchAntigravityLimitsFillsGeminiPoolFromModels(t *testing.T) {
	var modelCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:retrieveUserQuotaSummary":
			w.Write([]byte(`{"groups":[{"displayName":"Claude and GPT models","buckets":[
				{"bucketId":"3p-weekly","remainingFraction":1,"resetTime":"2026-07-06T07:00:00Z"},
				{"bucketId":"3p-5h","remainingFraction":0.4,"resetTime":"2026-07-02T15:30:00Z"}
			]}]}`))
		case "/v1internal:fetchAvailableModels":
			modelCalls++
			w.Write([]byte(`{"models":{
				"gemini-3-flash":{"displayName":"Gemini 3 Flash","quotaInfo":{"remainingFraction":1,"resetTime":"2026-07-02T16:00:00Z"}},
				"gemini-3.8-flash-tiered":{"model":"MODEL_PLACEHOLDER_M322","quotaInfo":{"remainingFraction":0.6,"resetTime":"2026-07-02T16:30:00Z"}},
				"tab_jump_flash_lite_preview":{"model":"MODEL_PLACEHOLDER_M28","quotaInfo":{"remainingFraction":1}},
				"claude-opus-5-5-high":{"displayName":"Claude Opus 5.5 (High)","quotaInfo":{"remainingFraction":0.9,"resetTime":"2026-07-02T18:00:00Z"}}
			}}`))
		case "/v1internal:loadCodeAssist":
			w.Write([]byte(`{"paidTier":{"name":"Google AI Pro"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	previous := antigravityQuotaBases
	antigravityQuotaBases = []string{server.URL}
	t.Cleanup(func() { antigravityQuotaBases = previous })

	usage, err := fetchAntigravityLimits(t.Context(), map[string]any{"access_token": "token"})
	if err != nil || modelCalls != 1 || usage.Plan != "Pro" {
		t.Fatalf("usage=%+v err=%v modelCalls=%d", usage, err, modelCalls)
	}
	want := []UsageWindow{
		{Kind: "gemini_5h", Used: 40, ResetsAt: "2026-07-02T16:30:00Z", DurationSeconds: antigravitySessionSeconds},
		{Kind: "claude_5h", Used: 60, ResetsAt: "2026-07-02T15:30:00Z", DurationSeconds: antigravitySessionSeconds},
		{Kind: "claude_weekly", Used: 0, ResetsAt: "2026-07-06T07:00:00Z", DurationSeconds: antigravityWeekSeconds},
	}
	if len(usage.Windows) != len(want) {
		t.Fatalf("windows: %+v", usage.Windows)
	}
	for i := range want {
		if usage.Windows[i] != want[i] {
			t.Fatalf("window %d: got %+v want %+v", i, usage.Windows[i], want[i])
		}
	}
}

func TestFetchAntigravityLimitsDoesNotDuplicateReportedPools(t *testing.T) {
	var sawModels bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:retrieveUserQuotaSummary":
			w.Write([]byte(`{"groups":[
				{"buckets":[{"bucketId":"gemini-5h","remainingFraction":0.75,"resetTime":"2026-07-02T16:00:00Z"}]},
				{"buckets":[{"bucketId":"3p-5h","remainingFraction":0.4,"resetTime":"2026-07-02T15:30:00Z"}]}
			]}`))
		case "/v1internal:loadCodeAssist":
			w.Write([]byte(`{}`))
		default:
			sawModels = true
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	previous := antigravityQuotaBases
	antigravityQuotaBases = []string{server.URL}
	t.Cleanup(func() { antigravityQuotaBases = previous })

	usage, err := fetchAntigravityLimits(t.Context(), map[string]any{"access_token": "token"})
	if err != nil || sawModels || len(usage.Windows) != 2 {
		t.Fatalf("usage=%+v err=%v sawModels=%v", usage, err, sawModels)
	}
	if usage.Windows[0].Kind != "gemini_5h" || usage.Windows[1].Kind != "claude_5h" {
		t.Fatalf("windows: %+v", usage.Windows)
	}
}

func TestFetchAntigravityLimitsKeepsSummaryWhenModelsFail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:retrieveUserQuotaSummary":
			w.Write([]byte(`{"groups":[{"buckets":[{"bucketId":"3p-5h","remainingFraction":0.4}]}]}`))
		case "/v1internal:fetchAvailableModels":
			http.Error(w, "no", http.StatusInternalServerError)
		case "/v1internal:loadCodeAssist":
			w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	previous := antigravityQuotaBases
	antigravityQuotaBases = []string{server.URL}
	t.Cleanup(func() { antigravityQuotaBases = previous })

	usage, err := fetchAntigravityLimits(t.Context(), map[string]any{"access_token": "token"})
	if err != nil || len(usage.Windows) != 1 || usage.Windows[0].Kind != "claude_5h" || usage.Windows[0].Used != 60 {
		t.Fatalf("usage=%+v err=%v", usage, err)
	}
}

func TestFetchAntigravityLimitsReportsNoWindowsWhenBothPathsFail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1internal:loadCodeAssist" {
			w.Write([]byte(`{}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	previous := antigravityQuotaBases
	antigravityQuotaBases = []string{server.URL}
	t.Cleanup(func() { antigravityQuotaBases = previous })

	usage, err := fetchAntigravityLimits(t.Context(), map[string]any{"access_token": "token"})
	if err == nil || err.Error() != "额度响应里没有可用的窗口" || len(usage.Windows) != 0 {
		t.Fatalf("usage=%+v err=%v", usage, err)
	}
}

func TestFetchAntigravityLimitsDoesNotFallBackOnServerError(t *testing.T) {
	var sawModels, sawQuota bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:fetchAvailableModels":
			sawModels = true
			http.NotFound(w, r)
		case "/v1internal:retrieveUserQuota":
			sawQuota = true
			http.NotFound(w, r)
		default:
			http.Error(w, "no", http.StatusInternalServerError)
		}
	}))
	defer server.Close()
	previous := antigravityQuotaBases
	antigravityQuotaBases = []string{server.URL}
	t.Cleanup(func() { antigravityQuotaBases = previous })

	usage, err := fetchAntigravityLimits(t.Context(), map[string]any{"access_token": "token"})
	if err == nil || err.Error() != "额度暂时读不到" || len(usage.Windows) != 0 || sawModels || sawQuota {
		t.Fatalf("usage=%+v err=%v sawModels=%v sawQuota=%v", usage, err, sawModels, sawQuota)
	}
}

func TestFetchAntigravityLimitsSendsProjectID(t *testing.T) {
	seen := ""
	var sawModels bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:retrieveUserQuotaSummary":
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) == nil {
				seen, _ = body["project"].(string)
			}
			w.Write([]byte(`{"groups":[{"buckets":[
				{"bucketId":"gemini-5h","remainingFraction":0.5},
				{"bucketId":"3p-5h","remainingFraction":0.5}
			]}]}`))
		case "/v1internal:fetchAvailableModels":
			sawModels = true
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	previous := antigravityQuotaBases
	antigravityQuotaBases = []string{server.URL}
	t.Cleanup(func() { antigravityQuotaBases = previous })

	usage, err := fetchAntigravityLimits(t.Context(), map[string]any{
		"access_token": "token", "project_id": "project-7",
	})
	if err != nil || seen != "project-7" || sawModels || len(usage.Windows) != 2 {
		t.Fatalf("usage=%+v err=%v project=%q sawModels=%v", usage, err, seen, sawModels)
	}
}

func TestFetchAntigravityLimitsDiscoversProject(t *testing.T) {
	seen := ""
	var sawAssist bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			sawAssist = true
			w.Write([]byte(`{"cloudaicompanionProject":"discovered-1"}`))
		case "/v1internal:retrieveUserQuotaSummary":
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) == nil {
				seen, _ = body["project"].(string)
			}
			w.Write([]byte(`{"groups":[{"displayName":"Gemini Models","buckets":[
				{"bucketId":"gemini-5h","remainingFraction":0.5}
			]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	previous := antigravityQuotaBases
	antigravityQuotaBases = []string{server.URL}
	t.Cleanup(func() { antigravityQuotaBases = previous })

	usage, err := fetchAntigravityLimits(t.Context(), map[string]any{"access_token": "token"})
	if err != nil || !sawAssist || seen != "discovered-1" || len(usage.Windows) != 1 {
		t.Fatalf("usage=%+v err=%v assist=%v project=%q", usage, err, sawAssist, seen)
	}
}

func TestFetchAntigravityLimitsReadsGeminiWeekly(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1internal:retrieveUserQuotaSummary" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"response":{"groups":[
			{"displayName":"Gemini Models","buckets":[
				{"bucketId":"gemini-weekly","displayName":"Weekly Limit","remaining":{"remainingFraction":0.82},"resetTime":"2099-09-11T08:00:00Z"},
				{"bucketId":"gemini-5h","displayName":"Five Hour Limit","remaining":{"remainingFraction":0.91},"resetTime":"2099-09-04T13:00:00Z"}]},
			{"displayName":"Claude and GPT models","buckets":[
				{"bucketId":"3p-weekly","remaining":{"case":"remainingFraction","value":0.64}},
				{"bucketId":"3p-5h","remainingFraction":0.73}]}]}}`))
	}))
	defer server.Close()
	previous := antigravityQuotaBases
	antigravityQuotaBases = []string{server.URL}
	t.Cleanup(func() { antigravityQuotaBases = previous })

	usage, err := fetchAntigravityLimits(t.Context(), map[string]any{"access_token": "token", "project_id": "project-7"})
	if err != nil {
		t.Fatal(err)
	}
	want := []UsageWindow{
		{Kind: "gemini_5h", Used: 9, ResetsAt: "2099-09-04T13:00:00Z", DurationSeconds: antigravitySessionSeconds},
		{Kind: "gemini_weekly", Used: 18, ResetsAt: "2099-09-11T08:00:00Z", DurationSeconds: antigravityWeekSeconds},
		{Kind: "claude_5h", Used: 27, DurationSeconds: antigravitySessionSeconds},
		{Kind: "claude_weekly", Used: 36, DurationSeconds: antigravityWeekSeconds},
	}
	if len(usage.Windows) != len(want) {
		t.Fatalf("windows=%+v", usage.Windows)
	}
	for i := range want {
		if usage.Windows[i].Kind != want[i].Kind || math.Abs(usage.Windows[i].Used-want[i].Used) > 0.01 || usage.Windows[i].ResetsAt != want[i].ResetsAt {
			t.Fatalf("window %d: got %+v want %+v", i, usage.Windows[i], want[i])
		}
	}
}

func TestFetchAntigravityLimitsRefreshesRejectedToken(t *testing.T) {
	summaries := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			w.Write([]byte(`{"access_token":"fresh"}`))
		case "/v1internal:retrieveUserQuotaSummary":
			summaries++
			if r.Header.Get("Authorization") != "Bearer fresh" {
				http.Error(w, "no", http.StatusUnauthorized)
				return
			}
			w.Write([]byte(`{"groups":[{"buckets":[{"bucketId":"gemini-5h","remainingFraction":0.5}]}]}`))
		case "/v1internal:loadCodeAssist":
			w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	previousBases := antigravityQuotaBases
	previousToken := antigravityTokenEndpoint
	antigravityQuotaBases = []string{server.URL}
	antigravityTokenEndpoint = server.URL + "/token"
	t.Cleanup(func() {
		antigravityQuotaBases = previousBases
		antigravityTokenEndpoint = previousToken
	})

	usage, err := fetchAntigravityLimits(t.Context(), map[string]any{
		"access_token": "stale", "refresh_token": "refresh",
	})
	if err != nil || summaries != 2 || len(usage.Windows) != 1 || usage.Windows[0].Used != 50 {
		t.Fatalf("usage=%+v err=%v summaries=%d", usage, err, summaries)
	}
}
