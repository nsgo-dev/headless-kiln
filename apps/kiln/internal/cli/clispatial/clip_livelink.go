package clispatial

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// parseShapeMap reads clip face -shape-map: inline column=target pairs, or a YAML or JSON file mapping columns to morph targets.
func ParseShapeMap(spec string) (map[string]string, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, nil
	}
	m := map[string]string{}
	switch strings.ToLower(filepath.Ext(spec)) {
	case ".yaml", ".yml", ".json":
		data, err := os.ReadFile(spec)
		if err != nil {
			return nil, err
		}
		if err := yaml.Unmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("%s: %w", spec, err)
		}
	default:
		for pair := range strings.SplitSeq(spec, ",") {
			col, target, ok := strings.Cut(pair, "=")
			col, target = strings.TrimSpace(col), strings.TrimSpace(target)
			if !ok || col == "" || target == "" {
				return nil, fmt.Errorf("want column=target pairs or a .yaml or .json file, got %q", pair)
			}
			if _, dup := m[col]; dup {
				return nil, fmt.Errorf("column %q is mapped twice", col)
			}
			m[col] = target
		}
	}
	for col, target := range m {
		if strings.TrimSpace(col) == "" || strings.TrimSpace(target) == "" {
			return nil, fmt.Errorf("%s maps an empty column or target", spec)
		}
	}
	return m, nil
}
