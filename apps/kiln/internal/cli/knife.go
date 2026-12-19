package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var knifeCommand = &command{
	name:    "knife",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Project closed outlines along an axis and cut them into the faces as edges, optionally punching holes or keeping only the cut piece (Blender Knife Project)",
	define:  defineKnife,
}

type knifeResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormorph.KnifeProjectReport
}

type knifeLoopFlags []string

func (l *knifeLoopFlags) String() string { return strings.Join(*l, " | ") }
func (l *knifeLoopFlags) Set(v string) error {
	*l = append(*l, v)
	return nil
}

// parseKnifeOutline parses "u,v;u,v;..." points.
func parseKnifeOutline(s string) ([][2]float64, error) {
	var out [][2]float64
	for _, p := range strings.Split(s, ";") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		f := strings.Split(p, ",")
		if len(f) != 2 {
			return nil, fmt.Errorf("point %q is not u,v", p)
		}
		var xy [2]float64
		for i := range 2 {
			v, err := strconv.ParseFloat(strings.TrimSpace(f[i]), 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("point %q has a bad number", p)
			}
			xy[i] = v
		}
		out = append(out, xy)
	}
	if len(out) < 3 {
		return nil, fmt.Errorf("%q has %d points, want at least 3", s, len(out))
	}
	return out, nil
}

// parseKnifeCircle parses "u,v,r[,segments]" into a regular polygon.
func parseKnifeCircle(s string) ([][2]float64, error) {
	f := strings.Split(s, ",")
	if len(f) != 3 && len(f) != 4 {
		return nil, fmt.Errorf("%q is not u,v,radius[,segments]", s)
	}
	var v [3]float64
	for i := range 3 {
		x, err := strconv.ParseFloat(strings.TrimSpace(f[i]), 64)
		if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, fmt.Errorf("%q has a bad number", s)
		}
		v[i] = x
	}
	if v[2] <= 0 {
		return nil, fmt.Errorf("%q needs a radius > 0", s)
	}
	n := 16
	if len(f) == 4 {
		k, err := strconv.Atoi(strings.TrimSpace(f[3]))
		if err != nil || k < 3 || k > 256 {
			return nil, fmt.Errorf("%q needs 3 to 256 segments", s)
		}
		n = k
	}
	out := make([][2]float64, n)
	for i := range n {
		a := 2 * math.Pi * float64(i) / float64(n)
		out[i] = [2]float64{v[0] + v[2]*math.Cos(a), v[1] + v[2]*math.Sin(a)}
	}
	return out, nil
}

func defineKnife(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		outlines knifeLoopFlags
		circles  knifeLoopFlags
		axis     string
		through  bool
		keep     string
		out      string
		asJSON   bool
	)
	fs.Var(&outlines, "outline", "closed outline `u,v;u,v;...` in the plane across -axis, in the other two axes in x, y, z order (y,z for x; x,z for y; x,y for z); repeat for more loops, a loop inside another cuts an island")
	fs.Var(&circles, "circle", "circular outline `u,v,radius[,segments]` (16 segments by default); repeatable")
	fs.StringVar(&axis, "axis", "+z", "side the outlines are seen from: +x, -x, +y, -y, +z or -z")
	fs.BoolVar(&through, "through", false, "cut every face under the outlines, not only the faces turned toward -axis (Blender Cut Through)")
	fs.StringVar(&keep, "keep", string(authormorph.KnifeKeepAll), "faces to keep: all (just cut), outside (punch holes) or inside (keep the cut piece)")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-knife.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("knife takes one model or scene file, got %d arguments", len(args))
		}
		opts := authormorph.KnifeProjectOptions{Axis: axis, Through: through}
		for _, s := range outlines {
			l, err := parseKnifeOutline(s)
			if err != nil {
				return usagef("-outline: %v", err)
			}
			opts.Outlines = append(opts.Outlines, l)
		}
		for _, s := range circles {
			l, err := parseKnifeCircle(s)
			if err != nil {
				return usagef("-circle: %v", err)
			}
			opts.Outlines = append(opts.Outlines, l)
		}
		if len(opts.Outlines) == 0 {
			return usagef("knife needs at least one -outline or -circle")
		}
		k, err := authormorph.ParseKnifeKeep(keep)
		if err != nil {
			return usagef("-keep: %v", err)
		}
		opts.Keep = k
		switch axis {
		case "+x", "-x", "+y", "-y", "+z", "-z", "x", "y", "z":
		default:
			return usagef("-axis must be +x, -x, +y, -y, +z or -z, got %q", axis)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-knife.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := knifeResult{
			result: result{Version: jsonVersion, Command: "knife"},
			Input:  inPath,
			Format: format,
		}

		sc, ds, err := loadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := authormorph.KnifeProjectBuilt(sc.Built, opts)
		if err != nil {
			return err
		}
		doc.KnifeProjectReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err = sceneexportglb.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = encodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = writeMeshFiles(out, sidecars); err != nil {
			return err
		}
		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d outlines from %s, keep %s, %d faces cut, %d edge points, %d inside, %d removed, tris %d -> %d, %d bytes)\n",
				out, rep.Outlines, rep.Axis, rep.Keep, rep.FacesCut, rep.EdgePoints, rep.InsideTriangles, rep.Removed, rep.TrianglesBefore, rep.TrianglesAfter, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
