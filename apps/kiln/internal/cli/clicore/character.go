package clicore

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
)

// Steps of kiln character, in order.
const (
	StepViews       = "views"
	StepModel       = "model"
	StepMesh        = "mesh"
	StepTexture     = "texture"
	StepToon        = "toon"
	StepRig         = "rig"
	StepExpressions = "expressions"
	StepClips       = "clips"
	StepExport      = "export"
	StepScene       = "scene"
	StepTurntable   = "turntable"
	StepReview      = "review"
)

// characterSteps are the step names in order, for -until.
var CharacterSteps = []string{StepViews, StepModel, StepMesh, StepTexture, StepToon, StepRig, StepExpressions, StepClips, StepExport, StepScene, StepTurntable, StepReview}

// characterStep is one step's line in the -json manifest.
type CharacterStep struct {
	Name string `json:"name"`
	// State is ran, skipped (its output is current or kept, or this kiln lacks what it needs), planned (-dry-run) or failed.
	State   string   `json:"state"`
	Outputs []string `json:"outputs,omitempty"`
	Note    string   `json:"note,omitempty"`
	Error   string   `json:"error,omitempty"`
}

type CharacterResult struct {
	JSONResult
	Character string               `json:"character"`
	Dir       string               `json:"dir"`
	Steps     []CharacterStep      `json:"steps"`
	DryRun    bool                 `json:"dryRun,omitempty"`
	Requests  []gen.RequestPreview `json:"requests,omitempty"`
	NeedsKey  *GenNeedsKey         `json:"needsKey,omitempty"`
	Warnings  []string             `json:"warnings,omitempty"`
}

// stepsFile, in the output dir, records the inputs of the local steps, so a rerun redoes a step when a file it reads or its settings changed and keeps it otherwise.
const StepsFile = "steps.json"

// allExist reports whether every path exists.
func AllExist(paths ...string) bool {
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			return false
		}
	}
	return true
}

// inputsOf fingerprints a local step's settings and the content of the files it reads; it is empty while one of the files is missing.
func InputsOf(settings []string, files ...string) string {
	parts := slices.Clone(settings)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return ""
		}
		parts = append(parts, filepath.ToSlash(f)+"="+gen.SHA256Hex(data))
	}
	return gen.RequestKey(parts)
}
