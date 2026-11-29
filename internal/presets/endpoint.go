package presets

import (
	"fmt"
	"net/url"
	"strings"
)

// NormalizeBaseURL checks an endpoint the user typed and returns it in the form
// written to config.yaml: trimmed, without a trailing slash, a query or a
// fragment.
//
// http and https are both accepted, including loopback and private addresses: a
// gateway on the local network is the ordinary case for this app. A URL that
// carries credentials is refused, because config.yaml keeps the key in its own
// field and never in the address.
func NormalizeBaseURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("请填写端点地址")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("端点地址无法解析: %w", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("端点地址需要以 http:// 或 https:// 开头")
	}
	if parsed.Hostname() == "" {
		return "", fmt.Errorf("端点地址缺少主机名")
	}
	if parsed.User != nil {
		return "", fmt.Errorf("端点地址不能包含用户名或密码")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" || parsed.ForceQuery {
		return "", fmt.Errorf("端点地址不能带查询参数或片段")
	}
	parsed.Scheme = scheme
	return strings.TrimRight(parsed.String(), "/"), nil
}
