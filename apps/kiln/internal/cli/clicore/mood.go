package clicore

import (
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

type MoodListResult struct {
	JSONResult
	Presets []scenelighting.MoodPreset `json:"presets"`
}

type MoodApplyResult struct {
	JSONResult
	Input  string                        `json:"input"`
	Output string                        `json:"output"`
	Report scenelighting.MoodApplyReport `json:"report"`
}

func MoodSceneStem(path string) string {
	base := filepath.Base(path)
	for _, suf := range []string{".scene.yaml", ".scene.yml", ".yaml", ".yml"} {
		if strings.HasSuffix(strings.ToLower(base), suf) {
			return base[:len(base)-len(suf)]
		}
	}
	return strings.TrimSuffix(base, filepath.Ext(base))
}
