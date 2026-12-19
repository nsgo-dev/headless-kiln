package kiln

import (
	"errors"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// Diagnostic severities.
const (
	SeverityError   = diag.Error
	SeverityWarning = diag.Warning
	SeverityInfo    = diag.Info
)

// Sentinel errors returned by the library.
var (
	// ErrNotBuilt is returned when a scene or model could not be built; the accompanying diagnostics explain why.
	ErrNotBuilt = scenecore2.ErrNotBuilt
	// ErrEmptyRender is returned by Session.Render together with the rendered image and stats when nothing was drawn.
	ErrEmptyRender = rendercore.ErrEmptyRender
)

// Suggest is a concrete edit that resolves a diagnostic: move Object by PosDelta (metres, parent space of the object's rest pose).
type Suggest struct {
	Object   string     `json:"object"`
	PosDelta [3]float32 `json:"posDelta"`
}

// Diagnostic is a structured finding reported while loading a scene, model, or cutscene.
type Diagnostic struct {
	Severity string   `json:"severity"`
	Code     string   `json:"code"`
	Stage    string   `json:"stage"`
	File     string   `json:"file,omitempty"`
	Line     int      `json:"line,omitempty"`
	Column   int      `json:"column,omitempty"`
	Field    string   `json:"field,omitempty"`
	Object   string   `json:"object,omitempty"`
	Frames   [][2]int `json:"frames,omitempty"`
	Message  string   `json:"message"`
	Fix      string   `json:"fix,omitempty"`
	Suggest  *Suggest `json:"suggest,omitempty"`
}

// String formats the diagnostic as a single human-readable line.
func (d Diagnostic) String() string {
	return toInternalDiag(d).String()
}

// HasErrors reports whether any diagnostic in ds has SeverityError.
func HasErrors(ds []Diagnostic) bool {
	for _, d := range ds {
		if d.Severity == SeverityError {
			return true
		}
	}
	return false
}

// IsEmptyRender reports whether err is or wraps ErrEmptyRender.
func IsEmptyRender(err error) bool {
	return errors.Is(err, ErrEmptyRender)
}

func fromInternalDiags(in []diag.Diagnostic) []Diagnostic {
	if len(in) == 0 {
		return nil
	}
	out := make([]Diagnostic, len(in))
	for i, d := range in {
		var sug *Suggest
		if d.Suggest != nil {
			s := *d.Suggest
			sug = &Suggest{Object: s.Object, PosDelta: s.PosDelta}
		}
		var frames [][2]int
		if len(d.Frames) > 0 {
			frames = make([][2]int, len(d.Frames))
			copy(frames, d.Frames)
		}
		out[i] = Diagnostic{
			Severity: d.Severity,
			Code:     d.Code,
			Stage:    d.Stage,
			File:     d.File,
			Line:     d.Line,
			Column:   d.Column,
			Field:    d.Field,
			Object:   d.Object,
			Frames:   frames,
			Message:  d.Message,
			Fix:      d.Fix,
			Suggest:  sug,
		}
	}
	return out
}

func toInternalDiag(d Diagnostic) diag.Diagnostic {
	var sug *diag.Suggest
	if d.Suggest != nil {
		sug = &diag.Suggest{Object: d.Suggest.Object, PosDelta: d.Suggest.PosDelta}
	}
	return diag.Diagnostic{
		Severity: d.Severity,
		Code:     d.Code,
		Stage:    d.Stage,
		File:     d.File,
		Line:     d.Line,
		Column:   d.Column,
		Field:    d.Field,
		Object:   d.Object,
		Frames:   d.Frames,
		Message:  d.Message,
		Fix:      d.Fix,
		Suggest:  sug,
	}
}
