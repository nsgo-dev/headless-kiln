package clibakemaps

import (
	"errors"
	"flag"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/features"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexport3mf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportcamera"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportdae"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportstep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// meshFormatExts lists the mesh output extensions, for flag help and usage errors.
const MeshFormatExts = clikit.MeshFormatExts

// meshFormat returns the mesh format the extension of path names: glb, obj, stl, ply, 3mf, step (from .step or .stp), fbx, dae, usda, usdc or usdz.
func MeshFormat(path string) (string, bool) { return clikit.MeshFormat(path) }

// meshAxisFlags are the -unit and -up flags of the commands that write mesh files.
type MeshAxisFlags struct{ unit, up string }

func (f *MeshAxisFlags) Define(fs *flag.FlagSet) {
	fs.StringVar(&f.unit, "unit", "", "length `unit` of an .stl, .obj, .ply, .3mf, .step or .fbx output: m, cm, mm or in (default mm for .stl and .3mf, m for .obj, .ply, .step and .fbx)")
	fs.StringVar(&f.up, "up", "", "up `axis` of an .stl, .obj or .ply output: y or z (default z for .stl, as slicers expect, and y for .obj and .ply)")
}

// check refuses the flags for a format that fixes them: .glb, .dae, .usda, .usdc and .usdz are metres with Y up, and .3mf and .step are Z-up.
func (f MeshAxisFlags) Check(format string) error {
	if f.unit != "" {
		if format == "glb" || format == "dae" || IsUSD(format) {
			return clicore.Usagef("-unit does not apply to .%s, which is always in metres", format)
		}
		if _, err := scenecore7.MeshFrame("", f.unit, ""); err != nil {
			return clicore.Usagef("-unit must be m, cm, mm or in, got %q", f.unit)
		}
	}
	if f.up != "" {
		if format != "stl" && format != "obj" && format != "ply" {
			return clicore.Usagef("-up applies only to .stl, .obj and .ply outputs, got a .%s output", format)
		}
		if f.up != "y" && f.up != "z" {
			return clicore.Usagef("-up must be y or z, got %q", f.up)
		}
	}
	return nil
}

// set puts the flags into opts, leaving a unit the caller already chose when -unit is not given.
func (f MeshAxisFlags) InternalSet(opts sceneexportsolid.SolidOptions) sceneexportsolid.SolidOptions {
	if f.unit != "" {
		opts.Unit = f.unit
	}
	opts.Up = f.up
	return opts
}

// fbxSmoothingValue is the -fbx-smoothing flag, checked as it is parsed.
type fbxSmoothingValue struct{ v *scenefbx.FBXSmoothing }

func (f fbxSmoothingValue) String() string {
	if f.v == nil {
		return ""
	}
	return string(*f.v)
}

func (f fbxSmoothingValue) Set(s string) error {
	m, err := scenefbx.ParseFBXSmoothing(s)
	if err != nil {
		return err
	}
	*f.v = m
	return nil
}

// defineFBXSmoothing defines -fbx-smoothing on a command whose -o can name an .fbx and returns the mode to pass as scene.SolidOptions.FBXSmoothing.
func DefineFBXSmoothing(fs *flag.FlagSet) *scenefbx.FBXSmoothing {
	m := scenefbx.FBXSmoothingFace
	fs.Var(fbxSmoothingValue{&m}, "fbx-smoothing", "smoothing `mode` of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off")
	return &m
}

// isUSD reports whether format is one of the Universal Scene Description outputs.
func IsUSD(format string) bool { return format == "usda" || format == "usdc" || format == "usdz" }

// meshDropFix is the fix of the export-attribute-dropped warnings for what scene.MeshFormatDrops says a format output leaves out.
func MeshDropFix(format string) string {
	if sceneexportmesh.FormatKeepsSkins(format) {
		return "write .glb to keep every PBR map"
	}
	if sceneexportmesh.FormatKeepsVertexColours(format) {
		return "write .glb to keep skins, materials and every PBR map"
	}
	return "write .glb to keep skins, vertex colours and every PBR map"
}

// EncodeMeshFile is EncodeClipMeshFile with the clips of b's own models, for a command that edits a model and writes it back.
func EncodeMeshFile(b *scenemodel.Built, format, file, out string, opts sceneexportsolid.SolidOptions) ([]byte, int, []sceneexportmesh.MeshFile, []diag.Diagnostic, error) {
	return EncodeClipMeshFile(b, scenefbx.ModelAnimations(b), modelClipFPS, format, file, out, opts)
}

// modelClipFPS is the rate at which a model's STEP and CUBICSPLINE channels are sampled for an output.
const modelClipFPS = 30

// EncodeStillMeshFile encodes the visible meshes of b to format, any mesh format but glb, which each command writes its own way, for the output file out, and returns the bytes, the triangle count and the files to write beside out: an .obj's material library and base colour maps and the material maps of an .fbx, a .dae, a .usda and a .usdc, named after out; a .usdz packs its maps. It writes no clips and says nothing of those b has. A 3mf or step output reports each object that is not a closed manifold solid as an export-not-solid diagnostic: a warning for 3mf, which is still written, and an error for step, which returns no bytes. file is the source the diagnostics name.
func EncodeStillMeshFile(b *scenemodel.Built, format, file, out string, opts sceneexportsolid.SolidOptions) ([]byte, int, []sceneexportmesh.MeshFile, []diag.Diagnostic, error) {
	notSolid := func(severity string, is sceneexportsolid.SolidIssue) diag.Diagnostic {
		fix := "close the mesh, or write .glb, .obj, .stl or .3mf, which take open meshes"
		if severity == diag.Warning {
			fix = "close the mesh so the slicer does not have to repair it"
		}
		return diag.Diagnostic{
			Severity: severity,
			Code:     diag.CodeExportNotSolid,
			Stage:    diag.StageExport,
			File:     file,
			Object:   is.Object,
			Message:  is.String(),
			Fix:      fix,
		}
	}
	switch format {
	case "obj":
		opts.MTL = strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
		data, files, tris, err := sceneexportmesh.EncodeOBJ(b, opts)
		return data, tris, files, nil, err
	case "fbx":
		opts.MapPrefix = strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
		data, files, tris, err := sceneexportcamera.EncodeFBX(b, nil, opts)
		return data, tris, files, nil, err
	case "dae":
		opts.MapPrefix = strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
		data, files, tris, err := sceneexportdae.EncodeDAE(b, nil, opts)
		return data, tris, files, nil, err
	case "usda":
		opts.Sidecar = strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
		data, files, tris, err := sceneexportcamera.EncodeUSDA(b, opts)
		return data, tris, files, nil, err
	case "usdc":
		opts.Sidecar = strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
		data, files, tris, err := sceneexportcamera.EncodeUSDC(b, opts)
		return data, tris, files, nil, err
	case "usdz":
		opts.Sidecar = strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
		data, tris, err := sceneexportcamera.EncodeUSDZ(b, opts)
		return data, tris, nil, nil, err
	case "stl":
		data, tris, err := sceneexportmesh.EncodeSTL(b, opts)
		return data, tris, nil, nil, err
	case "ply":
		data, tris, err := sceneexportmesh.EncodePLY(b, opts)
		return data, tris, nil, nil, err
	case "3mf":
		data, tris, issues, err := sceneexport3mf.Encode3MF(b, opts)
		var ds []diag.Diagnostic
		for _, is := range issues {
			ds = append(ds, notSolid(diag.Warning, is))
		}
		return data, tris, nil, ds, err
	case "step":
		opts.Surfaces = withFeatureSurfaces(b, opts.Surfaces)
		data, tris, err := sceneexportstep.EncodeSTEP(b, opts)
		if nse, ok := errors.AsType[*sceneexportsolid.NotSolidError](err); ok {
			var ds []diag.Diagnostic
			for _, is := range nse.Issues {
				ds = append(ds, notSolid(diag.Error, is))
			}
			return nil, 0, nil, ds, nil
		}
		return data, tris, nil, nil, err
	}
	return nil, 0, nil, nil, errors.New("unsupported mesh format " + format)
}

// EncodeClipMeshFile is EncodeStillMeshFile for an output that also carries anims, clips on b's nodes, at fps: an .fbx or a .dae writes every clip, a .usda, .usdc or .usdz the first, reporting the others as export-anim-dropped, and the other formats neither clips nor skins, which a model-dropped-content warning names.
func EncodeClipMeshFile(b *scenemodel.Built, anims []scenemodel.GLBAnimation, fps int, format, file, out string, opts sceneexportsolid.SolidOptions) ([]byte, int, []sceneexportmesh.MeshFile, []diag.Diagnostic, error) {
	var ds []diag.Diagnostic
	switch {
	case format == "fbx":
		ds = scenefbx.ShapesDropped(b, anims, file, "the edit")
		opts.MapPrefix = strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
		ds = append(ds, EventsDropped(anims, format, file, EventsFix)...)
		data, files, tris, err := sceneexportcamera.EncodeFBX(b, anims, opts)
		return data, tris, files, ds, err
	case format == "dae":
		ds = scenefbx.ShapesDropped(b, anims, file, "the edit")
		opts.MapPrefix = strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
		ds = append(ds, EventsDropped(anims, format, file, EventsFix)...)
		data, files, tris, err := sceneexportdae.EncodeDAE(b, anims, opts)
		return data, tris, files, ds, err
	case IsUSD(format) && len(anims) > 0:
		ds = append(scenefbx.ShapesDropped(b, anims[:1], file, "the edit"), EventsDropped(anims[:1], format, file, EventsFix)...)
		opts.Animation, opts.FPS = &anims[0], fps
		var left []string
		for _, a := range anims[1:] {
			left = append(left, a.Name)
		}
		if len(left) > 0 {
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Info,
				Code:     diag.CodeExportAnimDropped,
				Stage:    diag.StageExport,
				File:     file,
				Message:  fmt.Sprintf("the .%s output writes the clip %q and leaves out %s", format, anims[0].Name, strings.Join(left, ", ")),
				Fix:      "write .glb, .fbx or .dae to keep every clip",
			})
		}
	case !sceneexportmesh.FormatKeepsSkins(format):
		lost := scenefbx.Rig{Skins: scenefbx.CountSkins(b)}
		for _, a := range anims {
			lost.Clips = append(lost.Clips, a.Name)
		}
		ds = lost.Dropped(file, "the ."+format+" output", "write .glb, .fbx or .dae to keep skins and clips")
	}
	data, tris, files, eds, err := EncodeStillMeshFile(b, format, file, out, opts)
	return data, tris, files, append(ds, eds...), err
}

// loadGLBBytes loads glb, a .glb a command made on the way to another mesh format, as a scene holding it as the model object name, whose clips scene.ModelClips reads back.
func LoadGLBBytes(glb []byte, name string) (*sceneclothedit1.Scene, error) {
	name = clicore.SanitizeFilePart(name)
	file := name + ".glb"
	sc, ds, err := sceneclothedit1.LoadBytes(name+".scene.yaml", scenecore8.WrapModelYAML(name, name, file), scenecore2.LoadOptions{FS: fstest.MapFS{file: {Data: glb}}, SkipAutoLightmaps: true})
	if err == nil && diag.HasErrors(ds) {
		for _, d := range ds {
			if d.Severity == diag.Error {
				err = errors.New(d.Message)
				break
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("reading back the .glb: %w", err)
	}
	return sc, nil
}

// ExportModelGLB writes the .glb file glb to out in the mesh format out's extension names, any but .glb, with its clips where the format holds them, and returns the files it wrote beside out and a warning for each thing the format leaves out (clikit.IO.ExportModel). A model the format cannot hold, such as an open mesh in a .step, is an error, and nothing is written.
func ExportModelGLB(glb, out string) ([]string, []diag.Diagnostic, error) {
	format, ok := MeshFormat(out)
	if !ok {
		return nil, nil, fmt.Errorf("%s must end with %s", out, MeshFormatExts)
	}
	data, err := os.ReadFile(glb)
	if err != nil {
		return nil, nil, err
	}
	stem := strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
	sc, err := LoadGLBBytes(data, stem)
	if err != nil {
		return nil, nil, err
	}
	ds := append(MeshDropDiagnostics(sc.Built, format, "", out), ModelDrops(sc, format, out, nil, false)...)
	data, _, files, eds, err := EncodeMeshFile(sc.Built, format, out, out, sceneexportsolid.SolidOptions{Name: stem})
	if err != nil {
		return nil, nil, err
	}
	for _, d := range eds {
		if d.Severity == diag.Error {
			return nil, nil, fmt.Errorf("%s: %s; %s", out, d.Message, d.Fix)
		}
	}
	if err := mediaexr.WriteFile(out, data); err != nil {
		return nil, nil, err
	}
	sidecars, err := WriteMeshFiles(out, files)
	return sidecars, append(ds, eds...), err
}

// writeMeshFiles writes files beside the mesh file out and returns their paths.
func WriteMeshFiles(out string, files []sceneexportmesh.MeshFile) ([]string, error) {
	var paths []string
	for _, f := range files {
		p := filepath.Join(filepath.Dir(out), f.Name)
		if err := mediaexr.WriteFile(p, f.Data); err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, nil
}

// withFeatureSurfaces adds to hints, for every visible drawable it lacks, the cylinders internal/features recognises on the drawable's meshes, so that STEP export writes them as cylindrical faces where their facets lie exactly on one. Drawables in hints, such as CAD parts, keep the surfaces they were built with.
func withFeatureSurfaces(b *scenemodel.Built, hints map[*scenemodel.Drawable]scenecore.DrawableSurfaces) map[*scenemodel.Drawable]scenecore.DrawableSurfaces {
	out := maps.Clone(hints)
	if out == nil {
		out = map[*scenemodel.Drawable]scenecore.DrawableSurfaces{}
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || d.Skin != nil {
			continue
		}
		if _, ok := out[d]; ok {
			continue
		}
		if ds, ok := drawableCylinders(d); ok {
			out[d] = ds
		}
	}
	return out
}

// drawableCylinders recognises cylinders on d's parts in mesh coordinates and refits each exactly to the triangles that face away from or toward its axis within one facet's turn of it.
func drawableCylinders(d *scenemodel.Drawable) (scenecore.DrawableSurfaces, bool) {
	var all [][3]cadcore.Vec3
	tri := func(m render3d.Mesh, t int) ([3]cadcore.Vec3, bool) {
		var out [3]cadcore.Vec3
		for k := range 3 {
			i := t*3 + k
			if len(m.Indices) >= 3 {
				i = int(m.Indices[i])
			}
			if i >= len(m.Positions) {
				return out, false
			}
			p := m.Positions[i]
			out[k] = cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
		}
		return out, true
	}
	count := func(m render3d.Mesh) int {
		if len(m.Indices) >= 3 {
			return len(m.Indices) / 3
		}
		return len(m.Positions) / 3
	}
	for _, p := range d.Parts {
		if p.Skin != nil {
			return scenecore.DrawableSurfaces{}, false
		}
		for t := range count(p.Mesh) {
			if tr, ok := tri(p.Mesh, t); ok {
				all = append(all, tr)
			}
		}
	}
	m := features.Weld(all)
	if len(m.Tris) == 0 {
		return scenecore.DrawableSurfaces{}, false
	}
	found := features.AnalyzeMesh("", "m", m).Cylinders
	if len(found) == 0 {
		return scenecore.DrawableSurfaces{}, false
	}
	ds := scenecore.DrawableSurfaces{Parts: make([][]int32, len(d.Parts))}
	for pi := range d.Parts {
		ids := make([]int32, count(d.Parts[pi].Mesh))
		for i := range ids {
			ids[i] = -1
		}
		ds.Parts[pi] = ids
	}
	hasAny := false
	for _, c := range found {
		axis := cadcore.Vec3{X: c.Axis[0], Y: c.Axis[1], Z: c.Axis[2]}.Norm()
		centre := cadcore.Vec3{X: c.Center[0], Y: c.Center[1], Z: c.Center[2]}
		facets := max(c.Facets, 8)
		span := 1.5 * 2 * math.Pi / float64(facets)
		loose := max(0.02*c.Radius, 1e-9)
		type ref struct{ part, tri int }
		var claimed []ref
		var pts []cadcore.Vec3
		var dirSum cadcore.Vec3
		for pi, p := range d.Parts {
			for t := range count(p.Mesh) {
				tr, ok := tri(p.Mesh, t)
				if !ok || ds.Parts[pi][t] >= 0 {
					continue
				}
				n := tr[1].Sub(tr[0]).Cross(tr[2].Sub(tr[0]))
				if n.LenSq() == 0 || math.Abs(n.Norm().Dot(axis)) > 0.02 {
					continue
				}
				on := true
				var angles [3]float64
				u, v := perpendicular(axis)
				for k, q := range tr {
					r := q.Sub(centre)
					r = r.Sub(axis.Scale(r.Dot(axis)))
					if math.Abs(r.Len()-c.Radius) > loose {
						on = false
						break
					}
					angles[k] = math.Atan2(r.Dot(v), r.Dot(u))
				}
				if !on || angularSpan(angles) > span {
					continue
				}
				claimed = append(claimed, ref{pi, t})
				// The facets' edges along the axis are the cylinder's own lines, so they give its exact direction and their ends lie exactly on it.
				for k := range 3 {
					e := tr[(k+1)%3].Sub(tr[k])
					if l := e.Len(); l > 0 && 1-math.Abs(e.Dot(axis))/l < 1e-6 {
						if e.Dot(axis) < 0 {
							e = e.Neg()
						}
						dirSum = dirSum.Add(e)
						pts = append(pts, tr[k], tr[(k+1)%3])
					}
				}
			}
		}
		if len(claimed) == 0 {
			continue
		}
		if dirSum.LenSq() > 0 {
			axis = dirSum.Norm()
		}
		s, ok := fitCylinderExact(pts, axis, centre)
		if !ok {
			continue
		}
		id := int32(len(ds.Surfaces))
		ds.Surfaces = append(ds.Surfaces, s)
		for _, r := range claimed {
			ds.Parts[r.part][r.tri] = id
		}
		hasAny = true
	}
	return ds, hasAny
}

// fitCylinderExact fits a circle to pts projected along axis, dropping the worst points until every one left is within a ten-millionth of the radius of it.
func fitCylinderExact(pts []cadcore.Vec3, axis, near cadcore.Vec3) (scenecore.Surface, bool) {
	u, v := perpendicular(axis)
	var cx, cy, r float64
	use := pts
	for round := 0; ; round++ {
		if len(use) < 3 || round == 16 {
			return scenecore.Surface{}, false
		}
		var mx, my float64
		for _, p := range use {
			mx += p.Dot(u)
			my += p.Dot(v)
		}
		mx /= float64(len(use))
		my /= float64(len(use))
		var sxx, sxy, syy, sxz, syz, sz float64
		for _, p := range use {
			x, y := p.Dot(u)-mx, p.Dot(v)-my
			z := x*x + y*y
			sxx, sxy, syy = sxx+x*x, sxy+x*y, syy+y*y
			sxz, syz, sz = sxz+x*z, syz+y*z, sz+z
		}
		det := sxx*syy - sxy*sxy
		if det == 0 {
			return scenecore.Surface{}, false
		}
		dd := (-sxz*syy + syz*sxy) / det
		ee := (-syz*sxx + sxz*sxy) / det
		r2 := (dd*dd+ee*ee)/4 + sz/float64(len(use))
		if r2 <= 0 {
			return scenecore.Surface{}, false
		}
		cx, cy, r = mx-dd/2, my-ee/2, math.Sqrt(r2)
		worst := 0.0
		res := make([]float64, len(use))
		for i, p := range use {
			res[i] = math.Abs(math.Hypot(p.Dot(u)-cx, p.Dot(v)-cy) - r)
			worst = max(worst, res[i])
		}
		if worst <= 1e-7*r {
			break
		}
		var kept []cadcore.Vec3
		for i, p := range use {
			if res[i] <= worst/2 {
				kept = append(kept, p)
			}
		}
		use = kept
	}
	h := near.Dot(axis)
	origin := u.Scale(cx).Add(v.Scale(cy)).Add(axis.Scale(h))
	vec := func(p cadcore.Vec3) [3]float64 { return [3]float64{p.X, p.Y, p.Z} }
	return scenecore.Surface{Kind: sceneexportstep.SurfaceCylinder, Origin: vec(origin), Axis: vec(axis), Ref: vec(u), Radius: r}, true
}

// perpendicular returns two unit vectors perpendicular to a and to each other.
func perpendicular(a cadcore.Vec3) (u, v cadcore.Vec3) {
	helper := cadcore.Vec3{X: 1}
	if math.Abs(a.X) > 0.9 {
		helper = cadcore.Vec3{Y: 1}
	}
	u = a.Cross(helper).Norm()
	return u, a.Cross(u).Norm()
}

// angularSpan is the smallest arc holding all three angles.
func angularSpan(a [3]float64) float64 {
	best := 2 * math.Pi
	for i := range 3 {
		far := 0.0
		for j := range 3 {
			d := math.Mod(a[j]-a[i]+4*math.Pi, 2*math.Pi)
			far = max(far, d)
		}
		best = min(best, far)
	}
	return best
}
