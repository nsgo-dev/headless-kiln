package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

// exportSequenceReport is what -sequence wrote: the engine, the camera tracks, the cuts between them, and how many bindings and events the sequence carries.
type exportSequenceReport struct {
	Engine   string           `json:"engine"`
	Cameras  []string         `json:"cameras"`
	Cuts     []anim.CameraCut `json:"cuts"`
	Bindings int              `json:"bindings"`
	Events   int              `json:"events"`
}

// exportSequence samples the cutscene clip of file, exported as the clip name, into the sequence -sequence writes, with an export-attribute-dropped warning for each orthographic camera it leaves out.
func exportSequence(clip *anim.Clip, file, name string, fps int, focusOn, format string) (anim.Sequence, []diag.Diagnostic, error) {
	lens, err := anim.ReadLens(file)
	if err != nil {
		return anim.Sequence{}, nil, usagef("-sequence: %v", err)
	}
	seq, dropped, err := clip.Sequence(fps, anim.CameraOptions{Clip: name, FocusTarget: focusOn, Lens: lens})
	if err != nil {
		return anim.Sequence{}, nil, usagef("-sequence: %v", err)
	}
	var ds []diag.Diagnostic
	for _, cam := range dropped {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeExportAttributeDropped,
			Stage:    diag.StageExport,
			File:     file,
			Object:   cam,
			Message:  fmt.Sprintf("%s: the sequence beside the .%s output drops the orthographic camera and its cuts; -sequence writes perspective cameras", cam, format),
			Fix:      "give the camera track a field of view or focal length",
		})
	}
	return seq, ds, nil
}

// writeExportSequence writes seq for engine beside the model out, with the signal markers of the clip of its name among written, the clips the model holds.
func writeExportSequence(engine string, seq anim.Sequence, written []scenemodel.GLBAnimation, out string) ([]string, *exportSequenceReport, error) {
	seq.Model = filepath.Base(out)
	for _, a := range written {
		if a.Name == seq.Name {
			seq.Events = a.Events
			break
		}
	}
	stem := strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
	files, err := anim.EncodeSequence(engine, seq, stem)
	if err != nil {
		return nil, nil, err
	}
	var paths []string
	for _, f := range files {
		p := filepath.Join(filepath.Dir(out), f.Name)
		if err := media.WriteFile(p, f.Data); err != nil {
			return nil, nil, err
		}
		paths = append(paths, p)
	}
	rep := &exportSequenceReport{Engine: engine, Cameras: []string{}, Cuts: append([]anim.CameraCut{}, seq.Cuts...), Bindings: len(seq.Bindings), Events: len(seq.Events)}
	for _, cam := range seq.Cameras {
		rep.Cameras = append(rep.Cameras, cam.Name)
	}
	return paths, rep, nil
}
