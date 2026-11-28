package presets

// A preset that serves several wire endpoints of one vendor — Command Code's
// Provider API serves chat and Responses on one base and Anthropic's Messages
// API on another — needs to know which models its upstream serves on which
// line, because config.yaml routes by model name and a model sent to a line it
// does not serve fails. The upstream's own model list says so: every entry
// carries supported_endpoints. This file holds the built-in copy of that table
// and the prefix-free mechanics of splitting a model list by it.

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
)

// Line is one wire endpoint an upstream serves, spelled as its model list
// spells it in supported_endpoints.
type Line string

const (
	// LineChat is POST <base>/chat/completions.
	LineChat Line = "/chat/completions"
	// LineResponses is POST <base>/responses.
	LineResponses Line = "/responses"
	// LineMessages is POST <base>/v1/messages, Anthropic's Messages API.
	LineMessages Line = "/messages"
)

// KnownLine reports whether this is a line the registry writes config for.
func KnownLine(line Line) bool {
	switch line {
	case LineChat, LineResponses, LineMessages:
		return true
	default:
		return false
	}
}

//go:generate go run ./gen/endpoints -out endpoints.json.gz

//go:embed endpoints.json.gz
var endpointsSnapshot []byte

// endpointsFile is the snapshot's shape.
type endpointsFile struct {
	Generated string                       `json:"generated"`
	Source    string                       `json:"source"`
	Providers map[string]endpointsProvider `json:"providers"`
}

// endpointsProvider is one preset's model list.
type endpointsProvider struct {
	Models []endpointsModel `json:"models"`
}

// endpointsModel is one model id and the lines the upstream serves it on.
type endpointsModel struct {
	ID    string `json:"id"`
	Lines []Line `json:"lines"`
}

var (
	endpointsOnce   sync.Once
	endpointsByID   map[string]map[string][]Line
	endpointsLoadFn error
)

// loadEndpoints decodes the embedded snapshot once.
func loadEndpoints() (map[string]map[string][]Line, error) {
	endpointsOnce.Do(func() {
		endpointsByID, endpointsLoadFn = decodeEndpoints(endpointsSnapshot)
	})
	return endpointsByID, endpointsLoadFn
}

// decodeEndpoints reads the gzipped snapshot into preset id to model id to
// lines.
func decodeEndpoints(compressed []byte) (map[string]map[string][]Line, error) {
	if len(compressed) == 0 {
		return nil, fmt.Errorf("内置线路快照为空")
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("内置线路快照无法解压: %w", err)
	}
	defer reader.Close()
	body, err := io.ReadAll(io.LimitReader(reader, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("内置线路快照无法读取: %w", err)
	}
	var file endpointsFile
	if err := json.Unmarshal(body, &file); err != nil {
		return nil, fmt.Errorf("内置线路快照无法解析: %w", err)
	}
	out := make(map[string]map[string][]Line, len(file.Providers))
	for id, provider := range file.Providers {
		table := make(map[string][]Line, len(provider.Models))
		for _, model := range provider.Models {
			name := strings.TrimSpace(model.ID)
			if name == "" {
				continue
			}
			if lines := cleanLines(model.Lines); len(lines) > 0 {
				table[name] = lines
			}
		}
		if len(table) > 0 {
			out[id] = table
		}
	}
	return out, nil
}

// cleanLines trims, drops what the registry does not write config for,
// de-duplicates and sorts.
func cleanLines(lines []Line) []Line {
	out := make([]Line, 0, len(lines))
	seen := make(map[Line]struct{}, len(lines))
	for _, line := range lines {
		line = Line(strings.TrimSpace(string(line)))
		if !KnownLine(line) {
			continue
		}
		if _, ok := seen[line]; ok {
			continue
		}
		seen[line] = struct{}{}
		out = append(out, line)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// ModelLines returns the preset's built-in per-model line table, or nil when
// the snapshot holds none for it.
func ModelLines(presetID string) map[string][]Line {
	byID, err := loadEndpoints()
	if err != nil {
		return nil
	}
	table := byID[strings.TrimSpace(presetID)]
	if len(table) == 0 {
		return nil
	}
	out := make(map[string][]Line, len(table))
	for model, lines := range table {
		out[model] = append([]Line(nil), lines...)
	}
	return out
}

// ModelIDs lists every model id the preset's built-in table holds, sorted.
func ModelIDs(presetID string) []string {
	table := ModelLines(presetID)
	if len(table) == 0 {
		return nil
	}
	out := make([]string, 0, len(table))
	for model := range table {
		out = append(out, model)
	}
	sort.Strings(out)
	return out
}

// MergeModelLines lays a stored table over the built-in one: the stored entry
// of a model wins, a model only the snapshot knows keeps its lines. The result
// never aliases either input.
func MergeModelLines(presetID string, stored map[string][]Line) map[string][]Line {
	out := ModelLines(presetID)
	if out == nil {
		out = make(map[string][]Line, len(stored))
	}
	for model, lines := range stored {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		out[model] = cleanLines(lines)
	}
	return out
}

// ServedBy reports whether a model is served on the route's lines: it joins
// when it declares lines and every one of them is a route line. A model with
// no known lines never joins, so an unknown id can never be written to a line
// that may not serve it.
func ServedBy(lines map[string][]Line, model string, route []Line) bool {
	declared := cleanLines(lines[strings.TrimSpace(model)])
	if len(declared) == 0 {
		return false
	}
	served := make(map[Line]struct{}, len(route))
	for _, line := range route {
		served[line] = struct{}{}
	}
	for _, line := range declared {
		if _, ok := served[line]; !ok {
			return false
		}
	}
	return true
}

// SplitByLines splits a model list in two: the models the route serves, and
// the rest. Both keep the input order.
func SplitByLines(models []string, lines map[string][]Line, route []Line) (served []string, rest []string) {
	served = make([]string, 0, len(models))
	rest = make([]string, 0, len(models))
	for _, model := range models {
		if ServedBy(lines, model, route) {
			served = append(served, model)
			continue
		}
		rest = append(rest, model)
	}
	return served, rest
}
