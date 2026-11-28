package presets

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
)

//go:generate go run ./gen/catalog -out catalog.json.gz

// ErrNoModels means a preset has no built-in list and no catalog entry, so the
// caller must ask the vendor or the user for model ids.
var ErrNoModels = errors.New("这个预设没有内置模型清单")

// catalogSnapshot is the trimmed models.dev catalog, gzipped. Regenerate it
// with "go generate ./internal/presets" while online; building and testing
// never touch the network.
//
//go:embed catalog.json.gz
var catalogSnapshot []byte

// catalogFile is the snapshot's shape.
type catalogFile struct {
	Generated string                     `json:"generated"`
	Source    string                     `json:"source"`
	Providers map[string]catalogProvider `json:"providers"`
}

// catalogProvider is one models.dev provider, reduced to its chat models.
type catalogProvider struct {
	Models []catalogModel `json:"models"`
}

// catalogModel is one chat model id with its display name.
type catalogModel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var (
	catalogOnce   sync.Once
	catalogByKey  map[string][]string
	catalogLoadFn error
)

// loadCatalog decodes the embedded snapshot once.
func loadCatalog() (map[string][]string, error) {
	catalogOnce.Do(func() {
		catalogByKey, catalogLoadFn = decodeCatalog(catalogSnapshot)
	})
	return catalogByKey, catalogLoadFn
}

// decodeCatalog reads the gzipped snapshot into provider id to model ids.
func decodeCatalog(compressed []byte) (map[string][]string, error) {
	if len(compressed) == 0 {
		return nil, fmt.Errorf("内置模型快照为空")
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("内置模型快照无法解压: %w", err)
	}
	defer reader.Close()
	body, err := io.ReadAll(io.LimitReader(reader, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("内置模型快照无法读取: %w", err)
	}
	var file catalogFile
	if err := json.Unmarshal(body, &file); err != nil {
		return nil, fmt.Errorf("内置模型快照无法解析: %w", err)
	}
	out := make(map[string][]string, len(file.Providers))
	for key, provider := range file.Providers {
		ids := make([]string, 0, len(provider.Models))
		for _, model := range provider.Models {
			id := strings.TrimSpace(model.ID)
			if id != "" {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		if len(ids) > 0 {
			out[key] = ids
		}
	}
	return out, nil
}

// CatalogModels returns the chat model ids of the first catalog key that
// names any, following the variant's comma-separated fallback order.
func CatalogModels(catalog string) ([]string, error) {
	keys := catalogList(catalog)
	if len(keys) == 0 {
		return nil, ErrNoModels
	}
	byKey, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	for _, key := range keys {
		if ids := byKey[key]; len(ids) > 0 {
			return append([]string(nil), ids...), nil
		}
	}
	return nil, ErrNoModels
}

// InitialModels resolves the model list a preset starts on: its own static
// list first, then the embedded catalog. Both go through the preset's Only
// prefix filter.
func InitialModels(preset Preset, variantID string) ([]string, error) {
	variant, ok := preset.Variant(variantID)
	if !ok {
		return nil, fmt.Errorf("预设 %s 没有这个变体", preset.ID)
	}
	if models := FilterOnly(variant.Models, variant.Only); len(models) > 0 {
		return models, nil
	}
	models, err := CatalogModels(variant.Catalog)
	if err != nil {
		// A preset outside models.dev starts on the model ids its own model
		// list declares, with the lines they are served on.
		if ids := ModelIDs(preset.ID); len(ids) > 0 {
			return FilterOnly(ids, variant.Only), nil
		}
		return nil, err
	}
	models = FilterOnly(models, variant.Only)
	if len(models) == 0 {
		return nil, ErrNoModels
	}
	return models, nil
}

// FilterOnly keeps the ids carrying the prefix, trimmed, de-duplicated and
// sorted; an empty prefix keeps every id.
func FilterOnly(models []string, only string) []string {
	out := make([]string, 0, len(models))
	seen := make(map[string]struct{}, len(models))
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		if only != "" && !strings.HasPrefix(model, only) {
			continue
		}
		if _, ok := seen[model]; ok {
			continue
		}
		seen[model] = struct{}{}
		out = append(out, model)
	}
	sort.Strings(out)
	return out
}
