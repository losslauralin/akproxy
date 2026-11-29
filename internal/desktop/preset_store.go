package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"akproxy/internal/presets"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/config"
)

// presetNamePrefix marks the openai-compatibility entries this app owns. A
// hand-written entry never carries it, so the two never mix.
const presetNamePrefix = "akproxy-preset:"

// presetIndexFileName is the app-owned attribution index for the partitions
// that have no name field of their own (claude-api-key). It sits beside
// config.yaml so it travels with the app's own data directory.
const presetIndexFileName = "presets.json"

// presetIndexVersion is the index's on-disk shape.
const presetIndexVersion = 1

// PresetCard is one preset the API key page manages. A preset that also
// writes a native partition holds the models of every partition it writes in
// one list; the line table says which partition each model belongs to.
type PresetCard struct {
	PresetID  string   `json:"presetId"`
	VariantID string   `json:"variantId"`
	BaseURL   string   `json:"baseUrl"`
	APIKeys   []string `json:"apiKeys"`
	Models    []string `json:"models"`
	// ModelLines is the per-model line table the card was read with: which
	// wire endpoints the upstream serves each model on. The page passes it
	// back unchanged; SavePreset stores it and drops what the card no longer
	// holds.
	ModelLines map[string][]presets.Line `json:"modelLines,omitempty"`
}

// PresetInfo is one picker row.
type PresetInfo struct {
	PresetID  string              `json:"presetId"`
	Name      string              `json:"name"`
	Group     presets.Group       `json:"group"`
	Partition presets.Partition   `json:"partition"`
	Variants  []PresetVariantInfo `json:"variants"`
	// ExtraRoutes are the further partitions the preset writes on base URLs
	// of its own, beside the variants above.
	ExtraRoutes []PresetRouteInfo `json:"extraRoutes,omitempty"`
	// UserURL marks the preset whose endpoint the user types: the page shows an
	// address field instead of the read-only endpoint.
	UserURL bool `json:"userUrl"`
}

// PresetRouteInfo is one endpoint a preset writes, with its partition.
type PresetRouteInfo struct {
	Partition presets.Partition `json:"partition"`
	BaseURL   string            `json:"baseUrl"`
	Lines     []presets.Line    `json:"lines"`
}

// PresetVariantInfo is one fixed endpoint of a picker row.
type PresetVariantInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	BaseURL string `json:"baseUrl"`
	NoList  bool   `json:"noList"`
	Only    string `json:"only,omitempty"`
}

// PresetAttribution records which keys of one native partition belong to a
// preset, so the page never shows or deletes a hand-written entry.
type PresetAttribution struct {
	Partition presets.Partition `json:"partition"`
	VariantID string            `json:"variantId,omitempty"`
	APIKeys   []string          `json:"apiKeys"`
}

// PresetIndex is presets.json: the native partitions' attribution records,
// and the per-model line tables the page last refreshed. Both belong to the
// app alone; config.yaml stays the only source of credentials.
type PresetIndex struct {
	Version int                          `json:"version"`
	Presets map[string]PresetAttribution `json:"presets"`
	// ModelLines holds each preset's refreshed line tables, keyed by preset id
	// and then by model id. It survives removing a preset's entries, so a
	// refreshed model set is not lost when every messages-only model is gone.
	ModelLines map[string]map[string][]presets.Line `json:"modelLines,omitempty"`
}

// newPresetIndex is an empty index.
func newPresetIndex() PresetIndex {
	return PresetIndex{
		Version:    presetIndexVersion,
		Presets:    map[string]PresetAttribution{},
		ModelLines: map[string]map[string][]presets.Line{},
	}
}

// ReadPresetIndex loads presets.json. A missing or damaged file yields an
// empty index: the app then owns nothing in the native partitions and leaves
// every entry in config.yaml alone.
func ReadPresetIndex(root string) PresetIndex {
	index := newPresetIndex()
	body, err := os.ReadFile(filepath.Join(root, presetIndexFileName))
	if err != nil {
		return index
	}
	var parsed PresetIndex
	if err := json.Unmarshal(body, &parsed); err != nil {
		return index
	}
	index.Version = presetIndexVersion
	for id, entry := range parsed.Presets {
		if _, ok := presets.Lookup(id); !ok {
			continue
		}
		keys := nonEmpty(entry.APIKeys)
		if len(keys) == 0 {
			continue
		}
		index.Presets[id] = PresetAttribution{Partition: entry.Partition, VariantID: entry.VariantID, APIKeys: keys}
	}
	for id, table := range parsed.ModelLines {
		if _, ok := presets.Lookup(id); !ok {
			continue
		}
		cleaned := make(map[string][]presets.Line, len(table))
		for model, lines := range table {
			model = strings.TrimSpace(model)
			if model == "" || len(lines) == 0 {
				continue
			}
			cleaned[model] = append([]presets.Line(nil), lines...)
		}
		if len(cleaned) > 0 {
			index.ModelLines[id] = cleaned
		}
	}
	return index
}

// WritePresetIndex saves presets.json with owner-only permissions.
func WritePresetIndex(root string, index PresetIndex) error {
	out := newPresetIndex()
	for id, entry := range index.Presets {
		keys := nonEmpty(entry.APIKeys)
		if len(keys) == 0 {
			continue
		}
		entry.APIKeys = keys
		out.Presets[id] = entry
	}
	for id, table := range index.ModelLines {
		cleaned := make(map[string][]presets.Line, len(table))
		for model, lines := range table {
			model = strings.TrimSpace(model)
			if model == "" || len(lines) == 0 {
				continue
			}
			cleaned[model] = append([]presets.Line(nil), lines...)
		}
		if len(cleaned) > 0 {
			out.ModelLines[id] = cleaned
		}
	}
	body, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("归属索引无法编码: %w", err)
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("归属索引无法保存: %w", err)
	}
	path := filepath.Join(root, presetIndexFileName)
	if err := os.WriteFile(path, append(body, '\n'), 0o600); err != nil {
		return fmt.Errorf("归属索引无法保存: %w", err)
	}
	return nil
}

// presetEntryName is the openai-compatibility name a preset is written under.
func presetEntryName(presetID string) string { return presetNamePrefix + presetID }

// ownedPresetID reports the preset a config.yaml entry belongs to.
func ownedPresetID(name string) (string, bool) {
	if !strings.HasPrefix(name, presetNamePrefix) {
		return "", false
	}
	id := strings.TrimPrefix(name, presetNamePrefix)
	if _, ok := presets.Lookup(id); !ok {
		return "", false
	}
	return id, true
}

// presetCatalog lists the registry for the picker.
func presetCatalog() []PresetInfo {
	all := presets.All()
	out := make([]PresetInfo, 0, len(all))
	for _, preset := range all {
		variants := make([]PresetVariantInfo, 0, len(preset.Variants))
		for _, variant := range preset.Variants {
			variants = append(variants, PresetVariantInfo{
				ID:      variant.ID,
				Name:    variant.Name,
				BaseURL: variant.BaseURL,
				NoList:  variant.NoList,
				Only:    variant.Only,
			})
		}
		extra := make([]PresetRouteInfo, 0, len(preset.ExtraRoutes))
		for _, route := range preset.ExtraRoutes {
			extra = append(extra, PresetRouteInfo{
				Partition: route.Partition,
				BaseURL:   route.BaseURL,
				Lines:     route.Lines,
			})
		}
		out = append(out, PresetInfo{
			PresetID:    preset.ID,
			Name:        preset.Name,
			Group:       preset.Group,
			Partition:   preset.Partition,
			Variants:    variants,
			ExtraRoutes: extra,
			UserURL:     preset.UserURL,
		})
	}
	return out
}

// ReadPresetCards returns only the cards this app owns, in registry order.
func ReadPresetCards(cfg *config.Config, index PresetIndex) []PresetCard {
	if cfg == nil {
		return nil
	}
	out := make([]PresetCard, 0)
	for _, preset := range presets.All() {
		if card, ok := readPresetCard(cfg, index, preset); ok {
			out = append(out, card)
		}
	}
	return out
}

// readPresetCard reads one preset's entries. A preset that also writes a
// native partition is read from both: its card lists every model the preset
// writes, and its line table says which partition each model belongs to.
func readPresetCard(cfg *config.Config, index PresetIndex, preset presets.Preset) (PresetCard, bool) {
	if preset.Partition == presets.PartitionClaude {
		return nativeCard(cfg, index, preset)
	}
	card, ok := openAICard(cfg, preset)
	if !ok {
		return PresetCard{}, false
	}
	if _, dual := preset.ExtraRoute(presets.PartitionClaude); dual {
		models := append(append([]string(nil), card.Models...), nativeModels(cfg, index, preset)...)
		card.Models = presets.FilterOnly(models, "")
	}
	card.ModelLines = cardLineTable(preset.ID, index, card.Models)
	return card, true
}

// nativeModels lists the models the index attributes to this preset in the
// native partition.
func nativeModels(cfg *config.Config, index PresetIndex, preset presets.Preset) []string {
	entry, ok := index.Presets[preset.ID]
	if !ok {
		return nil
	}
	owned := make(map[string]struct{}, len(entry.APIKeys))
	for _, key := range entry.APIKeys {
		owned[key] = struct{}{}
	}
	models := make([]string, 0)
	for _, key := range cfg.ClaudeKey {
		if _, ok := owned[key.APIKey]; !ok {
			continue
		}
		for _, model := range key.Models {
			if name := strings.TrimSpace(model.Name); name != "" {
				models = append(models, name)
			}
		}
	}
	return models
}

// cardLineTable is the line table a card carries: the app's stored table laid
// over the built-in snapshot, limited to the models the card holds.
func cardLineTable(presetID string, index PresetIndex, models []string) map[string][]presets.Line {
	table := presets.MergeModelLines(presetID, index.ModelLines[presetID])
	out := make(map[string][]presets.Line, len(models))
	for _, model := range models {
		if lines, ok := table[model]; ok && len(lines) > 0 {
			out[model] = lines
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// mergeLineTables lays the card's table over the index's.
func mergeLineTables(stored, fromCard map[string][]presets.Line) map[string][]presets.Line {
	if len(stored) == 0 && len(fromCard) == 0 {
		return nil
	}
	out := make(map[string][]presets.Line, len(stored)+len(fromCard))
	for model, lines := range stored {
		out[model] = lines
	}
	for model, lines := range fromCard {
		out[model] = lines
	}
	return out
}

// storePresetLines records the line table the card's models were split with,
// dropping every model the card no longer holds.
func storePresetLines(index *PresetIndex, presetID string, table map[string][]presets.Line, models []string) {
	kept := make(map[string][]presets.Line, len(models))
	for _, model := range models {
		if lines, ok := table[model]; ok && len(lines) > 0 {
			kept[model] = lines
		}
	}
	if len(kept) == 0 {
		delete(index.ModelLines, presetID)
		return
	}
	if index.ModelLines == nil {
		index.ModelLines = map[string]map[string][]presets.Line{}
	}
	index.ModelLines[presetID] = kept
}

// openAICard reads one preset's openai-compatibility entry.
func openAICard(cfg *config.Config, preset presets.Preset) (PresetCard, bool) {
	for _, item := range cfg.OpenAICompatibility {
		if item.Name != presetEntryName(preset.ID) {
			continue
		}
		keys := make([]string, 0, len(item.APIKeyEntries))
		for _, entry := range item.APIKeyEntries {
			if key := strings.TrimSpace(entry.APIKey); key != "" {
				keys = append(keys, key)
			}
		}
		models := make([]string, 0, len(item.Models))
		for _, model := range item.Models {
			if name := strings.TrimSpace(model.Name); name != "" {
				models = append(models, name)
			}
		}
		variantID := ""
		if variant, ok := preset.VariantForURL(item.BaseURL); ok {
			variantID = variant.ID
		}
		return PresetCard{PresetID: preset.ID, VariantID: variantID, BaseURL: item.BaseURL, APIKeys: keys, Models: models}, true
	}
	return PresetCard{}, false
}

// nativeCard reads one preset's entries out of a partition without a name
// field, using the attribution index to tell its keys from hand-written ones.
func nativeCard(cfg *config.Config, index PresetIndex, preset presets.Preset) (PresetCard, bool) {
	entry, ok := index.Presets[preset.ID]
	if !ok {
		return PresetCard{}, false
	}
	owned := map[string]struct{}{}
	for _, key := range entry.APIKeys {
		owned[key] = struct{}{}
	}
	keys := make([]string, 0, len(entry.APIKeys))
	models := make([]string, 0)
	baseURL := ""
	for _, key := range cfg.ClaudeKey {
		if _, ok := owned[key.APIKey]; !ok {
			continue
		}
		keys = append(keys, key.APIKey)
		if baseURL == "" {
			baseURL = key.BaseURL
		}
		if len(models) == 0 {
			for _, model := range key.Models {
				if name := strings.TrimSpace(model.Name); name != "" {
					models = append(models, name)
				}
			}
		}
	}
	if len(keys) == 0 {
		return PresetCard{}, false
	}
	return PresetCard{PresetID: preset.ID, VariantID: entry.VariantID, BaseURL: baseURL, APIKeys: keys, Models: models}, true
}

// ApplyPresetCard writes one card into cfg and keeps the index in step. An
// empty key list removes the preset's entries.
func ApplyPresetCard(cfg *config.Config, index *PresetIndex, card PresetCard) error {
	if cfg == nil {
		return fmt.Errorf("没有配置")
	}
	preset, ok := presets.Lookup(strings.TrimSpace(card.PresetID))
	if !ok {
		return fmt.Errorf("没有这个预设")
	}
	variant, ok := preset.Variant(strings.TrimSpace(card.VariantID))
	if !ok {
		return fmt.Errorf("这个预设没有所选变体")
	}
	keys, err := presetKeys(card.APIKeys)
	if err != nil {
		return err
	}
	// A preset whose endpoint the user types takes the address from the card.
	// Removing the last key skips the check, so a card with a bad address can
	// always be deleted.
	if preset.UserURL {
		if len(keys) > 0 {
			typed, err := preset.Endpoint(variant, card.BaseURL)
			if err != nil {
				return err
			}
			variant.BaseURL = typed
		} else {
			variant.BaseURL = ""
		}
	}
	models := presets.FilterOnly(card.Models, "")
	table := presets.MergeModelLines(preset.ID, mergeLineTables(index.ModelLines[preset.ID], card.ModelLines))
	if preset.Partition == presets.PartitionClaude {
		if len(keys) > 0 && len(models) == 0 {
			return fmt.Errorf("原生预设至少要保留一个模型")
		}
		if err := applyNativePreset(cfg, index, preset, variant.BaseURL, variant.ID, keys, models); err != nil {
			return err
		}
		storePresetLines(index, preset.ID, table, models)
		return nil
	}
	// A preset with a native route writes the models that line serves into
	// that partition and everything else into its primary one. The two sets
	// never overlap: a model on several lines stays on the primary route, so
	// no model is registered twice.
	primaryModels := models
	route, dual := preset.ExtraRoute(presets.PartitionClaude)
	var nativeOnly []string
	if dual {
		nativeOnly, primaryModels = presets.SplitByLines(models, table, route.Lines)
	}
	if len(keys) > 0 && len(primaryModels) == 0 {
		return fmt.Errorf("OpenAI 兼容预设至少要保留一个模型")
	}
	applyOpenAIPreset(cfg, preset, variant, keys, primaryModels)
	if dual {
		if err := applyNativePreset(cfg, index, preset, route.BaseURL, variant.ID, keys, nativeOnly); err != nil {
			return err
		}
	}
	storePresetLines(index, preset.ID, table, models)
	return nil
}

// applyOpenAIPreset replaces this preset's own entry and leaves every other
// openai-compatibility entry where it was.
func applyOpenAIPreset(cfg *config.Config, preset presets.Preset, variant presets.Variant, keys []string, models []string) {
	name := presetEntryName(preset.ID)
	out := make([]config.OpenAICompatibility, 0, len(cfg.OpenAICompatibility)+1)
	replaced := false
	for _, item := range cfg.OpenAICompatibility {
		if item.Name != name {
			out = append(out, item)
			continue
		}
		if replaced || len(keys) == 0 {
			// A second entry of ours, or a preset losing its last key.
			continue
		}
		item.BaseURL = variant.BaseURL
		item.APIKeyEntries = mergePresetKeys(item.APIKeyEntries, keys)
		item.Models = mergePresetModels(item.Models, models)
		out = append(out, item)
		replaced = true
	}
	if len(keys) > 0 && !replaced {
		out = append(out, config.OpenAICompatibility{
			Name:          name,
			BaseURL:       variant.BaseURL,
			APIKeyEntries: mergePresetKeys(nil, keys),
			Models:        mergePresetModels(nil, models),
		})
	}
	cfg.OpenAICompatibility = out
}

// applyNativePreset replaces only the keys the index attributes to this
// preset and leaves every hand-written entry untouched.
func applyNativePreset(cfg *config.Config, index *PresetIndex, preset presets.Preset, baseURL, variantID string, keys, models []string) error {
	previous := index.Presets[preset.ID]
	owned := map[string]struct{}{}
	for _, key := range previous.APIKeys {
		owned[key] = struct{}{}
	}
	existing := map[string]config.ClaudeKey{}
	out := make([]config.ClaudeKey, 0, len(cfg.ClaudeKey)+len(keys))
	for _, entry := range cfg.ClaudeKey {
		existing[entry.APIKey] = entry
		if _, ok := owned[entry.APIKey]; ok {
			continue
		}
		out = append(out, entry)
	}
	for _, key := range keys {
		if len(models) == 0 {
			break
		}
		if _, ours := owned[key]; !ours && nativeKeyExists(cfg, key) {
			return fmt.Errorf("这把密钥已在配置中手动存在，本页不会接管它")
		}
		entry := existing[key]
		entry.APIKey = key
		entry.BaseURL = baseURL
		if err := setClaudeModels(&entry, models); err != nil {
			return err
		}
		out = append(out, entry)
	}
	cfg.ClaudeKey = out
	if len(keys) == 0 || len(models) == 0 {
		// No key, or no model this partition serves: the entries go, and the
		// page stops claiming the keys there.
		delete(index.Presets, preset.ID)
		return nil
	}
	index.Presets[preset.ID] = PresetAttribution{
		Partition: presets.PartitionClaude,
		VariantID: variantID,
		APIKeys:   keys,
	}
	return nil
}

// nativeKeyExists reports whether a key already sits in claude-api-key.
func nativeKeyExists(cfg *config.Config, key string) bool {
	for _, entry := range cfg.ClaudeKey {
		if entry.APIKey == key {
			return true
		}
	}
	return false
}

// presetKeys trims, drops blanks, and rejects repeats.
func presetKeys(keys []string) ([]string, error) {
	out := make([]string, 0, len(keys))
	seen := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			return nil, fmt.Errorf("同一厂商的 API key 不能重复")
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	return out, nil
}

// mergePresetKeys keeps the per-key settings of keys that stay, in the order
// the form gives.
func mergePresetKeys(existing []config.OpenAICompatibilityAPIKey, keys []string) []config.OpenAICompatibilityAPIKey {
	by := make(map[string]config.OpenAICompatibilityAPIKey, len(existing))
	for _, entry := range existing {
		by[entry.APIKey] = entry
	}
	out := make([]config.OpenAICompatibilityAPIKey, 0, len(keys))
	for _, key := range keys {
		entry := by[key]
		entry.APIKey = key
		out = append(out, entry)
	}
	return out
}

// mergePresetModels keeps each model's alias and other fields, and defaults
// alias to name for new model ids.
func mergePresetModels(existing []config.OpenAICompatibilityModel, models []string) []config.OpenAICompatibilityModel {
	by := make(map[string]config.OpenAICompatibilityModel, len(existing))
	for _, model := range existing {
		by[model.Name] = model
	}
	out := make([]config.OpenAICompatibilityModel, 0, len(models))
	for _, name := range models {
		model := by[name]
		model.Name = name
		if strings.TrimSpace(model.Alias) == "" {
			model.Alias = name
		}
		out = append(out, model)
	}
	return out
}

// setClaudeModels rewrites a native entry's model list, keeping every field of
// a model that stays and defaulting alias to name. The SDK's Claude model type
// is not exported by sdk/config, so the list is rebuilt through JSON instead of
// naming it.
func setClaudeModels(entry *config.ClaudeKey, models []string) error {
	body, err := json.Marshal(entry.Models)
	if err != nil {
		return fmt.Errorf("模型清单无法编码: %w", err)
	}
	var existing []map[string]any
	if err := json.Unmarshal(body, &existing); err != nil {
		return fmt.Errorf("模型清单无法读取: %w", err)
	}
	byName := make(map[string]map[string]any, len(existing))
	for _, item := range existing {
		name, _ := item["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if _, ok := byName[name]; !ok {
			byName[name] = item
		}
	}
	out := make([]map[string]any, 0, len(models))
	for _, name := range models {
		item, ok := byName[name]
		if !ok {
			item = map[string]any{}
		}
		item["name"] = name
		if alias, _ := item["alias"].(string); strings.TrimSpace(alias) == "" {
			item["alias"] = name
		}
		out = append(out, item)
	}
	merged, err := json.Marshal(out)
	if err != nil {
		return fmt.Errorf("模型清单无法编码: %w", err)
	}
	if err := json.Unmarshal(merged, &entry.Models); err != nil {
		return fmt.Errorf("模型清单无法写入: %w", err)
	}
	return nil
}
