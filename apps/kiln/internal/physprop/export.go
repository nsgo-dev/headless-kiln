package physprop

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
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
}

// Write analyses the .glb at in, writes it with KHR_physics_rigid_bodies to out, the glTF-axes sidecar <out stem>.physprop.json beside it and, for each of opts.Engines, the engine's sidecar and its script or scene.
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
	doc, err := gltf.LoadFS(os.DirFS(filepath.Dir(in)), filepath.Base(in))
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
		files, err := engineFiles(an, model, relPath(dir, out), stem, engine)
		if err != nil {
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
