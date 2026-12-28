package clitintmask

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/templatewrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var WrapCommand = &cliassemble2.Command{
	Name:    "wrap",
	Args:    "<template" + clicore.ModelArgExts + "|scene.yaml> <target>",
	Summary: "Wrap a rigged template onto a scan, sculpt or generated mesh, as R3DS Wrap does: align it by landmark pairs or principal axes, fit it with non-rigid ICP from stiff to loose and project it onto the target, keeping the template's topology, UVs, skin weights, morph targets and skeleton, whose joints and inverse bind matrices are re-fitted to the new shape",
	Define:  defineWrap,
}

type WrapResult struct {
	clicore.JSONResult
	Template      string `json:"template"`
	Target        string `json:"target"`
	LandmarksFile string `json:"landmarksFile,omitempty"`
	File          string `json:"file,omitempty"`
	Bytes         int    `json:"bytes,omitempty"`
	Clips         int    `json:"clips,omitempty"`
	// BakedTexture is the size in texels of the target's colour baked onto the template's UVs with -bake-texture.
	BakedTexture int `json:"bakedTexture,omitempty"`
	*templatewrap.Report
}

func defineWrap(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		landmarksPath string
		auto          string
		align         string
		stiffness     string
		steps         int
		maxAngle      float64
		maxDist       float64
		project       float64
		smooth        int
		bakeTexture   bool
		bakeSize      int
		out           string
		asJSON        bool
	)
	fs.StringVar(&landmarksPath, "landmarks", "", "*.landmarks.yaml `file` of template and target point pairs that must meet (kiln spec landmarks)")
	fs.StringVar(&auto, "auto-landmarks", templatewrap.AutoNone, "add landmark pairs found on both meshes: `kind` none or humanoid (the joint landmarks kiln rig's fit detects on a humanoid standing along +Y facing +Z)")
	fs.StringVar(&align, "align", templatewrap.AlignAuto, "rigid and scale alignment `mode`: auto (landmarks when three or more pairs fix a rotation, else pca), landmarks, pca (principal axes, then iterated closest points) or none")
	fs.StringVar(&stiffness, "stiffness", "40,0.5", "`start,end` of the non-rigid fit's stiffness schedule, stiff to loose; lower ends follow finer detail")
	fs.IntVar(&steps, "steps", templatewrap.DefaultSteps, "stiffness steps `N` between -stiffness's start and end (1-64)")
	fs.Float64Var(&maxAngle, "max-angle", templatewrap.DefaultMaxAngle, "reject a correspondence whose normals differ by more than this many `degrees`")
	fs.Float64Var(&maxDist, "max-dist", 0, "reject a correspondence farther than this many `metres` (0 sets the limit from the fit's own spread)")
	fs.Float64Var(&project, "project", 1, "how far the final pass moves the fitted surface onto the target, a `factor` from 0 (none) to 1")
	fs.IntVar(&smooth, "smooth", templatewrap.DefaultSmooth, "smoothing passes `N` the final projection spreads its move over, so the template's triangles keep their shape (0-100)")
	fs.BoolVar(&bakeTexture, "bake-texture", false, "bake the target's base colour onto the template's UVs, as kiln bakemaps -maps basecolor does")
	fs.IntVar(&bakeSize, "bake-size", 1024, "baked texture size `N` in texels for -bake-texture (power of two in 64..4096)")
	fs.StringVar(&out, "o", "", "output .glb `file` (default out/<template>-wrap.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 2 {
			return clicore.Usagef("wrap takes a template and a target mesh (<template.glb> <target.glb>), got %d arguments", len(args))
		}
		tplPath, tgtPath := args[0], args[1]
		start, end, err := parseStiffness(stiffness)
		if err != nil {
			return clicore.Usagef("-stiffness: %v", err)
		}
		opts := templatewrap.Options{
			Auto: auto, Align: align, StiffnessStart: start, StiffnessEnd: end, Steps: steps,
			MaxAngle: maxAngle, MaxDist: maxDist, Project: project, Smooth: smooth,
		}
		switch {
		case project < 0 || math.IsNaN(project):
			return clicore.Usagef("-project must be in [0, 1], got %v", project)
		case smooth < 0:
			return clicore.Usagef("-smooth must be 0 to 100, got %d", smooth)
		case steps < 1:
			return clicore.Usagef("-steps must be 1 to 64, got %d", steps)
		case !(maxAngle > 0):
			return clicore.Usagef("-max-angle must be in (0, 180] degrees, got %v", maxAngle)
		}
		// The library reads zero as its default and a negative value as none.
		if project == 0 {
			opts.Project = -1
		}
		if smooth == 0 {
			opts.Smooth = -1
		}
		if err := templatewrap.CheckOptions(opts); err != nil {
			return clicore.Usagef("%v", err)
		}
		if bakeTexture && !scenecore5.IsValidBakeSize(bakeSize) {
			return clicore.Usagef("-bake-size must be a power of two in 64..4096, got %d", bakeSize)
		}
		if out == "" {
			stem := clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(tplPath), filepath.Ext(tplPath)))
			out = filepath.Join("out", stem+"-wrap.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if landmarksPath != "" {
			data, err := os.ReadFile(landmarksPath)
			if err != nil {
				return clicore.Usagef("-landmarks: %v", err)
			}
			l, err := templatewrap.ParseLandmarks(data)
			if err != nil {
				return clicore.Usagef("-landmarks %s: %v", landmarksPath, err)
			}
			opts.Landmarks = l
		}

		doc := WrapResult{
			JSONResult:    clicore.JSONResult{Version: clicore.JsonVersion, Command: "wrap"},
			Template:      tplPath,
			Target:        tgtPath,
			LandmarksFile: landmarksPath,
		}
		load := func(path, what string) (*scenemodel.Built, bool, error) {
			sc, ds, err := climesh.LoadMeshInput(path)
			if err != nil && sc == nil {
				return nil, false, fmt.Errorf("%s %s: %w", what, path, err)
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return nil, false, nil
			}
			return sc.Built, true, nil
		}
		tpl, ok, err := load(tplPath, "template")
		if err != nil || !ok {
			if err != nil {
				return err
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		tgt, ok, err := load(tgtPath, "target")
		if err != nil || !ok {
			if err != nil {
				return err
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		// The clips are read from the template's glTF animations before the joints move, then follow the joints' new rest translations.
		var anims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(tpl, 30)
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}
		res, err := templatewrap.Wrap(tpl, tgt, opts)
		if err != nil {
			return err
		}
		res.AdjustClips(anims)
		doc.Report = &res.Report
		doc.Clips = len(anims)

		if bakeTexture {
			stem := clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(out), filepath.Ext(out)))
			bake, err := sceneassembly.BakeMaps(tgt, tpl, sceneassembly.BakeMapsOptions{
				Size: bakeSize, Maps: sceneassembly.BakeMapSet{BaseColor: true}, Name: stem,
			})
			if err != nil {
				return fmt.Errorf("-bake-texture: %w", err)
			}
			doc.Diagnostics = append(doc.Diagnostics, bake.Diagnostics...)
			doc.BakedTexture = bakeSize
		}

		sceneface.PadMorphWeightChannels(tpl, anims)
		outBytes, _, err := sceneexportglb.ExportGLB(tpl, anims)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		doc.File = out
		doc.Bytes = len(outBytes)
		diag.Sort(doc.Diagnostics)

		if !asJSON {
			r := res.Report
			fmt.Fprintf(a.Stdout, "%s (%s alignment x%.3f, mean distance %.4f m, max %.4f m, %d flipped, %d degenerate, stretch p5-p95 %.3f-%.3f, %d joints moved up to %.4f m, %d bytes)\n",
				out, r.Alignment.Method, r.Alignment.Scale, r.Distance.Mean, r.Distance.Max, r.Flipped, r.Degenerate, r.Stretch.P5, r.Stretch.P95, len(r.Joints), r.MaxJointMove, doc.Bytes)
			if r.Landmarks.Count > 0 {
				fmt.Fprintf(a.Stdout, "landmarks: %d pairs, mean error %.4f m, max %.4f m\n", r.Landmarks.Count, r.Landmarks.MeanError, r.Landmarks.MaxError)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func parseStiffness(s string) (float64, float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("want start,end, got %q", s)
	}
	var v [2]float64
	for i, p := range parts {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
			return 0, 0, fmt.Errorf("%q is not a number above 0", p)
		}
		v[i] = f
	}
	if v[1] > v[0] {
		return 0, 0, fmt.Errorf("the schedule runs from stiff to loose, so start %v must not be below end %v", v[0], v[1])
	}
	return v[0], v[1], nil
}
