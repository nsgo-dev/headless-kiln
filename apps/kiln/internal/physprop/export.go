package physprop

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Report is what Write found and wrote.
type Report struct {
	Input     string   `json:"input"`
	Output    string   `json:"output"`
	Sidecar   string   `json:"sidecar"`
	TotalMass float64  `json:"totalMass"`
	Bodies    []Body   `json:"bodies"`
	Joints    []Joint  `json:"joints"`
	Statics   []Static `json:"statics,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
	Written   []string `json:"written"`
	// NSGo is the NSGo Game prefab -engine nsgo wrote and what it approximates or drops.
	NSGo *NSGoReport `json:"nsgo,omitempty"`
}

// Write analyses the .glb at in, writes it with KHR_physics_rigid_bodies to out, the glTF-axes sidecar <out stem>.physprop.json beside it and, for each of opts.Engines, the engine's sidecar and its script or scene, or for nsgo the prefab <out stem>.physprop.scene.yaml and its physics materials.
func Write(in, out string, opts Options) (Report, error) {
	rep := Report{Input: in, Output: out, Bodies: []Body{}, Joints: []Joint{}, Written: []string{}}
	for _, e := range opts.Engines {
		if !slices.Contains(Engines, e) {
			return rep, fmt.Errorf("physprop: unknown engine %q (want %s)", e, strings.Join(Engines, ", "))
		}
	}
	glb, err := os.ReadFile(in)
	if err != nil {
		return rep, err
	}
	doc, err := modelfile.LoadFS(os.DirFS(filepath.Dir(in)), filepath.Base(in))
	if err != nil {
		return rep, fmt.Errorf("physprop: %w", err)
	}
	an, err := Analyze(doc, opts)
	if err != nil {
		return rep, err
	}
	rep.Bodies, rep.Joints, rep.Statics, rep.Warnings = an.Bodies, an.Joints, an.Statics, an.Warnings
	for _, b := range an.Bodies {
		rep.TotalMass += b.Mass
	}
	rep.TotalMass = r9(rep.TotalMass)
	edited, err := writeKHR(glb, an)
	if err != nil {
		return rep, fmt.Errorf("physprop: %s: %w", in, err)
	}
	write := func(p string, data []byte) error {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(p, data); err != nil {
			return err
		}
		rep.Written = append(rep.Written, p)
		return nil
	}
	if err := write(out, edited); err != nil {
		return rep, err
	}
	model := filepath.Base(out)
	stem := strings.TrimSuffix(model, filepath.Ext(model))
	data, err := encodeJSON(sidecar(an, model, ""))
	if err != nil {
		return rep, err
	}
	rep.Sidecar = filepath.Join(filepath.Dir(out), stem+".physprop.json")
	if err := write(rep.Sidecar, data); err != nil {
		return rep, err
	}
	dir := opts.OutDir
	if dir == "" {
		dir = filepath.Dir(out)
	}
	for _, engine := range Engines {
		if !slices.Contains(opts.Engines, engine) {
			continue
		}
		var files []File
		if engine == "nsgo" {
			nrep, warnings, fs, err := nsgoEngine(an, relPath(dir, out), stem, dir)
			if err != nil {
				return rep, err
			}
			rep.NSGo, files = nrep, fs
			rep.Warnings = append(rep.Warnings, warnings...)
		} else if files, err = engineFiles(an, model, relPath(dir, out), stem, engine); err != nil {
			return rep, err
		}
		for _, f := range files {
			if err := write(filepath.Join(dir, f.Name), f.Data); err != nil {
				return rep, err
			}
		}
	}
	return rep, nil
}

// nsgoEngine is nsgoFiles with the report's files named in dir.
func nsgoEngine(an *Analysis, modelRel, stem, dir string) (*NSGoReport, []string, []File, error) {
	files, nrep, warnings, err := nsgoFiles(an, modelRel, stem)
	if err != nil {
		return nil, nil, nil, err
	}
	nrep.Scene = filepath.Join(dir, nrep.Scene)
	for i, m := range nrep.Materials {
		nrep.Materials[i] = filepath.Join(dir, m)
	}
	return nrep, warnings, files, nil
}
