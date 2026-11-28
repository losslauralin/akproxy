// Command catalog regenerates the trimmed models.dev snapshot the presets
// read models from.
//
// Run it with "go generate ./internal/presets" while online. It downloads
// models.dev's api.json, keeps the provider entries the preset registry names
// and, inside them, only chat models, then writes the result gzipped next to
// catalog.go. Tests and builds read the committed file and never the network.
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

const defaultSource = "https://models.dev/api.json"

// maxBody bounds the download; models.dev's api.json is a few megabytes.
const maxBody = 64 << 20

// sourceFile is the shape of models.dev's api.json, reduced to what is kept.
type sourceFile map[string]struct {
	Models map[string]struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"models"`
}

// snapshotFile is the shape written to catalog.json.gz.
type snapshotFile struct {
	Generated string                      `json:"generated"`
	Source    string                      `json:"source"`
	Providers map[string]snapshotProvider `json:"providers"`
}

// snapshotProvider is one kept provider.
type snapshotProvider struct {
	Models []snapshotModel `json:"models"`
}

// snapshotModel is one kept chat model.
type snapshotModel struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

func main() {
	source := flag.String("source", defaultSource, "models.dev api.json URL")
	out := flag.String("out", "", "output file, catalog.json.gz by default")
	flag.Parse()

	target := *out
	if target == "" {
		dir, err := os.Getwd()
		if err != nil {
			fail(err)
		}
		target = filepath.Join(dir, "catalog.json.gz")
	}
	body, err := fetch(*source)
	if err != nil {
		fail(err)
	}
	snapshot, err := trim(body, *source)
	if err != nil {
		fail(err)
	}
	if err := write(target, snapshot); err != nil {
		fail(err)
	}
	fmt.Printf("wrote %s: %d providers, %d models\n", target, len(snapshot.Providers), countModels(snapshot))
}

func fetch(url string) ([]byte, error) {
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("下载模型目录失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载模型目录失败: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("读取模型目录失败: %w", err)
	}
	return body, nil
}

// trim keeps the catalogs the registry names and their chat models only.
func trim(body []byte, source string) (snapshotFile, error) {
	var parsed sourceFile
	if err := json.Unmarshal(body, &parsed); err != nil {
		return snapshotFile{}, fmt.Errorf("模型目录无法解析: %w", err)
	}
	wanted := presets.CatalogKeys()
	snapshot := snapshotFile{
		Generated: time.Now().UTC().Format(time.RFC3339),
		Source:    source,
		Providers: make(map[string]snapshotProvider, len(wanted)),
	}
	missing := make([]string, 0)
	for _, key := range wanted {
		provider, ok := parsed[key]
		if !ok {
			missing = append(missing, key)
			continue
		}
		models := make([]snapshotModel, 0, len(provider.Models))
		for id, model := range provider.Models {
			if !isChat(model.Type) {
				continue
			}
			entry := snapshotModel{ID: model.ID, Name: model.Name}
			if entry.ID == "" {
				entry.ID = id
			}
			models = append(models, entry)
		}
		if len(models) == 0 {
			missing = append(missing, key)
			continue
		}
		sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
		snapshot.Providers[key] = snapshotProvider{Models: models}
	}
	if len(missing) > 0 {
		fmt.Fprintf(os.Stderr, "catalog keys with no chat models (left out): %s\n", strings.Join(missing, ", "))
	}
	if len(snapshot.Providers) == 0 {
		return snapshotFile{}, fmt.Errorf("模型目录里没有找到任何预设引用的目录")
	}
	return snapshot, nil
}

// isChat reports whether a models.dev entry is a chat model: the catalog marks
// transcription, speech, embedding, image, video and realtime models with a
// type, and leaves chat models untyped or marked "chat".
func isChat(kind string) bool {
	switch strings.TrimSpace(kind) {
	case "", "chat":
		return true
	default:
		return false
	}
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
