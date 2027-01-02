package sceneparams

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneanimal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// ParseSculpt decodes a *.sculpt.yaml document strictly: an unknown or misspelt key, a value of the wrong type and a version other than SculptVersion are each an error diagnostic on its line.
func ParseSculpt(file string, data []byte) (*scenesculpt.SculptDoc, []diag.Diagnostic) {
	return ParseSculptVars(file, data, scenecore3.Vars{})
}

// ParseSculptVars is ParseSculpt with v replacing the file's params and seed.
func ParseSculptVars(file string, data []byte, v scenecore3.Vars) (*scenesculpt.SculptDoc, []diag.Diagnostic) {
	var doc scenesculpt.SculptDoc
	if ds := decodeStrict(file, "sculpt", data, &doc, &v, ownMirrors); ds != nil {
		return nil, ds
	}
	if v.Seed != nil {
		doc.Seed = *v.Seed
	}
	scenesculpt.RecordSculptKeys(data, &doc)
	for i := range doc.Primitives {
		if p := &doc.Primitives[i]; p.RadiusIn.Keys == nil {
			p.Radius = p.RadiusIn.Num
		}
	}
	if doc.Version != scenesculpt.SculptVersion {
		line, col := loaderr.FindField(data, "version")
		return nil, []diag.Diagnostic{{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: file, Line: line, Column: col, Field: "version",
			Message: fmt.Sprintf("version is %d; kiln reads sculpt files of version %d", doc.Version, scenesculpt.SculptVersion), Fix: fmt.Sprintf("set version: %d", scenesculpt.SculptVersion)}}
	}
	return sceneanimal.Complete(&doc), nil
}
