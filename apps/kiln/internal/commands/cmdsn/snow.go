package cmdsn

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/snowcover"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var SnowCommand = &clikit.Command{
	Name:    "snow",
	OutExts: []string{".glb", ".scene.yaml"},
	Args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Lay a closed shell of snow, moss, sand or ash on the surfaces of a model or scene that face the sky, tapering at its edges and hanging a lip over them",
	Define:  snowDefine,
}

// SnowObject is one scene object's cover.
type SnowObject struct {
	Object string `json:"object"`
	// Model is the shell's .glb, which the written scene draws as a child of the object.
	Model   string `json:"model,omitempty"`
	Skipped string `json:"skipped,omitempty"`
	snowcover.Stats
}

// SnowResult is kiln snow's -json document; its statistics are the total over every object.
type SnowResult struct {
	clikit.Result
	Input    string `json:"input"`
	Output   string `json:"output,omitempty"`
	Material string `json:"material"`
	// Edge is the grid spacing in metres the shell was sampled at, about its edge length.
	Edge float64 `json:"edge"`
	snowcover.Stats
	Objects []SnowObject `json:"objects,omitempty"`
}

func snowDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	o := snowcover.DefaultOptions()
	var (
		out, dir, material, color string
		thickness                 float64
		only, asJSON              bool
	)
	names := make([]string, len(snowcover.Materials))
	for i, m := range snowcover.Materials {
		names[i] = m.Name
	}
	fs.StringVar(&out, "o", "", "output `file`: for a model, the .glb with the shell added (default out/<name>-<material>.glb); for a scene, a new .scene.yaml beside it (default <name>-<material>.scene.yaml), with each object's shell in <scene name>.<object>.glb beside it, drawn as its child <object>_<material>, or its sibling where it is a CSG primitive or scaled unevenly")
	fs.StringVar(&dir, "dir", "0,1,0", "cover `direction` the receiving surfaces face, x,y,z or an axis such as y or -z")
	fs.Float64Var(&o.Angle, "angle", o.Angle, "largest angle in `degrees` between a receiving surface's normal and the cover direction, below 90")
	fs.Float64Var(&thickness, "thickness", 0, "cover depth in `metres` where fully exposed (default the material's: "+materialThicknesses()+")")
	fs.Float64Var(&o.Coverage, "coverage", o.Coverage, "`share` of the receiving surface covered, 0-1; below 1 noise leaves bare patches")
	fs.Float64Var(&o.Noise, "noise", o.Noise, "`amount` the depth varies, 0-1")
	fs.Float64Var(&o.NoiseScale, "noise-scale", o.NoiseScale, "size in `metres` of the depth noise's features; bare patches are twice as large")
	fs.Float64Var(&o.Lip, "lip", o.Lip, "how far in `metres` the cover hangs over the edges it lies on")
	fs.Float64Var(&o.Edge, "edge", 0, "shell edge `length` in metres, independent of the source's tessellation (default from -thickness, -lip and the model's size)")
	fs.IntVar(&o.Rays, "rays", o.Rays, fmt.Sprintf("sky `rays` each sample casts in a cone around the cover direction, 1-%d", snowcover.MaxRays))
	fs.Float64Var(&o.Sky, "sky", o.Sky, "`share` of sky rays that must escape for a surface to receive, 0-1; the depth scales with the share")
	fs.Int64Var(&o.Seed, "seed", o.Seed, "`seed` of the sky rays and the noise")
	fs.StringVar(&material, "material", names[0], "material `preset`: "+strings.Join(names, ", "))
	fs.StringVar(&color, "color", "", "base `color` as sRGB #RRGGBB instead of the material's")
	fs.BoolVar(&only, "only", false, "for a model, write the shell alone instead of the model with it")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("snow takes one model or scene file, got %d arguments", len(args))
		}
		in := args[0]
		mat, ok := snowcover.MaterialNamed(material)
		if !ok {
			return clikit.Usagef("-material must be one of %s, got %q", strings.Join(names, ", "), material)
		}
		if color != "" {
			mat.Color = color
		}
		base, err := linearColor(mat.Color)
		if err != nil {
			return clikit.Usagef("-color must be #RRGGBB, got %q", color)
		}
		d, err := parseDir(dir)
		if err != nil {
			return clikit.Usagef("-dir: %v", err)
		}
		o.Dir = d
		o.Thickness = mat.Thickness
		if thickness != 0 {
			o.Thickness = thickness
		}
		if err := o.Validate(); err != nil {
			return clikit.Usagef("%v", err)
		}
		ext := strings.ToLower(filepath.Ext(in))
		isScene := ext == ".yaml" || ext == ".yml"
		stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
		if isScene {
			stem = strings.TrimSuffix(stem, ".scene")
			if only {
				return clikit.Usagef("-only needs a model; a scene's shells are written as models of their own")
			}
			if out == "" {
				out = filepath.Join(filepath.Dir(in), stem+"-"+mat.Name+".scene.yaml")
			}
			if !strings.HasSuffix(out, ".scene.yaml") {
				return clikit.Usagef("-o %q must end with .scene.yaml for a scene", out)
			}
			src, err := filepath.Abs(in)
			if err != nil {
				return err
			}
			dst, err := filepath.Abs(out)
			if err != nil {
				return err
			}
			if filepath.Dir(src) != filepath.Dir(dst) {
				return clikit.Usagef("-o must be beside the input scene, so its model paths still resolve")
			}
			if src == dst {
				return clikit.Usagef("-o must be a new scene, not the input")
			}
		} else {
			if out == "" {
				out = filepath.Join("out", stem+"-"+mat.Name+".glb")
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clikit.Usagef("-o %q must end with .glb", out)
			}
		}

		doc := SnowResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "snow"}, Input: in, Material: mat.Name}
		part := snowPart{name: mat.Name, color: base, mat: mat}
		if isScene {
			err = snowScene(in, out, o, part, &doc)
		} else {
			err = snowModel(in, out, only, o, part, &doc)
		}
		if err != nil {
			return err
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			if doc.Output == "" {
				fmt.Fprintf(w, "no surface receives the %s (%.0f%% of the facing area is occluded)\n", mat.Name, 100*doc.OccludedFraction)
				return
			}
			fmt.Fprintf(w, "%s (%s on %.3g m², %d tris, up to %.3g m deep, %.0f%% of the facing area occluded)\n", doc.Output, mat.Name, doc.ReceivingArea, doc.Triangles, doc.MaxThickness, 100*doc.OccludedFraction)
			for _, ob := range doc.Objects {
				if ob.Model != "" {
					fmt.Fprintf(w, "  %s: %s (%d tris)\n", ob.Object, ob.Model, ob.Triangles)
				}
			}
		})
	}
}

func materialThicknesses() string {
	var b strings.Builder
	for i, m := range snowcover.Materials {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s %g", m.Name, m.Thickness)
	}
	return b.String()
}

// snowModel covers the model at in as one owner and writes it, or the shell alone with only, to out.
func snowModel(in, out string, only bool, o snowcover.Options, part snowPart, doc *SnowResult) error {
	abs, err := filepath.Abs(in)
	if err != nil {
		return err
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(abs)), filepath.Base(abs), scenecore2.ImportOptions{})
	doc.Diagnostics = append(doc.Diagnostics, ds...)
	if err != nil {
		return fmt.Errorf("snow: load %s: %w", in, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return fmt.Errorf("snow: load %s: the model has errors", in)
	}
	var tris []snowcover.Tri
	for _, m := range sceneclothedit3.WorldMeshes(sc) {
		tris = appendTris(tris, m.Verts, m.Tris, 0, false)
	}
	res, err := snowcover.Build(context.Background(), tris, 1, o)
	if err != nil {
		return err
	}
	doc.Edge, doc.Stats = res.Edge, res.Total
	if len(res.Shells) == 0 {
		return nil
	}
	mesh := shellMesh(res.Shells[0], nil)
	out3 := sc.Built
	var anims []scenemodel.GLBAnimation
	if only {
		root := scene3d.NewNode("main")
		node := scene3d.NewNode(part.name)
		if err := root.AddChild(node); err != nil {
			return err
		}
		out3 = &scenemodel.Built{
			Layers:    map[string]*scene3d.Node{"main": root},
			Objects:   map[string]*scene3d.Node{part.name: node},
			Drawables: []*scenemodel.Drawable{{Node: node, Object: part.name, Parts: []scenemodel.Part{part.part(mesh, 0, 0)}}},
			Meshes:    1,
			Materials: 1,
		}
	} else {
		clips, _ := scenefbx.ModelClips(sc.Built, 30)
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}
		root := out3.Layers["main"]
		if root == nil {
			for _, l := range out3.Layers {
				if l != nil {
					root = l
					break
				}
			}
		}
		if root == nil {
			return errors.New("snow: the model has no layer to add the shell to")
		}
		if w := root.WorldMatrix(); w != math3d.Mat4Identity() {
			mesh = shellMesh(res.Shells[0], &w)
		}
		var nextMesh, nextMat uint32
		for _, d := range out3.Drawables {
			if d == nil {
				continue
			}
			for _, p := range d.Parts {
				nextMesh = max(nextMesh, p.MeshID+1)
				nextMat = max(nextMat, p.MaterialID+1)
			}
		}
		if out3.Objects == nil {
			out3.Objects = map[string]*scene3d.Node{}
		}
		name := part.name
		for i := 2; out3.Objects[name] != nil; i++ {
			name = fmt.Sprintf("%s_%d", part.name, i)
		}
		node := scene3d.NewNode(name)
		if err := root.AddChild(node); err != nil {
			return err
		}
		out3.Objects[name] = node
		out3.Drawables = append(out3.Drawables, &scenemodel.Drawable{Node: node, Object: name, Parts: []scenemodel.Part{part.part(mesh, nextMesh, nextMat)}})
		out3.Meshes++
		out3.Materials++
	}
	glb, _, err := sceneexportglb.ExportGLB(out3, anims)
	if err != nil {
		return fmt.Errorf("snow: export glb: %w", err)
	}
	if err := writeOut(out, glb); err != nil {
		return err
	}
	doc.Output = out
	return nil
}

// snowScene covers every object of the scene at in, with all of them hiding the sky from each other, writes each object's shell beside out and writes out as the scene with the shells added as children. Nothing is written until the new scene has encoded and validated, and a failed write takes back the files before it.
func snowScene(in, out string, o snowcover.Options, part snowPart, doc *SnowResult) error {
	raw, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	if err := sceneclothedit1.ModelSourceError(in); err != nil {
		return err
	}
	sdoc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: in})
	if err != nil {
		return fmt.Errorf("snow: parse scene %s: %w", in, err)
	}
	sc, ds, err := sceneclothedit1.Load(in, scenecore2.LoadOptions{})
	doc.Diagnostics = append(doc.Diagnostics, ds...)
	if err != nil {
		return fmt.Errorf("snow: load %s: %w", in, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return fmt.Errorf("snow: load %s: the scene has errors", in)
	}
	meshes := sceneclothedit3.WorldMeshes(sc)
	suffix := "_" + part.name
	var tris []snowcover.Tri
	objects := make([]SnowObject, len(meshes))
	for i, m := range meshes {
		objects[i].Object = m.Object
		switch {
		case sceneobject.FindObjectDoc(sdoc, m.Object) == nil:
			objects[i].Skipped = "not an object of the scene file"
		case sceneobject.FindObjectDoc(sdoc, m.Object+suffix) != nil:
			objects[i].Skipped = "already has a " + part.name + " child"
		case strings.HasSuffix(m.Object, suffix):
			objects[i].Skipped = "is a " + part.name + " shell"
		}
		tris = appendTris(tris, m.Verts, m.Tris, int32(i), objects[i].Skipped != "")
	}
	res, err := snowcover.Build(context.Background(), tris, len(meshes), o)
	if err != nil {
		return err
	}
	doc.Edge, doc.Stats = res.Edge, res.Total
	stem := strings.TrimSuffix(filepath.Base(out), ".scene.yaml")
	dir := filepath.Dir(out)
	var files []outFile
	for _, sh := range res.Shells {
		ob := &objects[sh.Owner]
		node := sc.Built.Objects[ob.Object]
		if node == nil {
			ob.Skipped = "has no node"
			continue
		}
		// A shell is its object's child, so it moves with it, unless the object is a CSG primitive, which takes no children, or is scaled unevenly, where a child would shear: then it is a sibling.
		parent := sceneobject.FindObjectDoc(sdoc, ob.Object)
		anchor := node
		if csgPrimitive(parent) || !uniformScale(parent) {
			anchor = node.Parent()
		}
		w := math3d.Mat4Identity()
		if anchor != nil {
			w = anchor.WorldMatrix()
		}
		ref := stem + "." + sanitize(ob.Object) + ".glb"
		glb, err := shellGLB(ob.Object+suffix, part.part(shellMesh(sh, &w), 0, 0))
		if err != nil {
			return err
		}
		files = append(files, outFile{filepath.Join(dir, ref), glb})
		ob.Model = filepath.Join(dir, ref)
		shell := sceneformat.ObjectDoc{ID: ob.Object + suffix, Model: ref}
		if anchor == node {
			parent.Children = append(parent.Children, shell)
		} else if !insertAfter(sdoc, ob.Object, shell) {
			return fmt.Errorf("snow: object %q vanished from the scene file", ob.Object)
		}
	}
	for i := range objects {
		objects[i].Stats = res.Owners[i]
	}
	doc.Objects = objects
	if len(res.Shells) == 0 {
		return nil
	}
	encoded, err := sceneformat.Encode(sdoc)
	if err != nil {
		return fmt.Errorf("snow: encode scene: %w", err)
	}
	if _, err := sceneformat.ParseWith(encoded, sceneformat.ParseOptions{File: out}); err != nil {
		return fmt.Errorf("snow: the written scene does not validate: %w", err)
	}
	if err := writeAll(append(files, outFile{out, encoded})); err != nil {
		return err
	}
	doc.Output = out
	return nil
}

func csgPrimitive(o *sceneformat.ObjectDoc) bool { return o.CSG != nil && o.CSG.Shape != "" }

func uniformScale(o *sceneformat.ObjectDoc) bool {
	get := func(p *float32) float32 {
		if p == nil {
			return 1
		}
		return *p
	}
	x, y, z := get(o.ScaleX), get(o.ScaleY), get(o.ScaleZ)
	return x == y && y == z
}

// insertAfter puts obj right after the object id in whichever list of doc holds it.
func insertAfter(doc *sceneformat.SceneDoc, id string, obj sceneformat.ObjectDoc) bool {
	var walk func(objs *[]sceneformat.ObjectDoc) bool
	walk = func(objs *[]sceneformat.ObjectDoc) bool {
		for i := range *objs {
			if (*objs)[i].ID == id {
				*objs = slices.Insert(*objs, i+1, obj)
				return true
			}
			if walk(&(*objs)[i].Children) {
				return true
			}
		}
		return false
	}
	for li := range doc.Layers {
		if walk(&doc.Layers[li].Objects) {
			return true
		}
	}
	return false
}

func appendTris(tris []snowcover.Tri, verts [][3]float64, idx [][3]int32, owner int32, occluder bool) []snowcover.Tri {
	for _, t := range idx {
		tris = append(tris, snowcover.Tri{P: [3][3]float64{verts[t[0]], verts[t[1]], verts[t[2]]}, Owner: owner, Occluder: occluder})
	}
	return tris
}

// shellMesh converts sh to a mesh, in the space of the node whose world matrix is world when there is one.
func shellMesh(sh snowcover.Shell, world *math3d.Mat4) render3d.Mesh {
	var inv, nrm math3d.Mat4
	if world != nil {
		inv, _ = world.Inverse()
		nrm = world.Transpose()
	}
	m := render3d.Mesh{
		Positions: make([]math3d.Vec3, len(sh.Positions)),
		Normals:   make([]math3d.Vec3, len(sh.Normals)),
		UVs:       make([]math3d.Vec2, len(sh.UVs)),
		Indices:   sh.Indices,
	}
	for i, p := range sh.Positions {
		v := math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
		n := math3d.Vec3{X: float32(sh.Normals[i][0]), Y: float32(sh.Normals[i][1]), Z: float32(sh.Normals[i][2])}
		if world != nil {
			v = inv.TransformPoint(v)
			n = nrm.TransformDir(n).Norm()
		}
		m.Positions[i], m.Normals[i] = v, n
		m.UVs[i] = math3d.Vec2{X: float32(sh.UVs[i][0]), Y: float32(sh.UVs[i][1])}
	}
	return m
}

type snowPart struct {
	name  string
	color math3d.Vec4
	mat   snowcover.Material
}

func (p snowPart) part(m render3d.Mesh, meshID, matID uint32) scenemodel.Part {
	f3 := func(v [3]float64) [3]float32 { return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])} }
	return scenemodel.Part{
		Mesh:       m,
		MeshID:     meshID,
		MaterialID: matID,
		Material: scenemodel.Material{
			Name:       p.name,
			BaseColor:  p.color,
			Roughness:  float32(p.mat.Roughness),
			Sheen:      render3d.SheenFeature{Color: f3(p.mat.Sheen), Roughness: float32(p.mat.SheenRoughness)},
			Subsurface: render3d.SubsurfaceFeature{Amount: float32(p.mat.Subsurface), Color: f3(p.mat.SubsurfaceColor), Radius: float32(p.mat.SubsurfaceRadius)},
		},
	}
}

// shellGLB encodes one shell as a model of its own, a single node called name.
func shellGLB(name string, part scenemodel.Part) ([]byte, error) {
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(name)
	if err := root.AddChild(node); err != nil {
		return nil, err
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: name, Parts: []scenemodel.Part{part}}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		return nil, fmt.Errorf("snow: export %s: %w", name, err)
	}
	return glb, nil
}

func writeOut(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return mediaexr.WriteFile(path, data)
}

// outFile is a file a run writes.
type outFile struct {
	path string
	data []byte
}

// writeAll writes files in order; when one fails it removes those before it that were not there already.
func writeAll(files []outFile) error {
	var added []string
	for _, f := range files {
		_, statErr := os.Stat(f.path)
		if err := writeOut(f.path, f.data); err != nil {
			for _, path := range added {
				os.Remove(path)
			}
			return err
		}
		if errors.Is(statErr, os.ErrNotExist) {
			added = append(added, f.path)
		}
	}
	return nil
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// parseDir reads x,y,z or a signed axis name.
func parseDir(s string) ([3]float64, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	neg := strings.HasPrefix(s, "-")
	if a := strings.Index("xyz", strings.TrimPrefix(strings.TrimPrefix(s, "-"), "+")); a >= 0 && len(strings.TrimLeft(s, "+-")) == 1 {
		var d [3]float64
		d[a] = 1
		if neg {
			d[a] = -1
		}
		return d, nil
	}
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("want x,y,z or an axis such as y or -z, got %q", s)
	}
	var d [3]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("want x,y,z or an axis such as y or -z, got %q", s)
		}
		d[i] = v
	}
	if d == ([3]float64{}) {
		return d, errors.New("direction must not be zero")
	}
	return d, nil
}

// linearColor converts an sRGB #RRGGBB to a linear opaque color.
func linearColor(s string) (math3d.Vec4, error) {
	t := strings.TrimSpace(s)
	v, err := strconv.ParseUint(strings.TrimPrefix(t, "#"), 16, 32)
	if len(t) != 7 || t[0] != '#' || err != nil {
		return math3d.Vec4{}, fmt.Errorf("color must be #RRGGBB, got %q", s)
	}
	c := render3d.SRGBToLinear(math3d.Vec3{X: float32(v>>16&0xff) / 255, Y: float32(v>>8&0xff) / 255, Z: float32(v&0xff) / 255})
	return math3d.Vec4{X: c.X, Y: c.Y, Z: c.Z, W: 1}, nil
}
