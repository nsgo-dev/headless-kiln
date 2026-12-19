package clispatial

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

// loadRootMotionCurves reads the comma-separated curve manifests rootmotion -curve writes.
func LoadRootMotionCurves(flagName, list string) ([]animrootmotion.RootMotionCurveManifest, error) {
	var out []animrootmotion.RootMotionCurveManifest
	for _, file := range clicore.SplitClipList(list) {
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var m animrootmotion.RootMotionCurveManifest
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("-%s %s: %w", flagName, file, err)
		}
		if m.Clip == "" {
			return nil, fmt.Errorf("-%s %s: not a rootmotion -curve manifest, which names its clip", flagName, file)
		}
		out = append(out, m)
	}
	return out, nil
}
