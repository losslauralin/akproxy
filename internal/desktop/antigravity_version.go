package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 上游按 User-Agent 里的版本段决定配额视图回哪些池：实测门槛是 2.8.0，达到才有两个池
// （gemini-5h + gemini-weekly / 3p-5h + 3p-weekly），低于它只有非 Gemini 池。
// 版本号取自 Antigravity 官方 changelog 的 rel-ide-x.y.z，按数值取最大，不依赖页面顺序。
const (
	// 尾段不参与判断，只保留客户端身份信息。
	antigravityUserAgentTail  = " (aidev_client; os_type=linux; arch=amd64; cl=963137146)"
	antigravityUserAgentBare  = "antigravity"
	antigravityVersionTTL     = 12 * time.Hour
	antigravityVersionRetry   = 5 * time.Minute
	antigravityVersionTimeout = 5 * time.Second
	antigravityChangelogLimit = 8 << 20
)

var (
	antigravityChangelogEndpoint = "https://antigravity.google/docs/changelog"
	// 测试替换成临时路径；返回空串表示只用内存缓存。
	antigravityVersionCachePath = func() string {
		paths, err := Resolve()
		if err != nil {
			return ""
		}
		return filepath.Join(paths.Root, "antigravity-version.json")
	}
	antigravityVersionPattern = regexp.MustCompile(`rel-ide-(\d+)\.(\d+)\.(\d+)`)
)

// 版本只用来拼 User-Agent，解析不到就发裸 antigravity：宁可只显示上游给的池，也不编造版本号。
type antigravityVersionStamp struct {
	Version   string    `json:"version"`
	FetchedAt time.Time `json:"fetchedAt"`
}

type antigravityVersionStore struct {
	mu       sync.Mutex
	stamp    antigravityVersionStamp
	loaded   bool
	failedAt time.Time
}

var antigravityVersions = &antigravityVersionStore{}

// antigravityUserAgent 返回每个 Cloud Code 请求带的 User-Agent。
func antigravityUserAgent(ctx context.Context) string {
	version := antigravityVersions.clientVersion(ctx)
	if version == "" {
		return antigravityUserAgentBare
	}
	return "antigravity/hub/" + version + antigravityUserAgentTail
}

// clientVersion 优先用 TTL 内的缓存；过期或没有缓存时才抓 changelog。
// 抓取失败时用缓存里的任何版本，不论多旧，失败后一小段时间内也不再重试：
// 一次网络故障不该让额度读取每次都等超时，更不该让 Gemini 池整块消失。
func (s *antigravityVersionStore) clientVersion(ctx context.Context) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loaded {
		s.loaded = true
		s.stamp = readAntigravityVersionCache()
	}
	fresh := s.stamp.Version != "" && time.Since(s.stamp.FetchedAt) < antigravityVersionTTL
	if fresh {
		return s.stamp.Version
	}
	if !s.failedAt.IsZero() && time.Since(s.failedAt) < antigravityVersionRetry {
		return s.stamp.Version
	}
	version, err := fetchAntigravityChangelogVersion(ctx)
	if err != nil || version == "" {
		s.failedAt = time.Now()
		return s.stamp.Version
	}
	s.failedAt = time.Time{}
	s.stamp = antigravityVersionStamp{Version: version, FetchedAt: time.Now()}
	writeAntigravityVersionCache(s.stamp)
	return s.stamp.Version
}

func fetchAntigravityChangelogVersion(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, antigravityVersionTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, antigravityChangelogEndpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "text/html")
	client := &http.Client{Timeout: antigravityVersionTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("changelog 返回 %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, antigravityChangelogLimit))
	if err != nil {
		return "", err
	}
	return parseAntigravityChangelogVersion(string(body)), nil
}

// parseAntigravityChangelogVersion 取页面里最大的 rel-ide-x.y.z，按数值比较。
func parseAntigravityChangelogVersion(body string) string {
	best := ""
	var bestParts [3]int
	for _, match := range antigravityVersionPattern.FindAllStringSubmatch(body, -1) {
		var parts [3]int
		valid := true
		for i := 0; i < 3; i++ {
			value, err := strconv.Atoi(match[i+1])
			if err != nil {
				valid = false
				break
			}
			parts[i] = value
		}
		if !valid {
			continue
		}
		if best == "" || newerVersion(parts, bestParts) {
			best, bestParts = strings.TrimSpace(match[0][len("rel-ide-"):]), parts
		}
	}
	return best
}

func newerVersion(a, b [3]int) bool {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func readAntigravityVersionCache() antigravityVersionStamp {
	path := antigravityVersionCachePath()
	if path == "" {
		return antigravityVersionStamp{}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return antigravityVersionStamp{}
	}
	var stamp antigravityVersionStamp
	if json.Unmarshal(raw, &stamp) != nil || stamp.Version == "" {
		return antigravityVersionStamp{}
	}
	return stamp
}

func writeAntigravityVersionCache(stamp antigravityVersionStamp) {
	path := antigravityVersionCachePath()
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	raw, err := json.Marshal(stamp)
	if err != nil {
		return
	}
	_ = os.WriteFile(path, raw, 0o600)
}
