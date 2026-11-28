package presets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Protocol is how a vendor is asked for its model list.
type Protocol string

const (
	// ProtocolOpenAI asks GET <base-url>/models with a Bearer token.
	ProtocolOpenAI Protocol = "openai"
	// ProtocolAnthropic asks GET <base-url>/v1/models with x-api-key.
	ProtocolAnthropic Protocol = "anthropic"
)

// ErrNoList means the variant serves no model list endpoint.
var ErrNoList = errors.New("这个套餐不提供在线模型列表，请使用内置列表或手动增删")

// ErrEmptyList means the vendor answered with no usable model id.
var ErrEmptyList = errors.New("上游没有返回可用的模型")

// StatusError is a non-200 answer from a vendor's model list endpoint.
type StatusError struct {
	// Code is the HTTP status.
	Code int
}

// Error names the status without echoing the request or its key.
func (e *StatusError) Error() string {
	return fmt.Sprintf("模型列表请求失败: HTTP %d", e.Code)
}

// DefaultTimeout bounds one model list request.
const DefaultTimeout = 15 * time.Second

// MaxBody bounds one model list response.
const MaxBody = 4 << 20

// AnthropicVersion is the API version header Anthropic's list requires.
const AnthropicVersion = "2023-06-01"

// Client asks a vendor for its models. It never sends the key anywhere but
// the preset's own endpoint and never repeats it in an error.
type Client struct {
	// HTTP is the transport; nil uses http.DefaultTransport.
	HTTP http.RoundTripper
	// Timeout bounds the request; zero uses DefaultTimeout.
	Timeout time.Duration
}

// listResponse is the shared shape of both vendors' model lists. A vendor that
// serves several wire endpoints also says which of them each model is on.
type listResponse struct {
	Data []struct {
		ID                 string   `json:"id"`
		SupportedEndpoints []string `json:"supported_endpoints"`
	} `json:"data"`
}

// ModelEntry is one model id of a vendor's list with the lines it declares.
type ModelEntry struct {
	// ID is the upstream model name.
	ID string
	// Lines are the wire endpoints the vendor serves this model on, clean and
	// sorted. Empty when the vendor's list does not say.
	Lines []Line
}

// Models fetches a variant's model list with this key and applies the
// variant's Only prefix filter.
func (c Client) Models(ctx context.Context, protocol Protocol, variant Variant, baseURL, apiKey, proxyURL string) ([]string, error) {
	entries, err := c.Entries(ctx, protocol, variant, baseURL, apiKey, proxyURL)
	if err != nil {
		return nil, err
	}
	models := make([]string, 0, len(entries))
	for _, entry := range entries {
		models = append(models, entry.ID)
	}
	return models, nil
}

// Entries fetches a variant's model list with the lines each model declares,
// applying the variant's Only prefix filter.
func (c Client) Entries(ctx context.Context, protocol Protocol, variant Variant, baseURL, apiKey, proxyURL string) ([]ModelEntry, error) {
	if variant.NoList {
		return nil, ErrNoList
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, fmt.Errorf("要先用一把 API key")
	}
	target, err := listURL(protocol, baseURL)
	if err != nil {
		return nil, err
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("模型列表请求无法创建: %w", err)
	}
	switch protocol {
	case ProtocolAnthropic:
		request.Header.Set("x-api-key", apiKey)
		request.Header.Set("anthropic-version", AnthropicVersion)
	default:
		request.Header.Set("Authorization", "Bearer "+apiKey)
	}
	request.Header.Set("Accept", "application/json")

	client := &http.Client{Transport: c.transport(proxyURL)}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("模型列表请求失败: %w", redact(err, apiKey))
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, &StatusError{Code: response.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, MaxBody))
	if err != nil {
		return nil, fmt.Errorf("模型列表无法读取: %w", redact(err, apiKey))
	}
	var parsed listResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("模型列表无法解析: %w", err)
	}
	entries := make([]ModelEntry, 0, len(parsed.Data))
	seen := make(map[string]struct{}, len(parsed.Data))
	for _, raw := range parsed.Data {
		id := strings.TrimSpace(raw.ID)
		if id == "" || !strings.HasPrefix(id, variant.Only) {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		lines := make([]Line, 0, len(raw.SupportedEndpoints))
		for _, line := range raw.SupportedEndpoints {
			lines = append(lines, Line(line))
		}
		entries = append(entries, ModelEntry{ID: id, Lines: cleanLines(lines)})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	if len(entries) == 0 {
		return nil, ErrEmptyList
	}
	return entries, nil
}

// transport returns the round tripper to use, honouring the config's proxy.
func (c Client) transport(proxyURL string) http.RoundTripper {
	proxyURL = strings.TrimSpace(proxyURL)
	if proxyURL == "" {
		if c.HTTP != nil {
			return c.HTTP
		}
		return http.DefaultTransport
	}
	parsed, err := url.Parse(proxyURL)
	if err != nil {
		if c.HTTP != nil {
			return c.HTTP
		}
		return http.DefaultTransport
	}
	return &http.Transport{Proxy: http.ProxyURL(parsed)}
}

// listURL joins the variant's endpoint with its list path.
func listURL(protocol Protocol, baseURL string) (string, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return "", fmt.Errorf("预设端点为空")
	}
	switch protocol {
	case ProtocolAnthropic:
		return baseURL + "/v1/models", nil
	case ProtocolOpenAI:
		return baseURL + "/models", nil
	default:
		return "", fmt.Errorf("未知的模型列表协议")
	}
}

// redact replaces the key inside an error so no log or toast shows it.
func redact(err error, apiKey string) error {
	if err == nil || apiKey == "" {
		return err
	}
	message := err.Error()
	if !strings.Contains(message, apiKey) {
		return err
	}
	return errors.New(strings.ReplaceAll(message, apiKey, "***"))
}
