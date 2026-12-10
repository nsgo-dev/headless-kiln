package cli

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/autorig"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var rigCommand = &command{
	name:    "rig",
	args:    "<model.glb|.gltf|.obj|.stl>",
	summary: "Fit a humanoid skeleton named for NSGo Game's humanoid roles to an unskinned mesh and weight it by geodesic voxel binding, so kiln retarget and gltfClip animate it",
	define:  defineRig,
}

type rigResult struct {
	result
	Input    string `json:"input"`
	Output   string `json:"output,omitempty"`
	Template string `json:"template"`
	scene.AutoRigReport
}

// landmarkFlag is the repeatable -landmark name=x,y,z flag.
type landmarkFlag map[string][3]float64

func (l *landmarkFlag) String() string {
	if l == nil || len(*l) == 0 {
		return ""
	}
	parts := make([]string, 0, len(*l))
	for _, k := range sortedKeys(*l) {
		p := (*l)[k]
		parts = append(parts, fmt.Sprintf("%s=%g,%g,%g", k, p[0], p[1], p[2]))
	}
	return strings.Join(parts, " ")
}

func (l *landmarkFlag) Set(s string) error {
	name, val, ok := strings.Cut(s, "=")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return fmt.Errorf("want name=x,y,z, got %q", s)
	}
	if !slices.Contains(autorig.LandmarkNames, name) {
		return fmt.Errorf("unknown landmark %q (want one of %s)", name, strings.Join(autorig.LandmarkNames, ", "))
	}
	parts := strings.Split(val, ",")
	if len(parts) != 3 {
		return fmt.Errorf("%s: want x,y,z in metres, got %q", name, val)
	}
	var p [3]float64
	for i, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("%s: want three finite numbers, got %q", name, val)
		}
		p[i] = v
	}
	if *l == nil {
		*l = landmarkFlag{}
	}
	if _, dup := (*l)[name]; dup {
		return fmt.Errorf("%s is set twice", name)
	}
	(*l)[name] = p
	return nil
}

func defineRig(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out, template, up, front, orient string
		voxels                           int
		landmarks                        landmarkFlag
		asJSON                           bool
	)
	fs.StringVar(&out, "o", "", "output `file` (.glb) (default out/<name>-rigged.glb)")
	fs.StringVar(&template, "template", "humanoid", "skeleton `template` to fit: humanoid")
	fs.StringVar(&up, "up", "+y", "`axis` the character stands along in the loaded model, after its format's own frame (an .stl is read Z-up): +x, -x, +y, -y, +z or -z; the output stands along +Y")
	fs.StringVar(&front, "front", "+z", "`axis` the character faces in the loaded model: +x, -x, +y, -y, +z or -z; the output faces +Z")
	fs.Var(&landmarks, "landmark", "place a landmark at `name=x,y,z` metres in the loaded model's frame instead of where the fit finds it: crotch, armpit.L/R, hips, spine, chest, neck, head, headTop, shoulder, elbow, wrist, handTip, hip, knee, ankle or toe with .L or .R (the character's left and right); repeatable")
	fs.IntVar(&voxels, "voxels", autorig.DefaultResolution, fmt.Sprintf("voxels `N` along the character's height that the fit and the weights work at (%d-%d)", autorig.MinResolution, autorig.MaxResolution))
	fs.StringVar(&orient, "orient", "world", "joint rest `axes`: world keeps the world axes; bone turns each joint's +Y along its bone with +Z to the front, as a sculpt's orient: bone")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("rig takes one model file, got %d arguments", len(args))
		}
		if template != "humanoid" {
			return usagef("-template must be humanoid, got %q", template)
		}
		if orient != "world" && orient != "bone" {
			return usagef("-orient must be world or bone, got %q", orient)
		}
		if voxels < autorig.MinResolution || voxels > autorig.MaxResolution {
			return usagef("-voxels must be %d to %d, got %d", autorig.MinResolution, autorig.MaxResolution, voxels)
		}
		if _, err := scene.RigTurn(up, front); err != nil {
			return usagef("%v", err)
		}
		inPath := args[0]
		switch strings.ToLower(filepath.Ext(inPath)) {
		case ".glb", ".gltf", ".obj", ".stl":
		default:
			return usagef("rig takes a .glb, .gltf, .obj or .stl model, got %q", inPath)
		}
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if out == "" {
			out = filepath.Join("out", stem+"-rigged.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}
		abs, err := filepath.Abs(inPath)
		if err != nil {
			return err
		}
		if _, err := os.Stat(abs); err != nil {
			return err
		}
		dir := filepath.Dir(abs)
		id := sanitizeFilePart(stem)
		wrapper := filepath.Join(dir, "_kiln_rig_wrapper.scene.yaml")
		sc, ds, err := scene.LoadBytes(wrapper, scene.WrapModelYAML(id, id, filepath.Base(abs)), scene.LoadOptions{FS: os.DirFS(dir)})
		ds = scene.WrappedModelDiagnostics(wrapper, inPath, ds)
		if err != nil && sc == nil {
			return err
		}
		doc := rigResult{result: result{Version: jsonVersion, Command: "rig", Diagnostics: ds}, Input: inPath, Template: template}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}
		rep, err := scene.AutoRig(sc, id, scene.AutoRigOptions{Up: up, Front: front, Resolution: voxels, Landmarks: landmarks, OrientBone: orient == "bone"})
		doc.AutoRigReport = rep
		if err != nil {
			fix := "set the landmarks the fit could not find with -landmark name=x,y,z"
			if errors.Is(err, scene.ErrAlreadySkinned) {
				fix = "kiln rig binds an unskinned mesh; retarget the model's own skeleton with kiln retarget, or write its rest pose with kiln mesh -o <file>.obj and rig that"
			}
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: inPath, Message: err.Error(), Fix: fix})
			return a.finish(asJSON, &doc, &doc.result)
		}
		for _, w := range rep.Warnings {
			d := diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeRigLandmarkEstimated, Stage: diag.StageMesh, File: inPath, Message: w.Message, Fix: "check the joints in a render, and set any that are off with -landmark name=x,y,z"}
			if len(w.Landmarks) > 0 {
				d.Field = "landmark." + w.Landmarks[0]
			}
			if w.Kind == "orientation" {
				d.Code, d.Fix = diag.CodeRigOrientationSuspect, "pass the axis the character faces with -front (and stands along with -up)"
			}
			doc.Diagnostics = append(doc.Diagnostics, d)
		}
		if len(rep.DroppedLODs) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeExportAttributeDropped, Stage: diag.StageExport, File: inPath,
				Message: fmt.Sprintf("the coarser LOD levels of %s are dropped, since a skinned part has none", strings.Join(rep.DroppedLODs, ", ")),
				Fix:     "rebuild the LOD chain from the rigged model with kiln mesh -lods"})
		}
		doc.Diagnostics = append(doc.Diagnostics, scene.SkinCheckDiagnostics(sc)...)
		data, err := scene.EncodeGLBFull(sc.Built, nil)
		if err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		if err := media.WriteFile(out, data); err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		doc.Output = out
		if !asJSON {
			estimated := 0
			for _, l := range rep.Landmarks {
				if l.Source == autorig.Estimated {
					estimated++
				}
			}
			fmt.Fprintf(a.stdout, "%s (%d bones, %d vertices, %d landmarks estimated)\n", out, len(rep.Bones), rep.Vertices, estimated)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
