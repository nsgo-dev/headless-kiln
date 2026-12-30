package cmdg

import (
	"context"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/groundpatch"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// GroundCommand makes the ground of a small scene and stands the scene's props on it.
var GroundCommand = &clikit.Command{
	Name:    "ground",
	Summary: "Make the ground of a scene: uneven grass, forest floor, sand or snow with a worn path and a clearing, strewn with tufts, stones and flowers, and stand props on it without floating",
	Define:  defineGround,
}

type groundProp struct {
	Name     string     `json:"name"`
	File     string     `json:"file"`
	Position [3]float64 `json:"position"`
	Yaw      float64    `json:"yaw,omitempty"`
	Scale    float64    `json:"scale"`
}

type groundHeight struct {
	X      float64  `json:"x"`
	Z      float64  `json:"z"`
	Height *float64 `json:"height"`
}

type groundResult struct {
	clikit.Result
	File      string          `json:"file,omitempty"`
	Bytes     int             `json:"bytes,omitempty"`
	Biome     string          `json:"biome"`
	Size      [2]float64      `json:"size"`
	Seed      int64           `json:"seed"`
	Triangles int             `json:"triangles"`
	Bounds    *scenecore4.Box `json:"bounds,omitempty"`
	Placed    map[string]int  `json:"placed"`
	Clearings [][3]float64    `json:"clearings"`
	Props     []groundProp    `json:"props,omitempty"`
	Heights   []groundHeight  `json:"heights,omitempty"`
}

// groundList is a flag that may be given more than once, each time with one value or several apart by semicolons.
type groundList []string

func (l *groundList) String() string { return strings.Join(*l, ";") }

func (l *groundList) Set(s string) error {
	for v := range strings.SplitSeq(s, ";") {
		if v = strings.TrimSpace(v); v != "" {
			*l = append(*l, v)
		}
	}
	return nil
}

// none reports that the flag is given as none.
func (l groundList) none() bool { return len(l) == 1 && l[0] == "none" }

func defineGround(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		o                              groundpatch.Options
		size, out                      string
		clearings, paths, props, where groundList
		texture, asJSON                bool
	)
	fs.StringVar(&size, "size", "12", "ground size in `metres`, W or WxD along X and Z, centred on the origin")
	fs.StringVar(&o.Biome, "biome", "meadow", "`biome`: "+strings.Join(groundpatch.Biomes(), ", "))
	fs.Float64Var(&o.Relief, "relief", -1, "height in `metres` between hollows and rises (default one that suits the size; 0 is flat)")
	fs.Var(&clearings, "clearing", "worn bare clearing `x,z,radius`; repeat it or separate several by ';', none for none (default one just in front of the middle)")
	fs.Var(&paths, "path", "worn path through the points `\"x,z x,z ...\"`; repeat it or separate several by ';', none for none (default from the first clearing to the front edge)")
	fs.Float64Var(&o.PathWidth, "path-width", 0, "path width in `metres` (default one that suits the size)")
	fs.StringVar(&o.Edge, "edge", "cut", "`edge`: cut, a block with its soil showing, or soft, a mound that runs out flat into its surroundings")
	fs.Float64Var(&o.Tufts, "tufts", 1, "how many grass tufts, ferns and leaves, as a `multiple` of the biome's own; 0 for none")
	fs.Float64Var(&o.Stones, "stones", 1, "how many stones, as a `multiple` of the biome's own; 0 for none")
	fs.Float64Var(&o.Flowers, "flowers", 1, "how many flowers, as a `multiple` of the biome's own; 0 for none")
	fs.IntVar(&o.Texture, "texture", 2048, "side of the ground's one unrepeated texture in `texels`: 256, 512, 1024, 2048 or 4096")
	fs.Int64Var(&o.Seed, "seed", 1, "deterministic random `seed`")
	fs.Var(&props, "prop", "stand a model on the ground: `file@x,z[,yaw[,scale]]`, yaw in degrees about Y; the ground is levelled under it and kept clear around it. Repeat it or separate several by ';'")
	fs.BoolVar(&texture, "texture-props", true, "give the props' flat-coloured materials the surfaces kiln texture -auto gives; false keeps them as they are")
	fs.Var(&where, "at", "report the ground's height at `x,z`; repeat it or separate several by ';'. Without -o it only reports")
	fs.StringVar(&out, "o", "", "output `.glb` file: the ground as ground, ground_sides, ground_grass, ground_stones, ground_flowers and ground_leaves, and each prop under its own node")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen kit ground takes no positional arguments, got %q; stand a model on the ground with -prop file@x,z", args)
		}
		if out == "" && len(where) == 0 {
			return clikit.Usagef("gen kit ground needs -o <out.glb>, or -at x,z to ask for heights")
		}
		if out != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if err := groundOptions(&o, size, clearings, paths); err != nil {
			return err
		}
		if err := clikit.CheckValue("biome", o.Biome, groundpatch.Biomes()...); err != nil {
			return err
		}
		if err := clikit.CheckValue("edge", o.Edge, groundpatch.Edges...); err != nil {
			return err
		}
		doc := groundResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "ground", Diagnostics: []diag.Diagnostic{}}, Biome: o.Biome, Size: [2]float64{o.Width, o.Depth}, Seed: o.Seed, Clearings: [][3]float64{}}
		var asked [][2]float64
		for _, v := range where {
			q, err := groundNumbers(v, 2, 2)
			if err != nil {
				return clikit.Usagef("-at %q: %v; it takes x,z", v, err)
			}
			asked = append(asked, [2]float64{q[0], q[1]})
		}
		stand := make([]*groundModel, 0, len(props))
		names := map[string]int{}
		for _, v := range props {
			p, ds, err := loadGroundModel(v)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if err != nil {
				return err
			}
			if max(math.Abs(p.x)-o.Width/2, math.Abs(p.z)-o.Depth/2) > 0 {
				return clikit.Usagef("-prop %s stands at %g,%g, off the ground, which is %gx%g m around the origin; raise -size or move it", v, p.x, p.z, o.Width, o.Depth)
			}
			p.name = scenescatter.UniqueSlug(p.name, names)
			o.Props = append(o.Props, p.footprint())
			stand = append(stand, p)
		}
		o.Stone = groundStone
		if out == "" {
			o.Texture = 256
		}
		g, err := groundpatch.Build(o)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		for _, c := range g.Clearings() {
			doc.Clearings = append(doc.Clearings, [3]float64{scenescatter.Round6(c.X), scenescatter.Round6(c.Z), scenescatter.Round6(c.R)})
		}
		doc.Placed = g.Placed
		for _, q := range asked {
			h := groundHeight{X: q[0], Z: q[1]}
			if y, ok := g.Height(q[0], q[1]); ok {
				y = math.Round(y*1e4) / 1e4
				h.Height = &y
			}
			doc.Heights = append(doc.Heights, h)
		}
		for i, p := range stand {
			p.y = g.Rest[i] - p.sink()
			doc.Props = append(doc.Props, groundProp{Name: p.name, File: p.file, Position: [3]float64{p.x, math.Round((p.y-p.foot*p.scale)*1e4) / 1e4, p.z}, Yaw: p.yaw, Scale: p.scale})
		}
		if out != "" {
			built, err := groundModelBuilt(context.Background(), g, stand, texture, o.Seed)
			if err != nil {
				return err
			}
			_, _, _, doc.Triangles = scenescatter.SummarizeBuilt(built)
			raw, _, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, raw); err != nil {
				return err
			}
			doc.File, doc.Bytes = out, len(raw)
			if box, ok := groundBounds(built); ok {
				doc.Bounds = &box
			}
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) { printGround(w, &doc) })
	}
}

func printGround(w io.Writer, doc *groundResult) {
	if doc.File != "" {
		fmt.Fprintf(w, "%s: %gx%g m of %s, %d triangles, %d bytes\n", doc.File, doc.Size[0], doc.Size[1], doc.Biome, doc.Triangles, doc.Bytes)
		var strewn []string
		for _, k := range []string{"tufts", "ferns", "stones", "flowers", "leaves", "twigs"} {
			if n := doc.Placed[k]; n > 0 {
				strewn = append(strewn, fmt.Sprintf("%d %s", n, k))
			}
		}
		if len(strewn) > 0 {
			fmt.Fprintf(w, "  strewn: %s\n", strings.Join(strewn, ", "))
		}
		for _, c := range doc.Clearings {
			fmt.Fprintf(w, "  clearing at %.3g,%.3g, radius %.3g m\n", c[0], c[1], c[2])
		}
	}
	for _, p := range doc.Props {
		fmt.Fprintf(w, "  %s stands at %.4g,%.4g,%.4g\n", p.Name, p.Position[0], p.Position[1], p.Position[2])
	}
	for _, h := range doc.Heights {
		if h.Height == nil {
			fmt.Fprintf(w, "  %g,%g: off the ground\n", h.X, h.Z)
		} else {
			fmt.Fprintf(w, "  %g,%g: %g\n", h.X, h.Z, *h.Height)
		}
	}
}

// groundOptions reads the flags that hold several numbers into o and checks the rest.
func groundOptions(o *groundpatch.Options, size string, clearings, paths groundList) error {
	w, d, both := strings.Cut(strings.ToLower(size), "x")
	if !both {
		d = w
	}
	dim, err := groundNumbers(w+","+d, 2, 2)
	if err != nil || min(dim[0], dim[1]) < 1 || max(dim[0], dim[1]) > 200 {
		return clikit.Usagef("-size must be W or WxD, each 1 to 200 metres, got %q", size)
	}
	o.Width, o.Depth = dim[0], dim[1]
	if !slices.Contains([]int{256, 512, 1024, 2048, 4096}, o.Texture) {
		return clikit.Usagef("-texture must be 256, 512, 1024, 2048 or 4096, got %d", o.Texture)
	}
	for _, f := range []struct {
		name   string
		v, top float64
	}{{"tufts", o.Tufts, 10}, {"stones", o.Stones, 10}, {"flowers", o.Flowers, 10}, {"path-width", o.PathWidth, 50}} {
		if !(f.v >= 0 && f.v <= f.top) {
			return clikit.Usagef("-%s must be between 0 and %g, got %v", f.name, f.top, f.v)
		}
	}
	if math.IsNaN(o.Relief) || o.Relief > min(o.Width, o.Depth)/4 {
		return clikit.Usagef("-relief must be at most a quarter of the ground's shorter side, %g m, got %v", min(o.Width, o.Depth)/4, o.Relief)
	}
	if clearings.none() {
		o.Clearings = []groundpatch.Circle{}
	} else {
		for _, v := range clearings {
			q, err := groundNumbers(v, 3, 3)
			if err != nil || q[2] <= 0 {
				return clikit.Usagef("-clearing must be x,z,radius with a radius above 0, got %q", v)
			}
			o.Clearings = append(o.Clearings, groundpatch.Circle{X: q[0], Z: q[1], R: q[2]})
		}
	}
	if paths.none() {
		o.Paths = [][][2]float64{}
		return nil
	}
	for _, v := range paths {
		var line [][2]float64
		for p := range strings.FieldsSeq(v) {
			q, err := groundNumbers(p, 2, 2)
			if err != nil {
				return clikit.Usagef("-path %q: %v; it takes points x,z apart by spaces", v, err)
			}
			line = append(line, [2]float64{q[0], q[1]})
		}
		if len(line) < 2 {
			return clikit.Usagef("-path %q needs at least two points x,z apart by spaces, or none", v)
		}
		o.Paths = append(o.Paths, line)
	}
	return nil
}

// groundNumbers reads from least to most comma-separated finite numbers.
func groundNumbers(s string, least, most int) ([]float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) < least || len(parts) > most {
		return nil, fmt.Errorf("it has %d numbers", len(parts))
	}
	out := make([]float64, len(parts))
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("%q is no number", strings.TrimSpace(p))
		}
		out[i] = v
	}
	return out, nil
}
