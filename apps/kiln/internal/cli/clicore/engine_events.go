package clicore

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// checkEngine reports a usage error unless engine names one anim.Engines writes.
func CheckEngine(flagName, engine string) error {
	if !slices.Contains(animimport.Engines, engine) {
		return Usagef("-%s must be %s, got %q", flagName, strings.Join(animimport.Engines, ", "), engine)
	}
	return nil
}

// engineEventsPath is where a sidecar for engine goes beside model: <stem>.events.<engine><ext>, a Godot resource <stem>.events.tres.
func EngineEventsPath(model, engine string) string {
	stem := strings.TrimSuffix(model, filepath.Ext(model)) + ".events"
	if engine == animimport.EngineGodot {
		return stem + animimport.EngineEventsExt(engine)
	}
	return stem + "." + engine + animimport.EngineEventsExt(engine)
}

// writeEngineEvents writes clips for engine to out, and for Unreal the editor script that applies it beside it, returning the files written.
func WriteEngineEvents(engine string, clips []animimport.EngineClip, o animimport.EngineEventsOptions, out string) ([]string, error) {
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
