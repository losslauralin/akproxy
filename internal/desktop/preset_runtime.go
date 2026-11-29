package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"akproxy/internal/presets"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/config"
)

// PresetCatalog lists the presets for the picker.
func (r *Runtime) PresetCatalog() []PresetInfo {
	return presetCatalog()
}

// PresetCards lists the presets this app manages, in registry order. Entries
// the user wrote into config.yaml never appear here.
func (r *Runtime) PresetCards() ([]PresetCard, error) {
	cfg, err := loadConfig(r.paths.Config)
	if err != nil {
		return nil, err
	}
	return ReadPresetCards(cfg, ReadPresetIndex(r.paths.Root)), nil
}

// PresetModels returns the model list a preset starts on: its static list,
// then the embedded models.dev snapshot. It writes nothing.
func (r *Runtime) PresetModels(presetID, variantID string) ([]string, error) {
	preset, ok := presets.Lookup(strings.TrimSpace(presetID))
	if !ok {
		return nil, fmt.Errorf("没有这个预设")
	}
	return presets.InitialModels(preset, strings.TrimSpace(variantID))
}

// SavePreset writes one card: its keys, models and chosen variant.
func (r *Runtime) SavePreset(card PresetCard) error {
	return r.editPresetConfig(func(cfg *config.Config, index *PresetIndex) error {
		return ApplyPresetCard(cfg, index, card)
	})
}

// SetPresetVariant switches a card to another of its preset's fixed endpoints
// and refills its models from the new variant, keeping the old list when the
// new variant has no built-in one.
func (r *Runtime) SetPresetVariant(presetID, variantID string) (PresetCard, error) {
	presetID = strings.TrimSpace(presetID)
	variantID = strings.TrimSpace(variantID)
	preset, ok := presets.Lookup(presetID)
	if !ok {
		return PresetCard{}, fmt.Errorf("没有这个预设")
	}
	variant, ok := preset.Variant(variantID)
	if !ok {
		return PresetCard{}, fmt.Errorf("这个预设没有所选变体")
	}
	cfg, err := loadConfig(r.paths.Config)
	if err != nil {
		return PresetCard{}, err
	}
	card, ok := findPresetCard(ReadPresetCards(cfg, ReadPresetIndex(r.paths.Root)), presetID)
	if !ok {
		return PresetCard{}, fmt.Errorf("这个厂商还没有添加")
	}
	card.VariantID = variantID
	if !preset.UserURL {
		// A user-typed endpoint stays what the user typed.
		card.BaseURL = variant.BaseURL
	}
	if models, err := presets.InitialModels(preset, variantID); err == nil {
		card.Models = models
	}
	if err := r.SavePreset(card); err != nil {
		return PresetCard{}, err
	}
	return card, nil
}

// DeletePreset removes a preset and every entry this app wrote for it.
func (r *Runtime) DeletePreset(presetID string) error {
	preset, ok := presets.Lookup(strings.TrimSpace(presetID))
	if !ok {
		return fmt.Errorf("没有这个预设")
	}
	return r.editPresetConfig(func(cfg *config.Config, index *PresetIndex) error {
		card := PresetCard{PresetID: preset.ID}
		return ApplyPresetCard(cfg, index, card)
	})
}

// ProbePresetModels asks the vendor for its current model list with a key the
// user is about to save, without modifying config.yaml. Used for presets that
// have no built-in static list, no embedded catalog entry (such as nous), or an
// endpoint the user has not saved yet: baseURL is that typed address, and every
// other preset ignores it in favour of its own fixed variant.
func (r *Runtime) ProbePresetModels(presetID, variantID, apiKey, baseURL string) ([]string, error) {
	presetID = strings.TrimSpace(presetID)
	variantID = strings.TrimSpace(variantID)
	preset, ok := presets.Lookup(presetID)
	if !ok {
		return nil, fmt.Errorf("没有这个预设")
	}
	variant, ok := preset.Variant(variantID)
	if !ok {
		return nil, fmt.Errorf("这个预设没有所选变体")
	}
	if variant.NoList {
		return nil, presets.ErrNoList
	}
	target, err := preset.Endpoint(variant, baseURL)
	if err != nil {
		return nil, err
	}
	cfg, err := loadConfig(r.paths.Config)
	if err != nil {
		return nil, err
	}
	protocol := presets.ProtocolOpenAI
	if preset.Partition == presets.PartitionClaude {
		protocol = presets.ProtocolAnthropic
	}
	client := r.presetClient
	if client.HTTP == nil {
		client.HTTP = http.DefaultTransport
	}
	return client.Models(context.Background(), protocol, variant, target, apiKey, cfg.ProxyURL)
}

// RefreshPresetModels asks the vendor for its current model list with the
// card's own key and saves it. A failure keeps the saved list as it was.
func (r *Runtime) RefreshPresetModels(presetID string) ([]string, error) {
	presetID = strings.TrimSpace(presetID)
	preset, ok := presets.Lookup(presetID)
	if !ok {
		return nil, fmt.Errorf("没有这个预设")
	}
	cfg, err := loadConfig(r.paths.Config)
	if err != nil {
		return nil, err
	}
	card, ok := findPresetCard(ReadPresetCards(cfg, ReadPresetIndex(r.paths.Root)), presetID)
	if !ok {
		return nil, fmt.Errorf("这个厂商还没有添加")
	}
	variant, ok := preset.Variant(card.VariantID)
	if !ok {
		return nil, fmt.Errorf("这个预设没有所选变体")
	}
	if variant.NoList {
		return nil, presets.ErrNoList
	}
	protocol := presets.ProtocolOpenAI
	if preset.Partition == presets.PartitionClaude {
		protocol = presets.ProtocolAnthropic
	}
	client := r.presetClient
	if client.HTTP == nil {
		client.HTTP = http.DefaultTransport
	}
	var lastErr error
	for _, key := range card.APIKeys {
		entries, err := client.Entries(context.Background(), protocol, variant, card.BaseURL, key, cfg.ProxyURL)
		if err == nil {
			if len(entries) == 0 {
				return nil, presets.ErrEmptyList
			}
			models := make([]string, 0, len(entries))
			lines := make(map[string][]presets.Line, len(entries))
			for _, entry := range entries {
				models = append(models, entry.ID)
				if len(entry.Lines) > 0 {
					lines[entry.ID] = entry.Lines
				}
			}
			card.Models = models
			card.ModelLines = lines
			if err := r.SavePreset(card); err != nil {
				return nil, err
			}
			return models, nil
		}
		lastErr = err
		if !isAuthFailure(err) {
			break
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("这个厂商还没有 API key")
	}
	return nil, lastErr
}

// findPresetCard picks one card out of the owned list.
func findPresetCard(cards []PresetCard, presetID string) (PresetCard, bool) {
	for _, card := range cards {
		if card.PresetID == presetID {
			return card, true
		}
	}
	return PresetCard{}, false
}

// isAuthFailure reports a 401 or 403, after which another key may work.
func isAuthFailure(err error) bool {
	var status *presets.StatusError
	if !errors.As(err, &status) {
		return false
	}
	return status.Code == http.StatusUnauthorized || status.Code == http.StatusForbidden
}

// editPresetConfig runs one edit under the config lock: config.yaml first,
// then presets.json. A failed config write leaves the index untouched.
func (r *Runtime) editPresetConfig(apply func(*config.Config, *PresetIndex) error) error {
	r.editMu.Lock()
	defer r.editMu.Unlock()
	cfg, err := loadConfig(r.paths.Config)
	if err != nil {
		return err
	}
	index := ReadPresetIndex(r.paths.Root)
	before := indexFingerprint(index)
	if err := apply(cfg, &index); err != nil {
		return err
	}
	cfg.AuthDir = r.paths.Auth
	if err := atLeastOneClientKey(cfg.APIKeys); err != nil {
		return err
	}
	if err := saveConfig(r.paths.Config, cfg); err != nil {
		return err
	}
	if indexFingerprint(index) != before {
		if err := WritePresetIndex(r.paths.Root, index); err != nil {
			return err
		}
	}
	r.emit("server:status", mustStatus(r))
	return nil
}

// indexFingerprint compares two index states.
func indexFingerprint(index PresetIndex) string {
	body, err := json.Marshal(index)
	if err != nil {
		return fmt.Sprintf("%v", index)
	}
	return string(body)
}

// presetIndexPath is where presets.json lives. Tests use it to check the file.
func presetIndexPath(root string) string {
	return filepath.Join(root, presetIndexFileName)
}
