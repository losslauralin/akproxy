package desktop

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 测试绝不访问真实的 changelog：默认端点指向一个立刻连不上的地址，磁盘缓存也不落用户目录。
func TestMain(m *testing.M) {
	antigravityChangelogEndpoint = "http://127.0.0.1:1/changelog"
	antigravityVersionCachePath = func() string { return "" }
	os.Exit(m.Run())
}

// resetAntigravityVersion 清掉内存缓存，把端点换成测试服务器，缓存文件放到 dir（空串表示不用磁盘缓存）。
func resetAntigravityVersion(t *testing.T, endpoint, dir string) {
	t.Helper()
	previousStore, previousEndpoint, previousPath := antigravityVersions, antigravityChangelogEndpoint, antigravityVersionCachePath
	antigravityVersions = &antigravityVersionStore{}
	antigravityChangelogEndpoint = endpoint
	antigravityVersionCachePath = func() string {
		if dir == "" {
			return ""
		}
		return filepath.Join(dir, "antigravity-version.json")
	}
	t.Cleanup(func() {
		antigravityVersions = previousStore
		antigravityChangelogEndpoint = previousEndpoint
		antigravityVersionCachePath = previousPath
	})
}

func changelogServer(t *testing.T, page string, calls *int) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls != nil {
			*calls++
		}
		w.Write([]byte(page))
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestParseAntigravityChangelogVersionPicksHighestNumber(t *testing.T) {
	// 页面顺序不可靠，按数值比较：2.10.0 大于 2.9.0。
	page := `<a href="rel-ide-2.5.0">2.5.0</a>
		<a href="rel-ide-2.10.0">2.10.0</a>
		<a href="rel-ide-1.5.13">1.5.13</a>
		<a href="rel-ide-2.8.1">2.8.1</a>
		<a href="rel-ide-2.9.0">2.9.0</a>`
	if got := parseAntigravityChangelogVersion(page); got != "2.10.0" {
		t.Fatalf("version=%q", got)
	}
	if got := parseAntigravityChangelogVersion("<p>没有版本号</p>"); got != "" {
		t.Fatalf("version=%q", got)
	}
}

func TestAntigravityUserAgentUsesChangelogVersion(t *testing.T) {
	var calls int
	endpoint := changelogServer(t, `<a href="rel-ide-2.7.0">2.7.0</a><a href="rel-ide-2.8.0">2.8.0</a>`, &calls)
	resetAntigravityVersion(t, endpoint, t.TempDir())

	want := "antigravity/hub/2.8.0" + antigravityUserAgentTail
	if got := antigravityUserAgent(context.Background()); got != want {
		t.Fatalf("user agent=%q want %q", got, want)
	}
	// TTL 内第二次调用不再抓页面，也不改结果。
	if got := antigravityUserAgent(context.Background()); got != want || calls != 1 {
		t.Fatalf("user agent=%q calls=%d", got, calls)
	}
}

func TestAntigravityUserAgentFallsBackToStaleCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "antigravity-version.json")
	expired := antigravityVersionStamp{Version: "2.9.0", FetchedAt: time.Now().Add(-90 * 24 * time.Hour)}
	raw, err := json.Marshal(expired)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	// 抓取失败（404），缓存已过期也照用。
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusInternalServerError)
	}))
	defer failing.Close()
	resetAntigravityVersion(t, failing.URL, dir)

	if got := antigravityUserAgent(context.Background()); got != "antigravity/hub/2.9.0"+antigravityUserAgentTail {
		t.Fatalf("user agent=%q", got)
	}
}

func TestAntigravityUserAgentWithoutCacheIsBare(t *testing.T) {
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusInternalServerError)
	}))
	defer failing.Close()
	resetAntigravityVersion(t, failing.URL, t.TempDir())

	if got := antigravityUserAgent(context.Background()); got != "antigravity" {
		t.Fatalf("user agent=%q", got)
	}
}

func TestAntigravityVersionCacheWritten(t *testing.T) {
	var calls int
	endpoint := changelogServer(t, `<a href="rel-ide-2.8.0">2.8.0</a>`, &calls)
	dir := t.TempDir()
	resetAntigravityVersion(t, endpoint, dir)
	antigravityUserAgent(context.Background())

	path := filepath.Join(dir, "antigravity-version.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat cache: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("cache mode=%o", mode)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read cache: %v", err)
	}
	var stamp antigravityVersionStamp
	if json.Unmarshal(raw, &stamp) != nil || stamp.Version != "2.8.0" || stamp.FetchedAt.IsZero() {
		t.Fatalf("cache=%s", raw)
	}
}
