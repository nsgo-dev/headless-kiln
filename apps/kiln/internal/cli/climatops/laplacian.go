package climatops

import (
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelaplaciandeform"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var LaplacianCommand = &cliassemble2.Command{
	Name:    "laplacian",
	Args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Blender-style Laplacian Deform: pin anchor regions, move handle regions, and let the rest follow while keeping its surface detail (cotangent Laplacian with as-rigid-as-possible rotation iterations)",
	Define:  defineLaplacian,
}

type LaplacianResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	scenelaplaciandeform.LaplacianDeformReport
}

type laplacianRegionList []string

func (l *laplacianRegionList) String() string { return strings.Join(*l, " | ") }

func (l *laplacianRegionList) Set(v string) error {
	*l = append(*l, v)
	return nil
}

func defineLaplacian(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		anchors   laplacianRegionList
		handles   laplacianRegionList
		groupsIn  string
		translate string
		rotate    string
		scaleStr  string
		repeat    int
		out       string
		asJSON    bool
	)
	fs.Var(&anchors, "anchor", "pinned `region`: a -groups vertex group name, box:minx,miny,minz..maxx,maxy,maxz or sphere:x,y,z,r (repeatable; required)")
	fs.Var(&handles, "handle", "moved `region`, in the same forms as -anchor (repeatable; required)")
	fs.StringVar(&groupsIn, "groups", "", "YAML `file` whose vertexGroups (the *.modifiers.yaml format of kiln stack) name regions for -anchor and -handle")
	fs.StringVar(&translate, "translate", "", "move the handle by `x,y,z` world units")
	fs.StringVar(&rotate, "rotate", "", "rotate the handle about its centroid by `axis,deg`: x, y or z, or ax,ay,az, then degrees")
	fs.StringVar(&scaleStr, "scale", "", "scale the handle about its centroid by `s` or sx,sy,sz")
	fs.IntVar(&repeat, "repeat", scenelaplaciandeform.DefaultLaplacianRepeat, fmt.Sprintf("rotation-estimation `iterations` after the first solve (0-%d); more keeps detail better under rotation", scenelaplaciandeform.MaxLaplacianRepeat))
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-laplacian.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("laplacian takes one model or scene file, got %d arguments", len(args))
		}
		if len(anchors) == 0 {
			return clicore.Usagef("laplacian needs at least one -anchor region")
		}
		if len(handles) == 0 {
			return clicore.Usagef("laplacian needs at least one -handle region")
		}
		if repeat < 0 || repeat > scenelaplaciandeform.MaxLaplacianRepeat {
			return clicore.Usagef("-repeat must be between 0 and %d, got %d", scenelaplaciandeform.MaxLaplacianRepeat, repeat)
		}
		var groups map[string]scenecore5.MaskSpec
		if strings.TrimSpace(groupsIn) != "" {
			spec, err := sceneclothproxy.LoadModifierStackFile(groupsIn)
			if err != nil {
				return fmt.Errorf("-groups %s: %w", groupsIn, err)
			}
			groups = spec.VertexGroups
		}
		opts := scenelaplaciandeform.LaplacianDeformOptions{Repeat: repeat}
		for _, r := range anchors {
			m, err := parseLaplacianRegion(r, groups)
			if err != nil {
				return clicore.Usagef("-anchor: %v", err)
			}
			opts.Anchor = append(opts.Anchor, m)
		}
		for _, r := range handles {
			m, err := parseLaplacianRegion(r, groups)
			if err != nil {
				return clicore.Usagef("-handle: %v", err)
			}
			opts.Handle = append(opts.Handle, m)
		}
		if translate != "" {
			v, err := clispatial.ParseVec3CSV(translate)
			if err != nil {
				return clicore.Usagef("-translate: %v", err)
			}
			opts.Translate = v
		}
		if rotate != "" {
			axis, deg, err := parseLaplacianRotate(rotate)
			if err != nil {
				return clicore.Usagef("-rotate: %v", err)
			}
			opts.RotateAxis, opts.RotateDeg = axis, deg
		}
		if scaleStr != "" {
			s, err := parseLaplacianScale(scaleStr)
			if err != nil {
				return clicore.Usagef("-scale: %v", err)
			}
			opts.Scale = s
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-laplacian.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := LaplacianResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "laplacian"},
			Input:      inPath,
			Format:     format,
		}
		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := sceneclothproxy.ApplyLaplacianDeform(context.Background(), sc.Built, opts)
		if err != nil {
			return err
		}
		doc.LaplacianDeformReport = rep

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
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
			return err
		}
		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (anchors=%d handles=%d free=%d repeat=%d max-disp=%.4fm mean-disp=%.4fm, %d bytes)\n",
				out, rep.AnchorVertices, rep.HandleVertices, rep.FreeVertices, rep.Repeat, rep.MaxDisplacement, rep.MeanDisplacement, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// parseLaplacianRegion reads box:min..max, sphere:x,y,z,r or a vertex group name from groups.
func parseLaplacianRegion(s string, groups map[string]scenecore5.MaskSpec) (scenecore5.MaskSpec, error) {
	s = strings.TrimSpace(s)
	kind, rest, hasKind := strings.Cut(s, ":")
	switch {
	case s == "":
		return scenecore5.MaskSpec{}, fmt.Errorf("empty region")
	case hasKind && kind == "box":
		lo, hi, ok := strings.Cut(rest, "..")
		if !ok {
			return scenecore5.MaskSpec{}, fmt.Errorf("box wants minx,miny,minz..maxx,maxy,maxz, got %q", rest)
		}
		mn, err := clispatial.ParseVec3CSV(lo)
		if err != nil {
			return scenecore5.MaskSpec{}, fmt.Errorf("box min: %v", err)
		}
		mx, err := clispatial.ParseVec3CSV(hi)
		if err != nil {
			return scenecore5.MaskSpec{}, fmt.Errorf("box max: %v", err)
		}
		m := scenecore5.MaskSpec{Type: sceneclothproxy.MaskBox, Min: mn, Max: mx}
		return m, sceneclothproxy.ValidateMaskSpec(m)
	case hasKind && kind == "sphere":
		vs, err := clispatial.ParseFloatList(rest)
		if err != nil || len(vs) != 4 {
			return scenecore5.MaskSpec{}, fmt.Errorf("sphere wants x,y,z,r, got %q", rest)
		}
		m := scenecore5.MaskSpec{Type: sceneclothproxy.MaskSphere, Center: [3]float64{vs[0], vs[1], vs[2]}, Radius: vs[3]}
		return m, sceneclothproxy.ValidateMaskSpec(m)
	case hasKind:
		return scenecore5.MaskSpec{}, fmt.Errorf("unknown region kind %q (want box, sphere or a -groups vertex group)", kind)
	}
	m, ok := groups[s]
	if !ok {
		if groups == nil {
			return scenecore5.MaskSpec{}, fmt.Errorf("vertex group %q needs -groups <file.yaml>", s)
		}
		return scenecore5.MaskSpec{}, fmt.Errorf("unknown vertex group %q", s)
	}
	return m, nil
}

func parseLaplacianRotate(s string) ([3]float64, float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	var axis [3]float64
	switch {
	case len(parts) == 2:
		switch strings.ToLower(strings.TrimSpace(parts[0])) {
		case "x":
			axis = [3]float64{1, 0, 0}
		case "y":
			axis = [3]float64{0, 1, 0}
		case "z":
			axis = [3]float64{0, 0, 1}
		default:
			return axis, 0, fmt.Errorf("axis must be x, y or z, got %q", parts[0])
		}
	case len(parts) == 4:
		v, err := clispatial.ParseVec3CSV(strings.Join(parts[:3], ","))
		if err != nil {
			return axis, 0, err
		}
		if v[0] == 0 && v[1] == 0 && v[2] == 0 {
			return axis, 0, fmt.Errorf("axis must not be zero")
		}
		axis = v
	default:
		return axis, 0, fmt.Errorf("want axis,deg or ax,ay,az,deg, got %q", s)
	}
	deg, err := strconv.ParseFloat(strings.TrimSpace(parts[len(parts)-1]), 64)
	if err != nil || math.IsNaN(deg) || math.IsInf(deg, 0) {
		return axis, 0, fmt.Errorf("invalid degrees %q", parts[len(parts)-1])
	}
	return axis, deg, nil
}

func parseLaplacianScale(s string) ([3]float64, error) {
	vs, err := clispatial.ParseFloatList(s)
	if err != nil {
		return [3]float64{}, err
	}
	var out [3]float64
	switch len(vs) {
	case 1:
		out = [3]float64{vs[0], vs[0], vs[0]}
	case 3:
		out = [3]float64{vs[0], vs[1], vs[2]}
	default:
		return out, fmt.Errorf("want s or sx,sy,sz, got %q", s)
	}
	for _, v := range out {
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return out, fmt.Errorf("scale must be positive and finite, got %q", s)
		}
	}
	return out, nil
}
