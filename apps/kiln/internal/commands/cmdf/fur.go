package cmdf

import (
	"errors"
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furshell"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var FurCommand = &clikit.Command{
	Name:    "fur",
	OutExts: []string{".glb", ".scene.yaml"},
	Args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Grow game fur on a model: soft tufted shells in one more primitive of it, coloured by its surface and moving with its rig, shapes and clips; or separate shell layers, or an NSGo Game strand fur object",
	Define:  furDefine,
}

// FurResult is kiln fur's -json document.
type FurResult struct {
	clikit.Result
	Input  string `json:"input"`
	Object string `json:"object,omitempty"`
	Format string `json:"format"`
	// Output is the .glb, or the written scene for -format nsgo.
	Output string `json:"output"`
	// ShellModel is the shell .glb the scene's distant LOD draws, and BaseModel the copy of a model input its near object draws, for -format nsgo.
	ShellModel string `json:"shellModel,omitempty"`
	BaseModel  string `json:"baseModel,omitempty"`
	Bytes      int    `json:"bytes"`
	Budget     int    `json:"budget"`
	furshell.Stats
	// Coats are the coats of -format glb, one per mesh that has fur, and Furry and Bare the materials that grew it and those left without.
	Coats []FurCoat `json:"coats,omitempty"`
	Furry []string  `json:"furry,omitempty"`
	Bare  []string  `json:"bare,omitempty"`
	// FurCount is the scene's strand count, and FurWanted the count -density asks for before NSGo Game's limit.
	FurCount    int     `json:"furCount,omitempty"`
	FurWanted   int     `json:"furWanted,omitempty"`
	LODDistance float64 `json:"lodDistance,omitempty"`
}

const (
	furFormatGLB    = "glb"
	furFormatLayers = "layers"
	furFormatNSGo   = "nsgo"
)

// furLayerFlags are the flags only the separate layers of -format layers and nsgo take.
var furLayerFlags = []string{"width", "tip-width", "density-map", "tex-size", "hair-mask", "lod-distance"}

// furCoatFlags are the flags only -format glb takes.
var furCoatFlags = []string{"clump", "ticked", "flat", "material", "bare", "bone"}

func furDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	o := furshell.DefaultOptions()
	var (
		out, format, object, rootColor, tipColor, comb, densityMap, lengthMap string
		materials, bones, bare                                                string
		shells, budget                                                        int
		length, density, clump, ticked, flat                                  float64
		lod                                                                   float64
		asJSON, hairMask                                                      bool
	)
	fs.StringVar(&out, "o", "", "output `file`: a .glb (default out/<name>-fur.glb), or for -format nsgo a .scene.yaml with the models beside it (default out/<name>-fur.scene.yaml for a model, <name>-fur.scene.yaml beside a scene)")
	fs.StringVar(&format, "format", furFormatGLB, "`format`: glb for the model itself with the fur as one more primitive, which keeps its rig, shapes and clips; layers for the shells alone, unrigged, a material each; or nsgo for an NSGo Game scene whose object carries strand fur near the camera and such layers beyond -lod-distance")
	fs.StringVar(&object, "object", "", "scene object `id` to groom, for a scene input")
	fs.Float64Var(&length, "length", 0, fmt.Sprintf("fur length in `metres` (default 3%% of the model's longest side; %v for layers and nsgo)", furshell.DefaultLength))
	fs.StringVar(&materials, "material", "", "grow fur on the materials of these comma-separated `names` alone, with * for any letters (default every one but eyes, noses, claws, teeth, clothes and what else is named or looks bare, such as glass and metal)")
	fs.StringVar(&bare, "bare", "", "leave the materials of these `names` bare too")
	fs.StringVar(&bones, "bone", "", "grow fur only where the joints of these `names` move the model, such as tail*,head, fading out with their weights")
	fs.Float64Var(&clump, "clump", furcoat.DefaultClump, "how far the strands gather into tufts, a `share` from 0 for an even plush to 1 for shaggy")
	fs.Float64Var(&ticked, "ticked", 0, "`share` of dark hairs among the pale ones, 0-1, as in the agouti fur of a tabby cat or a wolf")
	fs.Float64Var(&flat, "flat", 0, "how close to the skin the fur lies, a `share` from 0 as -comb says to 1, where each hair shows as a stroke")
	fs.Float64Var(&density, "density", 0, fmt.Sprintf("`strands` per square centimetre (default suits -length; %v for layers and nsgo)", furshell.DefaultDensity))
	fs.StringVar(&rootColor, "root-color", "", "sRGB `#rrggbb` colour at the roots (default the model's own; #3b2a1a for layers and nsgo)")
	fs.StringVar(&tipColor, "tip-color", "", "sRGB `#rrggbb` colour at the tips (default the model's own; #c8a070 for layers and nsgo)")
	fs.StringVar(&comb, "comb", "", fmt.Sprintf("the `x,y,z` direction the fur is combed in: the tips lean along the surface that way, by its length (up to %d) as a share of -length (default 0,-0.4,-0.7, back and down a model that faces +Z; 0,0,0 for layers and nsgo)", furshell.MaxComb))
	fs.Float64Var(&o.Gravity, "gravity", 0, "how far the tips bend down -Y, as a `share` of -length, 0-1")
	fs.Float64Var(&o.LengthVariation, "length-variation", o.LengthVariation, "largest random `share` a strand is shortened by, 0-1")
	fs.StringVar(&lengthMap, "length-map", "", "length mask: a PNG or JPEG `file` sampled at the UVs, or vertex.r, vertex.g, vertex.b or vertex.a for a vertex colour channel; dark shortens the fur")
	fs.IntVar(&budget, "budget", 0, fmt.Sprintf("`triangles` the fur may take, which picks its shells (default %d; for layers and nsgo 100000, past which they warn fur-over-budget)", furcoat.DefaultTriangles))
	fs.IntVar(&shells, "shells", 0, fmt.Sprintf("shell `count`, %d-%d, whatever the budget (default fits it; %d for layers and nsgo, which take %d-%d)", furcoat.MinShells, furcoat.MaxShells, furshell.DefaultShells, furshell.MinShells, furshell.MaxShells))
	fs.Int64Var(&o.Seed, "seed", o.Seed, "strand `seed`")
	fs.Float64Var(&o.Width, "width", 0, "layers and nsgo: strand root width in `metres` (default 0.8 of the distance between strands)")
	fs.Float64Var(&o.TipWidth, "tip-width", 0, "layers and nsgo: strand tip width in `metres`, 0 for pointed tips")
	fs.StringVar(&densityMap, "density-map", "", "layers and nsgo: density mask `file` or vertex channel, as -length-map: dark thins the strands out")
	fs.IntVar(&o.TexSize, "tex-size", o.TexSize, fmt.Sprintf("layers and nsgo: strand mask `pixels` across, a power of two %d-%d, a strand every 8", furshell.MinTexSize, furshell.MaxTexSize))
	fs.BoolVar(&hairMask, "hair-mask", false, "layers: also write each layer's shell masks, its height h from 0 at the base to 1 at the outer shell, the taper 1-h and the root occlusion 0.25+0.75h, in the "+scenescatter.HairMaskAttribute+" VEC3 attribute, for a custom shell shader")
	fs.Float64Var(&lod, "lod-distance", 10, "nsgo: camera distance in `metres` where it switches from strands to shells; 0 writes the strand object alone")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("fur takes one model or scene file, got %d arguments", len(args))
		}
		in := args[0]
		coat := format == furFormatGLB
		if !coat && format != furFormatLayers && format != furFormatNSGo {
			return clikit.Usagef("-format must be glb, layers or nsgo, got %q", format)
		}
		var misplaced string
		fs.Visit(func(f *flag.Flag) {
			if coat && slices.Contains(furLayerFlags, f.Name) || !coat && slices.Contains(furCoatFlags, f.Name) {
				misplaced = f.Name
			}
		})
		if misplaced != "" {
			if coat {
				return clikit.Usagef("-%s is for -format layers and nsgo, whose shells are layers of their own", misplaced)
			}
			return clikit.Usagef("-%s is for -format glb, the coat on the model itself", misplaced)
		}
		if comb == "" {
			comb = "0,0,0"
			if coat {
				comb = "0,-0.4,-0.7"
			}
		}
		if !coat {
			or := func(v *string, def string) {
				if *v == "" {
					*v = def
				}
			}
			or(&rootColor, "#3b2a1a")
			or(&tipColor, "#c8a070")
			given := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
			if given["shells"] {
				o.Shells = shells
			}
			if given["length"] {
				o.Length = length
			}
			if given["density"] {
				o.Density = density
			}
			if !given["budget"] {
				budget = 100000
			}
		}
		c, err := parseVec3(comb)
		if err != nil {
			return clikit.Usagef("-comb: %v", err)
		}
		o.Comb = c
		if err := o.Validate(); err != nil {
			return clikit.Usagef("%v", err)
		}
		var root, tip [3]float64
		if rootColor != "" {
			if root, err = furLinear(rootColor); err != nil {
				return clikit.Usagef("-root-color: %v", err)
			}
		}
		if tipColor != "" {
			if tip, err = furLinear(tipColor); err != nil {
				return clikit.Usagef("-tip-color: %v", err)
			}
		}
		if math.IsNaN(lod) || math.IsInf(lod, 0) || lod < 0 {
			return clikit.Usagef("-lod-distance must be 0 or more metres, got %v", lod)
		}
		ext := strings.ToLower(filepath.Ext(in))
		isScene := ext == ".yaml" || ext == ".yml"
		if isScene != (object != "") {
			return clikit.Usagef("-object names the scene object to groom: give it with a scene, and only with a scene")
		}
		stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(in), filepath.Ext(in)), ".scene")
		if out == "" {
			switch {
			case format != furFormatNSGo:
				out = filepath.Join("out", stem+"-fur.glb")
			case isScene:
				out = filepath.Join(filepath.Dir(in), stem+"-fur.scene.yaml")
			default:
				out = filepath.Join("out", stem+"-fur.scene.yaml")
			}
		}
		if format != furFormatNSGo && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o %q must end with .glb", out)
		}
		if format == furFormatNSGo && !strings.HasSuffix(out, ".scene.yaml") {
			return clikit.Usagef("-o %q must end with .scene.yaml for -format nsgo", out)
		}

		doc := FurResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "fur", Diagnostics: []diag.Diagnostic{}}, Input: in, Object: object, Format: format, Output: out, Budget: budget}
		co := furCoatOptions{Options: furcoat.Options{Length: length, Density: density, Clump: clump, Variation: o.LengthVariation, Mottle: furcoat.TuftMottle * clump, Ticked: ticked, Flat: flat, Comb: o.Comb, Shells: shells, Triangles: budget, Seed: o.Seed}, materials: names(materials), bones: names(bones), bare: names(bare), lengthMap: lengthMap}
		if coat {
			co.Comb[1] -= o.Gravity
			check := co.Options
			if given := length != 0; !given {
				check.Length = 1
			}
			if err := check.Validate(); err != nil {
				return clikit.Usagef("%v", err)
			}
			if rootColor != "" {
				co.root = &root
			}
			if tipColor != "" {
				co.tip = &tip
			}
		}
		src, err := furLoad(in, object, isScene, format == furFormatNSGo, &doc)
		if err != nil {
			return err
		}
		if coat {
			glb, err := furCoats(src, co, &doc)
			if err != nil {
				return err
			}
			if err := furWrite(out, glb); err != nil {
				return err
			}
			doc.Bytes = len(glb)
			return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
				fmt.Fprintf(w, "%s (fur %.3g m long on %s: %d shells, %d triangles)\n", out, doc.Coats[0].Length, strings.Join(doc.Furry, ", "), doc.Shells, doc.Triangles)
				if len(doc.Bare) > 0 {
					fmt.Fprintf(w, "  left bare: %s\n", strings.Join(doc.Bare, ", "))
				}
			})
		}
		surf, worldArea, err := furSurface(src, densityMap, lengthMap)
		if err != nil {
			return err
		}
		res, err := furshell.Groom(surf, o)
		if err != nil {
			return err
		}
		doc.Stats = res.Stats
		if res.Stats.Triangles > budget {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeFurOverBudget, Stage: diag.StageMesh, Object: object,
				Message: fmt.Sprintf("the %d shells and base take %d triangles, over the -budget of %d", o.Shells, res.Stats.Triangles, budget),
				Fix:     "use fewer -shells, a decimated model, or a larger -budget",
			})
		}
		glb, err := furGLB(stem+"_fur_shells", res, root, tip, hairMask)
		if err != nil {
			return err
		}
		if format == furFormatLayers {
			if err := furWrite(out, glb); err != nil {
				return err
			}
			doc.Bytes = len(glb)
		} else if err := furScene(src, out, glb, lod, o, worldArea, rootColor, tipColor, densityMap != "" || lengthMap != "", &doc); err != nil {
			return err
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "%s (%d shells, %d tris, %.3g m² at %.3g strands/cm², %d px masks repeating every %.3g UV)\n", out, o.Shells, res.Stats.Triangles, res.Stats.Area, o.Density, o.TexSize, 1/res.Stats.Tile)
			if doc.FurCount > 0 {
				fmt.Fprintf(w, "  strand fur: %d strands, shells beyond %.3g m in %s\n", doc.FurCount, lod, doc.ShellModel)
			}
		})
	}
}

// furSource is the loaded input and the part of it to groom.
type furSource struct {
	in, object string
	sc         *sceneclothedit1.Scene
	sdoc       *sceneformat.SceneDoc
	// local is set for a scene object written as an NSGo Game scene: the shells are its child, so they are groomed in its space.
	local *math3d.Mat4
}

func furLoad(in, object string, isScene, nsgo bool, doc *FurResult) (*furSource, error) {
	src := &furSource{in: in, object: object}
	var ds []diag.Diagnostic
	var err error
	if isScene {
		raw, rerr := os.ReadFile(in)
		if rerr != nil {
			return nil, rerr
		}
		if err := sceneclothedit1.ModelSourceError(in); err != nil {
			return nil, err
		}
		src.sdoc, err = sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: in})
		if err != nil {
			return nil, fmt.Errorf("fur: parse scene %s: %w", in, err)
		}
		src.sc, ds, err = sceneclothedit1.Load(in, scenecore2.LoadOptions{})
	} else {
		abs, aerr := filepath.Abs(in)
		if aerr != nil {
			return nil, aerr
		}
		src.sc, ds, err = sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(abs)), filepath.Base(abs), scenecore2.ImportOptions{})
	}
	doc.Diagnostics = append(doc.Diagnostics, ds...)
	if err != nil {
		return nil, fmt.Errorf("fur: load %s: %w", in, err)
	}
	if diag.HasErrors(ds) || src.sc == nil || src.sc.Built == nil {
		return nil, fmt.Errorf("fur: load %s: it has errors", in)
	}
	if isScene {
		node := src.sc.Built.Objects[object]
		if node == nil || sceneobject.FindObjectDoc(src.sdoc, object) == nil {
			return nil, clikit.Usagef("-object %q is not an object of %s", object, in)
		}
		if nsgo {
			inv, ok := node.WorldMatrix().Inverse()
			if !ok {
				return nil, fmt.Errorf("fur: object %q has a singular transform", object)
			}
			src.local = &inv
		}
	}
	return src, nil
}

// furSurface merges the visible parts to groom into one surface, in world space or the object's own, and returns it with its world area in square metres.
func furSurface(src *furSource, densityMap, lengthMap string) (furshell.Surface, float64, error) {
	var s furshell.Surface
	var colors [][4]float64
	hasUV, hasColor := true, true
	worldArea := 0.0
	var jm []math3d.Mat4
	for _, d := range src.sc.Built.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || (src.object != "" && d.Object != src.object) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			world := scenecore6.PartWorldPositions(d, pi, &jm)
			if len(world) == 0 {
				continue
			}
			idx := p.Mesh.Indices
			if len(idx) < 3 {
				idx = make([]uint32, len(world)/3*3)
				for i := range idx {
					idx[i] = uint32(i)
				}
			}
			base := uint32(len(s.Positions))
			for i, w := range world {
				pw := [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
				if src.local != nil {
					l := src.local.TransformPoint(w)
					pw = [3]float64{float64(l.X), float64(l.Y), float64(l.Z)}
				}
				s.Positions = append(s.Positions, pw)
				if len(p.Mesh.UVs) == len(world) {
					s.UVs = append(s.UVs, [2]float64{float64(p.Mesh.UVs[i].X), float64(p.Mesh.UVs[i].Y)})
				} else {
					hasUV = false
				}
				vc := p.VertexColors
				if len(vc) != len(world) {
					vc = p.Mesh.LinearColors
				}
				if len(vc) == len(world) {
					colors = append(colors, [4]float64{float64(vc[i].X), float64(vc[i].Y), float64(vc[i].Z), float64(vc[i].W)})
				} else {
					hasColor = false
				}
			}
			for t := 0; t+2 < len(idx); t += 3 {
				a, b, c := idx[t], idx[t+1], idx[t+2]
				if int(a) >= len(world) || int(b) >= len(world) || int(c) >= len(world) {
					continue
				}
				s.Indices = append(s.Indices, base+a, base+b, base+c)
				worldArea += 0.5 * float64(world[b].Sub(world[a]).Cross(world[c].Sub(world[a])).Len())
			}
		}
	}
	if len(s.Indices) == 0 {
		if src.object != "" {
			return s, 0, fmt.Errorf("fur: object %q has no visible triangles", src.object)
		}
		return s, 0, fmt.Errorf("fur: %s has no visible triangles", src.in)
	}
	if !hasUV {
		s.UVs = nil
	}
	if !hasColor {
		colors = nil
	}
	var err error
	if s.Density, err = furMask("density-map", densityMap, s.UVs, colors); err != nil {
		return s, 0, err
	}
	if s.Length, err = furMask("length-map", lengthMap, s.UVs, colors); err != nil {
		return s, 0, err
	}
	return s, worldArea, nil
}

// furMask reads a -density-map or -length-map: a vertex colour channel, or an image's luminance sampled bilinearly at each UV with wrapping.
func furMask(flagName, spec string, uvs [][2]float64, colors [][4]float64) ([]float64, error) {
	if spec == "" {
		return nil, nil
	}
	if ch, ok := strings.CutPrefix(spec, "vertex."); ok {
		k := strings.Index("rgba", ch)
		if len(ch) != 1 || k < 0 {
			return nil, clikit.Usagef("-%s must be an image or vertex.r, vertex.g, vertex.b or vertex.a, got %q", flagName, spec)
		}
		if colors == nil {
			return nil, clikit.Usagef("-%s %s needs vertex colours on every part groomed", flagName, spec)
		}
		out := make([]float64, len(colors))
		for i, c := range colors {
			v := c[k]
			if k < 3 {
				v = float64(render3d.LinearToSRGB(math3d.Vec3{X: float32(v)}).X)
			}
			out[i] = v
		}
		return out, nil
	}
	if uvs == nil {
		return nil, clikit.Usagef("-%s %s needs UVs on every part groomed", flagName, spec)
	}
	f, err := os.Open(spec)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("fur: -%s %s: %w", flagName, spec, err)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	lum := func(x, y int) float64 {
		r, g, bl, _ := img.At(b.Min.X+wrapInt(x, w), b.Min.Y+wrapInt(y, h)).RGBA()
		return (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(bl)) / 65535
	}
	out := make([]float64, len(uvs))
	for i, uv := range uvs {
		x, y := uv[0]*float64(w)-0.5, uv[1]*float64(h)-0.5
		x0, y0 := math.Floor(x), math.Floor(y)
		fx, fy := x-x0, y-y0
		ix, iy := int(x0), int(y0)
		top := lum(ix, iy)*(1-fx) + lum(ix+1, iy)*fx
		bot := lum(ix, iy+1)*(1-fx) + lum(ix+1, iy+1)*fx
		out[i] = top*(1-fy) + bot*fy
	}
	return out, nil
}

func wrapInt(i, n int) int { return ((i % n) + n) % n }

// furGLB writes the groom as one node with a part per layer: the base opaque in the root colour, each shell an alpha-masked, double-sided material over its own strand mask, coloured from root to tip and darkened toward the roots. With hairMask each layer also carries its shell masks in scenescatter.HairMaskAttribute.
func furGLB(name string, res furshell.Result, root, tip [3]float64, hairMask bool) ([]byte, error) {
	rootNode := scene3d.NewNode("main")
	node := scene3d.NewNode(name)
	if err := rootNode.AddChild(node); err != nil {
		return nil, err
	}
	d := &scenemodel.Drawable{Node: node, Object: name}
	for li, l := range res.Layers {
		shade := 0.6 + 0.4*l.Height
		col := math3d.Vec4{W: 1}
		col.X = float32(shade * (root[0] + (tip[0]-root[0])*l.Height))
		col.Y = float32(shade * (root[1] + (tip[1]-root[1])*l.Height))
		col.Z = float32(shade * (root[2] + (tip[2]-root[2])*l.Height))
		m := render3d.Mesh{Indices: res.Indices}
		for i := range l.Positions {
			m.Positions = append(m.Positions, f32(l.Positions[i]))
			m.Normals = append(m.Normals, f32(l.Normals[i]))
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(l.UVs[i][0]), Y: float32(l.UVs[i][1])})
		}
		mat := scenemodel.Material{Name: fmt.Sprintf("%s_base", name), BaseColor: col, Roughness: 0.85}
		part := scenemodel.Part{MeshID: uint32(li), MaterialID: uint32(li)}
		if l.Mask != nil {
			mat.Name = fmt.Sprintf("%s_shell_%02d", name, li)
			mat.AlphaMode = render3d.AlphaMask
			mat.AlphaCutoff = float32(res.Cutoff)
			mat.DoubleSided = true
			// No mips: averaging a mask's thin strands with the clear texels around them drops them under the cutoff, so mipmapped shells go bald a few metres away.
			mat.BaseColorTexture = &scenemodel.Texture{Name: mat.Name, Image: l.Mask, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: false}
			if res.Alpha != nil {
				vc := make([]math3d.Vec4, len(res.Alpha))
				for i, v := range res.Alpha {
					vc[i] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: float32(v)}
				}
				part.VertexColors, m.LinearColors = vc, vc
			}
		}
		if hairMask {
			mask := make([]float32, 0, 3*len(l.Positions))
			for range l.Positions {
				mask = append(mask, float32(l.Height), float32(1-l.Height), float32(0.25+0.75*l.Height))
			}
			m.Custom = map[string]render3d.VertexAttribute{scenescatter.HairMaskAttribute: {Format: render3d.VertexAttributeFloat, Components: 3, Data: mask}}
		}
		part.Mesh, part.Material = m, mat
		d.Parts = append(d.Parts, part)
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": rootNode},
		Objects:   map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    len(d.Parts),
		Materials: len(d.Parts),
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		return nil, fmt.Errorf("fur: export shells: %w", err)
	}
	return glb, nil
}

func f32(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

// furScene writes the groom as NSGo Game strand fur: for a model, a new scene of two objects, the model with the fur seen up to lod and the shells beyond it; for a scene object, the input scene with the fur on the object and the shells as its child.
//
// The object carrying the strands ends at lod and the shells, whose base layer stands in for the mesh, begin there, each fading over a tenth of lod. The fur's own visibilityRange could end the strands alone, but the mesh would then draw under the shells' base beyond lod.
func furScene(src *furSource, out string, glb []byte, lod float64, o furshell.Options, worldArea float64, rootColor, tipColor string, masked bool, doc *FurResult) error {
	fur, want := furshell.FurDoc(o, worldArea, strings.ToLower(rootColor), strings.ToLower(tipColor))
	doc.FurCount, doc.FurWanted, doc.LODDistance = fur.Count, want, lod
	if want > fur.Count {
		doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeFurCountClamped, Stage: diag.StageMesh, Object: src.object,
			Message: fmt.Sprintf("-density %g over %.3g m² asks for %d strands; NSGo Game draws at most %d, so the fur is sparser than the shells", o.Density, worldArea, want, sceneformat.MaxFurCount),
			Fix:     "lower -density, or keep the shells closer with a smaller -lod-distance",
		})
	}
	if masked {
		doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeFurUnmapped, Stage: diag.StageMesh, Object: src.object,
			Message: "NSGo Game's strand fur reads its masks from an image's channel at a path from the project root or from a linear vertex channel, not as kiln's -density-map and -length-map do, so only the shells show them",
			Fix:     "use -format layers for the shells alone, or leave the masks out for strands and shells that match",
		})
	}
	dir := filepath.Dir(out)
	stem := strings.TrimSuffix(filepath.Base(out), ".scene.yaml")
	var vrNear, vrFar *sceneformat.VisibilityRangeDoc
	if lod > 0 {
		m := float32(lod / 10)
		vrNear = &sceneformat.VisibilityRangeDoc{End: float32(lod), EndMargin: m, Fade: sceneformat.VisibilityFadeSelf}
		vrFar = &sceneformat.VisibilityRangeDoc{Begin: float32(lod), BeginMargin: m, Fade: sceneformat.VisibilityFadeSelf}
	}
	var sdoc *sceneformat.SceneDoc
	if src.sdoc == nil {
		baseRef := stem + ".base.glb"
		base, err := furBaseModel(src)
		if err != nil {
			return err
		}
		if err := furWrite(filepath.Join(dir, baseRef), base); err != nil {
			return err
		}
		doc.BaseModel = filepath.Join(dir, baseRef)
		objs := []sceneformat.ObjectDoc{{ID: stem, Model: baseRef, Fur: &fur, VisibilityRange: vrNear}}
		if lod > 0 {
			objs = append(objs, sceneformat.ObjectDoc{ID: stem + "_fur_shells", Model: stem + ".shells.glb", VisibilityRange: vrFar})
		}
		sdoc = &sceneformat.SceneDoc{Version: 4, Name: stem, Layers: []sceneformat.LayerDoc{{Name: "main", Objects: objs}}}
	} else {
		inAbs, err := filepath.Abs(src.in)
		if err != nil {
			return err
		}
		outAbs, err := filepath.Abs(out)
		if err != nil {
			return err
		}
		if filepath.Dir(inAbs) != filepath.Dir(outAbs) || inAbs == outAbs {
			return clikit.Usagef("-o must be a new scene beside the input, so its model paths still resolve")
		}
		sdoc = src.sdoc
		obj := sceneobject.FindObjectDoc(sdoc, src.object)
		if obj.Mesh == "" && obj.Model == "" {
			return clikit.Usagef("-object %q has no mesh or model of its own for NSGo Game's fur to grow on", src.object)
		}
		if sdoc.Version < 4 && lod > 0 {
			return clikit.Usagef("%s is version %d; the strands and shells switch by visibilityRange, which needs version 4 (or -lod-distance 0)", src.in, sdoc.Version)
		}
		if lod > 0 && obj.VisibilityRange != nil {
			return clikit.Usagef("-object %q already has a visibilityRange; -lod-distance 0 keeps it and writes the strands alone", src.object)
		}
		obj.Fur = &fur
		if lod > 0 {
			obj.VisibilityRange = vrNear
			obj.Children = append(obj.Children, sceneformat.ObjectDoc{ID: src.object + "_fur_shells", Model: stem + "." + furSanitize(src.object) + ".shells.glb", VisibilityRange: vrFar})
		}
	}
	if lod > 0 {
		var ref string
		if src.sdoc == nil {
			ref = stem + ".shells.glb"
		} else {
			ref = stem + "." + furSanitize(src.object) + ".shells.glb"
		}
		if err := furWrite(filepath.Join(dir, ref), glb); err != nil {
			return err
		}
		doc.ShellModel = filepath.Join(dir, ref)
	}
	encoded, err := sceneformat.Encode(sdoc)
	if err != nil {
		return fmt.Errorf("fur: encode scene: %w", err)
	}
	if _, err := sceneformat.ParseWith(encoded, sceneformat.ParseOptions{File: out}); err != nil {
		return fmt.Errorf("fur: the written scene does not validate: %w", err)
	}
	doc.Bytes = len(encoded)
	return furWrite(out, encoded)
}

// furBaseModel returns the model input as a .glb: a .glb as it is, anything else exported.
func furBaseModel(src *furSource) ([]byte, error) {
	if strings.EqualFold(filepath.Ext(src.in), ".glb") {
		return os.ReadFile(src.in)
	}
	glb, _, err := sceneexportglb.ExportGLB(src.sc.Built, scenefbx.ModelAnimations(src.sc.Built))
	if err != nil {
		return nil, fmt.Errorf("fur: export %s: %w", src.in, err)
	}
	return glb, nil
}

func furWrite(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return mediaexr.WriteFile(path, data)
}

func furSanitize(s string) string {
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

// parseVec3 reads x,y,z.
func parseVec3(s string) ([3]float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("want x,y,z, got %q", s)
	}
	var v [3]float64
	for i, p := range parts {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return [3]float64{}, fmt.Errorf("want x,y,z, got %q", s)
		}
		v[i] = f
	}
	return v, nil
}

// furLinear converts an sRGB #rrggbb to linear RGB.
func furLinear(s string) ([3]float64, error) {
	t := strings.TrimSpace(s)
	v, err := strconv.ParseUint(strings.TrimPrefix(t, "#"), 16, 32)
	if len(t) != 7 || t[0] != '#' || err != nil {
		return [3]float64{}, errors.New("want #rrggbb, got " + strconv.Quote(s))
	}
	c := render3d.SRGBToLinear(math3d.Vec3{X: float32(v>>16&0xff) / 255, Y: float32(v>>8&0xff) / 255, Z: float32(v&0xff) / 255})
	return [3]float64{float64(c.X), float64(c.Y), float64(c.Z)}, nil
}
