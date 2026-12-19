package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
)

// checkEngine reports a usage error unless engine names one anim.Engines writes.
func checkEngine(flagName, engine string) error {
	if !slices.Contains(animimport.Engines, engine) {
		return usagef("-%s must be %s, got %q", flagName, strings.Join(animimport.Engines, ", "), engine)
	}
	return nil
}

// engineEventsPath is where a sidecar for engine goes beside model: <stem>.events.<engine><ext>, a Godot resource <stem>.events.tres.
func engineEventsPath(model, engine string) string {
	stem := strings.TrimSuffix(model, filepath.Ext(model)) + ".events"
	if engine == animimport.EngineGodot {
		return stem + animimport.EngineEventsExt(engine)
	}
	return stem + "." + engine + animimport.EngineEventsExt(engine)
}

// loadRootMotionCurves reads the comma-separated curve manifests rootmotion -curve writes.
func loadRootMotionCurves(flagName, list string) ([]animrootmotion.RootMotionCurveManifest, error) {
	var out []animrootmotion.RootMotionCurveManifest
	for _, file := range splitClipList(list) {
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

// writeEngineEvents writes clips for engine to out, and for Unreal the editor script that applies it beside it, returning the files written.
func writeEngineEvents(engine string, clips []animimport.EngineClip, o animimport.EngineEventsOptions, out string) ([]string, error) {
	raw, err := animimport.EncodeEngineEvents(engine, clips, o)
	if err != nil {
		return nil, err
	}
	if err := mediaexr.WriteFile(out, raw); err != nil {
		return nil, err
	}
	files := []string{out}
	if engine == animimport.EngineUnreal {
		script := strings.TrimSuffix(out, filepath.Ext(out)) + ".py"
		if err := mediaexr.WriteFile(script, animimport.UnrealImportScript()); err != nil {
			return nil, err
		}
		files = append(files, script)
	}
	return files, nil
}
