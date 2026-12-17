package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

// checkEngine reports a usage error unless engine names one anim.Engines writes.
func checkEngine(flagName, engine string) error {
	if !slices.Contains(anim.Engines, engine) {
		return usagef("-%s must be %s, got %q", flagName, strings.Join(anim.Engines, ", "), engine)
	}
	return nil
}

// engineEventsPath is where a sidecar for engine goes beside model: <stem>.events.<engine><ext>, a Godot resource <stem>.events.tres.
func engineEventsPath(model, engine string) string {
	stem := strings.TrimSuffix(model, filepath.Ext(model)) + ".events"
	if engine == anim.EngineGodot {
		return stem + anim.EngineEventsExt(engine)
	}
	return stem + "." + engine + anim.EngineEventsExt(engine)
}

// loadRootMotionCurves reads the comma-separated curve manifests rootmotion -curve writes.
func loadRootMotionCurves(flagName, list string) ([]anim.RootMotionCurveManifest, error) {
	var out []anim.RootMotionCurveManifest
	for _, file := range splitClipList(list) {
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var m anim.RootMotionCurveManifest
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
func writeEngineEvents(engine string, clips []anim.EngineClip, o anim.EngineEventsOptions, out string) ([]string, error) {
	raw, err := anim.EncodeEngineEvents(engine, clips, o)
	if err != nil {
		return nil, err
	}
	if err := media.WriteFile(out, raw); err != nil {
		return nil, err
	}
	files := []string{out}
	if engine == anim.EngineUnreal {
		script := strings.TrimSuffix(out, filepath.Ext(out)) + ".py"
		if err := media.WriteFile(script, anim.UnrealImportScript()); err != nil {
			return nil, err
		}
		files = append(files, script)
	}
	return files, nil
}
