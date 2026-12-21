package meshsc

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MeshsculptCommand = &clikit.Command{
	Name:    "meshsculpt",
	Args:    "<model.glb|.gltf|.obj|.stl>",
	Summary: "Sculpt an existing mesh with brush strokes: draw, clay, inflate, crease, grab, flatten, smooth or pinch along world-space polylines, with falloff curves, mirror symmetry, front-face and connected masks, and local splitting of the triangles a stroke stretches",
	Define:  msculptDefine,
}

const (
	msculptDefaultRadius   = 0.05
	msculptDefaultStrength = 0.5
	msculptDefaultSpacing  = 0.25
)

type msculptResult struct {
	clikit.Result
	SculptReport
}

type msculptStrokeList []string

func (l *msculptStrokeList) String() string { return strings.Join(*l, " | ") }

func (l *msculptStrokeList) Set(v string) error {
	*l = append(*l, v)
	return nil
}

func msculptDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		strokes      msculptStrokeList
		brush        string
		radius       float64
		strength     float64
		falloff      string
		spacing      float64
		symmetry     string
		frontFaces   bool
		connected    bool
		invert       bool
		remesh       float64
		maxTriangles int
		outPath      string
		asJSON       bool
	)
	fs.Var(&strokes, "stroke", "world-space `polyline` of x,y,z points separated by semicolons or spaces, each optionally x,y,z,radius or x,y,z,radius,strength (repeatable; required); a stamp centre within its radius of the surface moves onto the nearest point of it, and one farther off does nothing")
	fs.StringVar(&brush, "brush", SculptDraw, "`brush`: draw (raise along the area normal), clay (build up to a plane above the area), inflate (push along each vertex normal), crease (cut a groove and pinch it sharp), grab (drag from the first point to the last), flatten (toward the area plane), smooth (toward the neighbours' mean), pinch (toward the stroke)")
	fs.Float64Var(&radius, "radius", msculptDefaultRadius, "brush radius in `metres` for points that give none (> 0)")
	fs.Float64Var(&strength, "strength", 0, "brush `strength` for points that give none (> 0): how far a stroke moves the surface as a fraction of the radius for draw, inflate and crease's depth, clay's height, the fraction of the way to the target for flatten, smooth and pinch, and of the drag for grab; at most 1 for clay, crease, flatten, smooth and pinch (default 0.5, 1 for grab)")
	fs.StringVar(&falloff, "falloff", "smooth", "falloff `curve` from the stamp centre to its radius: smooth, sphere, root, sharp, linear or constant")
	fs.Float64Var(&spacing, "spacing", msculptDefaultSpacing, "distance between stamps along a stroke as a `fraction` of the radius in (0, 1]; a stroke applies about its strength wherever it passes, however densely it is stamped")
	fs.StringVar(&symmetry, "symmetry", "", "mirror every stamp across the world planes through the origin normal to these `axes`: any of x, y and z")
	fs.BoolVar(&frontFaces, "front-faces", false, "only move vertices whose normal faces the same way as the surface under the stamp centre, so a stroke on one side of a thin part leaves the other side alone")
	fs.BoolVar(&connected, "connected", false, "only move vertices joined to the surface under the stamp centre by edges inside the radius, so a stroke leaves nearby separate parts alone")
	fs.BoolVar(&invert, "invert", false, "reverse draw, clay, inflate, crease, flatten and pinch (push in, carve, deflate, raise a ridge, exaggerate relief, spread)")
	fs.Float64Var(&remesh, "remesh", 0, "split every edge a stroke stretches beyond this `ratio` of the input's local edge length (in (1, 10]; 0 keeps the topology), so drawn-out areas keep their detail; refused on skinned parts")
	fs.IntVar(&maxTriangles, "max-triangles", 0, "cap on the triangles -remesh may grow the model to (`N`; 0 means four times the input); the JSON says remeshCapped when it stops there")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshsculpt takes one model file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshsculpt needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o %q must end with .glb", outPath)
		}
		if len(strokes) == 0 {
			return clikit.Usagef("meshsculpt needs at least one -stroke")
		}
		b, err := ParseSculptBrush(brush)
		if err != nil {
			return clikit.Usagef("-brush: %v", err)
		}
		strengthSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "strength" {
				strengthSet = true
			}
		})
		if !strengthSet {
			strength = msculptDefaultStrength
			if b == SculptGrab {
				strength = 1
			}
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
			return clikit.Usagef("-strength must be finite and > 0, got %v", strength)
		}
		opts := SculptOptions{
			Brush:        b,
			Falloff:      falloff,
			Spacing:      spacing,
			Symmetry:     symmetry,
			FrontFaces:   frontFaces,
			Connected:    connected,
			Invert:       invert,
			Remesh:       remesh,
			MaxTriangles: maxTriangles,
		}
		for i, s := range strokes {
			pts, err := ParseSculptStroke(s, radius, strength)
			if err != nil {
				return clikit.Usagef("-stroke %d: %v", i+1, err)
			}
			opts.Strokes = append(opts.Strokes, pts)
		}
		if err := msculptValidate(&opts); err != nil {
			return clikit.Usagef("%v", err)
		}

		rep, err := SculptGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}
		doc := msculptResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "meshsculpt"},
			SculptReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, %d strokes, %d stamps, %d vertices moved, max %.4gm, %d edges split, %d -> %d triangles)\n",
				rep.Output, rep.Brush, rep.Strokes, rep.Stamps, rep.VerticesMoved, rep.MaxDisplacement, rep.EdgesSplit, rep.TrianglesBefore, rep.TrianglesAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// SculptGLB loads the model at inPath, applies opts' strokes with SculptBuilt and writes the result to outPath as a GLB, atomically.
func SculptGLB(inPath, outPath string, opts SculptOptions) (SculptReport, error) {
	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return SculptReport{}, fmt.Errorf("meshsculpt: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return SculptReport{}, fmt.Errorf("meshsculpt: %w", err)
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return SculptReport{}, fmt.Errorf("meshsculpt: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return SculptReport{}, fmt.Errorf("meshsculpt: load %s: %s", inPath, d.Message)
			}
		}
		return SculptReport{}, errors.New("meshsculpt: load " + inPath + ": empty scene")
	}
	var anims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		anims = append(anims, mc.Animation)
	}
	rep, err := SculptBuilt(sc.Built, opts)
	if err != nil {
		return rep, err
	}
	glb, _, err := sceneexportglb.ExportGLB(sc.Built, anims)
	if err != nil {
		return rep, fmt.Errorf("meshsculpt: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return rep, fmt.Errorf("meshsculpt: %w", err)
	}
	if err := mediaexr.WriteFile(outPath, glb); err != nil {
		return rep, fmt.Errorf("meshsculpt: %w", err)
	}
	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}
