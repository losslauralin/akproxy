// Command endpoints regenerates the per-model line table the multi-line
// presets read: which wire endpoints a preset's upstream serves each of its
// model ids on.
//
// Run it with "go generate ./internal/presets" while online. It asks every
// preset that declares a ModelLinesSource for that model list, keeps each
// model id with its supported_endpoints, and writes the result gzipped next to
// lines.go. Tests and builds read the committed file and never the network.
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"akproxy/internal/presets"
)

// maxBody bounds one model list download.
const maxBody = 4 << 20

// listResponse is the shape of a vendor's own model list.
type listResponse struct {
	Data []struct {
		ID                 string   `json:"id"`
		SupportedEndpoints []string `json:"supported_endpoints"`
	} `json:"data"`
}

// snapshotFile is the shape written to endpoints.json.gz.
type snapshotFile struct {
	Generated string                      `json:"generated"`
	Source    string                      `json:"source"`
	Providers map[string]snapshotProvider `json:"providers"`
}

// snapshotProvider is one preset's model list.
type snapshotProvider struct {
	Models []snapshotModel `json:"models"`
}

// snapshotModel is one model id with the lines it is served on.
type snapshotModel struct {
	ID    string   `json:"id"`
	Lines []string `json:"lines"`
}

func main() {
	out := flag.String("out", "", "output file, endpoints.json.gz by default")
	flag.Parse()

	target := *out
	if target == "" {
		dir, err := os.Getwd()
		if err != nil {
			fail(err)
		}
		target = filepath.Join(dir, "endpoints.json.gz")
	}
	snapshot, err := collect()
	if err != nil {
		fail(err)
	}
	if err := write(target, snapshot); err != nil {
		fail(err)
	}
	fmt.Printf("wrote %s: %d presets, %d models\n", target, len(snapshot.Providers), countModels(snapshot))
}

// collect asks every preset that declares a model list source for its models.
func collect() (snapshotFile, error) {
	snapshot := snapshotFile{
		Generated: time.Now().UTC().Format(time.RFC3339),
		Providers: map[string]snapshotProvider{},
	}
	sources := make([]string, 0)
	for _, preset := range presets.All() {
		source := strings.TrimSpace(preset.ModelLinesSource)
		if source == "" {
			continue
		}
		body, err := fetch(source)
		if err != nil {
			return snapshotFile{}, fmt.Errorf("%s: %w", preset.ID, err)
		}
		models, err := trim(body)
		if err != nil {
			return snapshotFile{}, fmt.Errorf("%s: %w", preset.ID, err)
		}
		if len(models) == 0 {
			return snapshotFile{}, fmt.Errorf("%s 的模型列表没有可用的 supported_endpoints", preset.ID)
		}
		snapshot.Providers[preset.ID] = snapshotProvider{Models: models}
		sources = append(sources, source)
	}
	if len(snapshot.Providers) == 0 {
		return snapshotFile{}, fmt.Errorf("没有任何预设声明 ModelLinesSource")
	}
	snapshot.Source = strings.Join(sources, " ")
	return snapshot, nil
}

// trim keeps each model id with the known lines it declares.
func trim(body []byte) ([]snapshotModel, error) {
	var parsed listResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("模型列表无法解析: %w", err)
	}
	out := make([]snapshotModel, 0, len(parsed.Data))
	for _, entry := range parsed.Data {
		id := strings.TrimSpace(entry.ID)
		if id == "" {
			continue
		}
		lines := make([]string, 0, len(entry.SupportedEndpoints))
		seen := map[string]struct{}{}
		for _, line := range entry.SupportedEndpoints {
			line = strings.TrimSpace(line)
			if !presets.KnownLine(presets.Line(line)) {
				continue
			}
			if _, ok := seen[line]; ok {
				continue
			}
			seen[line] = struct{}{}
			lines = append(lines, line)
		}
		if len(lines) == 0 {
			continue
		}
		sort.Strings(lines)
		out = append(out, snapshotModel{ID: id, Lines: lines})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func fetch(url string) ([]byte, error) {
	client := &http.Client{Timeout: 60 * time.Second}
	response, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("下载模型列表失败: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载模型列表失败: HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("读取模型列表失败: %w", err)
	}
	return body, nil
}

func write(target string, snapshot snapshotFile) error {
	body, err := json.Marshal(snapshot)
	if err != nil {
		return fmt.Errorf("快照无法编码: %w", err)
	}
	var compressed bytes.Buffer
	gzipWriter := gzip.NewWriter(&compressed)
	if _, err := gzipWriter.Write(body); err != nil {
		return fmt.Errorf("快照无法压缩: %w", err)
	}
	if err := gzipWriter.Close(); err != nil {
		return fmt.Errorf("快照无法压缩: %w", err)
	}
	if err := os.WriteFile(target, compressed.Bytes(), 0o644); err != nil {
		return fmt.Errorf("快照无法写入: %w", err)
	}
	return nil
}

func countModels(snapshot snapshotFile) int {
	total := 0
	for _, provider := range snapshot.Providers {
		total += len(provider.Models)
	}
	return total
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
