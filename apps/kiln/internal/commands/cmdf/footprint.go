package cmdf

import (
	"errors"
	"flag"
	"fmt"
	"image/png"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/footprint"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/placement"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// FootprintCommand computes NSGo Game grid placement footprints of buildings, props and sprites.
var FootprintCommand = &clikit.Command{
	Name:    "footprint",
	Args:    "<model.glb|.gltf|.obj|.stl|scene.yaml|sprite.png>...",
	Summary: "Compute NSGo Game grid placement footprints for buildings, props and sprites, as city-builder and farm-game asset editors do: the cells each covers from its top-down ground silhouette or a sprite's alpha on a square or hex lattice, with a pivot, the rotations its shape needs and a road its doors must reach, merged into a placement footprint document with a preview",
	Define:  footprintDefine,
}

// defaultDoorNames are the node names, matched case-insensitively, that mark a door or entrance.
const defaultDoorNames = "door,door_*,door.*,door-*,entrance*,socket_door*,socket_entrance*"

type footprintResult struct {
	clikit.Result
	Lattice    string           `json:"lattice"`
	Hex        string           `json:"hex,omitempty"`
	Cell       float64          `json:"cell"`
	Output     string           `json:"output,omitempty"`
	Document   string           `json:"document,omitempty"`
	Replaced   []string         `json:"replaced,omitempty"`
	Preview    string           `json:"preview,omitempty"`
	Footprints []footprintEntry `json:"footprints"`
}

type footprintEntry struct {
	Name         string          `json:"name"`
	Input        string          `json:"input"`
	OK           bool            `json:"ok"`
	Mask         []string        `json:"mask,omitempty"`
	Pivot        [2]int          `json:"pivot"`
	Rotations    []int           `json:"rotations,omitempty"`
	Requires     []string        `json:"requires,omitempty"`
	Forbids      []string        `json:"forbids,omitempty"`
	Adjacent     []string        `json:"adjacent,omitempty"`
	Entrances    []footprintGate `json:"entrances,omitempty"`
	Width        int             `json:"width"`
	Height       int             `json:"height"`
	Covered      int             `json:"covered"`
	Doors        []footprintDoor `json:"doors,omitempty"`
	OriginOffset [2]float64      `json:"originOffset"`
}

// footprintGate is an entrance of the footprint, by mask cell, and the tags its cell must have.
type footprintGate struct {
	Cell     [2]int   `json:"cell"`
	Requires []string `json:"requires,omitempty"`
}

type footprintDoor struct {
	Name     string `json:"name"`
	Cell     [2]int `json:"cell"`
	Front    [2]int `json:"front"`
	Enclosed bool   `json:"enclosed,omitempty"`
}

func footprintDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	o := footprint.DefaultOptions()
	var (
		out, name, lattice, tagsPath, doorNames, preview string
		requires, forbids, adjacent                      string
		sprite                                           bool
		spriteCell, spriteBase, previewCell              int
		asJSON                                           bool
	)
	fs.StringVar(&out, "o", "", "placement footprint document `file` (.yaml) to write, merged into the one already there: footprints of other names are kept and those of the same name replaced (default: print the document)")
	fs.StringVar(&name, "name", "", "footprint `name` of the one input (default each input's file name without its extensions)")
	fs.StringVar(&lattice, "lattice", string(placement.Square), "cell `lattice`: square or hex (axial q, r as NSGo Game's pkg/placement and tilemap use them)")
	fs.StringVar(&o.Hex, "hex", footprint.HexPointy, "hex `orientation`: pointy (rows of cells along X, a tilemap's stagger axis y) or flat (columns along Z, stagger axis x)")
	fs.Float64Var(&o.Cell, "cell", o.Cell, "distance between neighbouring cell centres in world `units`: a square's side or a hexagon's width across its flats")
	fs.StringVar(&o.Align, "align", o.Align, "where the model's origin falls on a square grid: center of a cell, where pkg/placement stands an object, or corner, for a model an even number of cells across centred on its origin")
	fs.Float64Var(&o.Coverage, "coverage", o.Coverage, "`fraction` of a cell's area the ground silhouette must cover to cover the cell")
	fs.Float64Var(&o.HeightMin, "height-min", 0, "count only the geometry within this `height` of the model's lowest point as ground contact, so a roof overhang or a balcony blocks no cell (default 0, the whole model)")
	fs.BoolVar(&o.FillHoles, "fill-holes", o.FillHoles, "cover the inside of a closed outline, such as walls standing on no floor")
	fs.StringVar(&o.Pivot, "pivot", o.Pivot, "pivot `cell` the footprint is placed at and turns about: origin (the cell under the model's origin, a sprite's bottom centre), center or bottom-center (of the covered cells)")
	fs.StringVar(&o.Rotations, "rotations", o.Rotations, "allowed `rotations`: auto (those the shape and its doors need: a shape equal under a turn skips it), all, none, or turns such as 0,1 (quarter turns on square, sixth turns on hex)")
	fs.StringVar(&requires, "requires", "", "comma-separated `tags` every covered cell must have, such as soil")
	fs.StringVar(&forbids, "forbids", "", "comma-separated `tags` no covered cell may have, such as water")
	fs.StringVar(&adjacent, "adjacent", "", "comma-separated `tags` each of which some cell next to the footprint must have, such as road")
	fs.StringVar(&tagsPath, "tags", "", "YAML `file` mapping footprint names to more requires, forbids and adjacent tags, such as 'barn: {forbids: [water]}'")
	fs.StringVar(&doorNames, "doors", defaultDoorNames, "comma-separated node name `globs`, matched case-insensitively, that mark a door or entrance; empty finds none")
	fs.StringVar(&o.DoorTag, "door-tag", o.DoorTag, "`tag` the entrance cell in front of each door must have; empty asks none")
	fs.BoolVar(&sprite, "sprite", false, "inputs are PNG sprites: a pixel at least half opaque covers its cell")
	fs.IntVar(&spriteCell, "sprite-cell", 16, "sprite `pixels` per cell")
	fs.IntVar(&spriteBase, "sprite-base", 0, "count only the bottom `rows` of sprite pixels, the base of a side or three-quarter view sprite (default 0, every row)")
	fs.StringVar(&preview, "preview", "", "write a PNG `file` of each footprint's cells over its top-down silhouette, with door cells and the pivot marked")
	fs.IntVar(&previewCell, "preview-cell", 24, "preview `pixels` per cell")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) == 0 {
			return clikit.Usagef("footprint needs models (.glb, .gltf, .obj, .stl, .fbx), scenes (.scene.yaml), or PNG sprites with -sprite")
		}
		if name != "" && len(args) != 1 {
			return clikit.Usagef("-name names one input; drop it to name each footprint after its file")
		}
		if out != "" && !isYAML(out) {
			return clikit.Usagef("-o must end in .yaml or .yml, got %q", out)
		}
		if preview != "" && !strings.EqualFold(filepath.Ext(preview), ".png") {
			return clikit.Usagef("-preview must end in .png, got %q", preview)
		}
		if previewCell < 2 || previewCell > 256 {
			return clikit.Usagef("-preview-cell must lie in 2..256, got %d", previewCell)
		}
		o.Lattice = placement.Lattice(strings.ToLower(strings.TrimSpace(lattice)))
		o.Hex = strings.ToLower(strings.TrimSpace(o.Hex))
		if err := clikit.CheckValue("hex", o.Hex, footprint.HexPointy, footprint.HexFlat); err != nil {
			return err
		}
		if sprite {
			for _, f := range []string{"cell", "align", "height-min"} {
				if set[f] {
					return clikit.Usagef("-%s applies to models; sprites use -sprite-cell and -sprite-base", f)
				}
			}
			if spriteCell < 1 || spriteBase < 0 {
				return clikit.Usagef("-sprite-cell must be at least 1 and -sprite-base at least 0, got %d and %d", spriteCell, spriteBase)
			}
			o.Cell = float64(spriteCell)
		} else if set["sprite-cell"] || set["sprite-base"] {
			return clikit.Usagef("-sprite-cell and -sprite-base apply with -sprite")
		}
		o.Requires, o.Forbids, o.Adjacent = splitList(requires), splitList(forbids), splitList(adjacent)
		o.DoorTag = strings.TrimSpace(o.DoorTag)
		if err := o.Validate(); err != nil {
			return clikit.Usagef("%v", err)
		}
		globs := splitList(strings.ToLower(doorNames))
		for _, g := range globs {
			if _, err := path.Match(g, ""); err != nil {
				return clikit.Usagef("-doors: bad glob %q", g)
			}
		}
		rules := map[string]footprint.TagRules{}
		if tagsPath != "" {
			data, err := os.ReadFile(tagsPath)
			if err != nil {
				return err
			}
			if rules, err = footprint.ParseTags(data); err != nil {
				return clikit.Usagef("-tags %s: %v", tagsPath, err)
			}
		}
		names := make([]string, len(args))
		for i, in := range args {
			if names[i] = name; name == "" {
				names[i] = footprintStem(in)
			}
			if names[i] == "" || strings.TrimSpace(names[i]) != names[i] {
				return clikit.Usagef("footprint name %q of %s is empty or has surrounding spaces; pass -name", names[i], in)
			}
			if slices.Contains(names[:i], names[i]) {
				return clikit.Usagef("two inputs make footprint %q; give them different file names", names[i])
			}
			isPNG := strings.EqualFold(filepath.Ext(in), ".png")
			if sprite && !isPNG {
				return clikit.Usagef("-sprite reads PNG sprites, got %s", in)
			}
			if !sprite && isPNG {
				return clikit.Usagef("%s is an image; pass -sprite to read sprites", in)
			}
		}

		doc := footprintResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "footprint", Diagnostics: []diag.Diagnostic{}}, Lattice: string(o.Lattice), Cell: o.Cell, Output: out}
		if o.Lattice == placement.Hex {
			doc.Hex = o.Hex
		}
		var results []*footprint.Result
		var fps []placement.Footprint
		for i, in := range args {
			fo := rules[names[i]].Apply(o)
			fo.Name = names[i]
			if err := fo.Validate(); err != nil {
				return clikit.Usagef("-tags %s: footprint %q: %v", tagsPath, names[i], err)
			}
			var res *footprint.Result
			var err error
			if sprite {
				res, err = footprintSprite(in, spriteBase, fo)
			} else {
				res, err = footprintModel(in, globs, fo, &doc)
			}
			if err != nil {
				return err
			}
			for _, d := range res.Diagnostics {
				d.File = in
				doc.Diagnostics = append(doc.Diagnostics, d)
			}
			results = append(results, res)
			doc.Footprints = append(doc.Footprints, footprintReport(in, res))
			if res.OK {
				fps = append(fps, res.Footprint)
			}
		}
		diag.Sort(doc.Diagnostics)

		failed := diag.HasErrors(doc.Diagnostics)
		if !failed {
			var existing *placement.Document
			if out != "" {
				data, err := os.ReadFile(out)
				switch {
				case err == nil:
					if existing, err = placement.Parse(data); err != nil {
						return fmt.Errorf("%s: %w", out, err)
					}
				case !errors.Is(err, os.ErrNotExist):
					return err
				}
			}
			merged, replaced, err := footprint.Merge(existing, o.Lattice, fps)
			if err != nil {
				return fmt.Errorf("%s: %w", out, err)
			}
			doc.Replaced = replaced
			data, err := placement.Encode(merged)
			if err != nil {
				return err
			}
			if out == "" {
				doc.Document = string(data)
			} else {
				if err := mkParent(out); err != nil {
					return err
				}
				if err := mediaexr.WriteFileAtomic(out, func(w io.Writer) error { _, err := w.Write(data); return err }); err != nil {
					return err
				}
			}
		}
		if preview != "" {
			if img := footprint.Preview(results, previewCell); img != nil {
				if err := mkParent(preview); err != nil {
					return err
				}
				if err := mediaexr.WritePNG(preview, img); err != nil {
					return err
				}
				doc.Preview = preview
			}
		}
		if out == "" && !asJSON {
			fmt.Fprint(a.Stdout, doc.Document)
			return a.Finish(false, &doc, &doc.Result)
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) { footprintText(w, &doc) })
	}
}

func footprintText(w io.Writer, doc *footprintResult) {
	for _, f := range doc.Footprints {
		if !f.OK {
			fmt.Fprintf(w, "%s: no footprint\n", f.Name)
			continue
		}
		fmt.Fprintf(w, "%s: %dx%d cells, %d covered, pivot (%d,%d)", f.Name, f.Width, f.Height, f.Covered, f.Pivot[0], f.Pivot[1])
		if len(f.Rotations) > 0 {
			fmt.Fprintf(w, ", rotations %v", f.Rotations)
		}
		if len(f.Adjacent) > 0 {
			fmt.Fprintf(w, ", adjacent %s", strings.Join(f.Adjacent, ","))
		}
		fmt.Fprintln(w)
		for _, row := range f.Mask {
			fmt.Fprintf(w, "  %s\n", row)
		}
	}
	if doc.Output != "" && !diag.HasErrors(doc.Diagnostics) {
		fmt.Fprintf(w, "document: %s", doc.Output)
		if len(doc.Replaced) > 0 {
			fmt.Fprintf(w, " (replaced %s)", strings.Join(doc.Replaced, ", "))
		}
		fmt.Fprintln(w)
	}
	if doc.Preview != "" {
		fmt.Fprintf(w, "preview: %s\n", doc.Preview)
	}
}

func footprintReport(in string, res *footprint.Result) footprintEntry {
	f := res.Footprint
	e := footprintEntry{Name: f.Name, Input: in, OK: res.OK}
	if !res.OK {
		return e
	}
	e.Mask, e.Pivot, e.Rotations = f.Mask, [2]int{f.Pivot.X, f.Pivot.Y}, f.Rotations
	e.Requires, e.Forbids, e.Adjacent = f.Requires, f.Forbids, f.Adjacent
	for _, g := range f.Entrances {
		e.Entrances = append(e.Entrances, footprintGate{Cell: [2]int{g.Cell.X, g.Cell.Y}, Requires: g.Requires})
	}
	e.Width, e.Height, e.Covered, e.OriginOffset = res.Width, res.Height, res.Covered, res.OriginOffset
	for _, d := range res.Doors {
		e.Doors = append(e.Doors, footprintDoor{Name: d.Name, Cell: [2]int{d.Cell.X, d.Cell.Y}, Front: [2]int{d.Front.X, d.Front.Y}, Enclosed: d.Enclosed})
	}
	return e
}

func footprintSprite(in string, base int, o footprint.Options) (*footprint.Result, error) {
	f, err := os.Open(in)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", in, err)
	}
	return footprint.FromAlpha(img, base, o)
}

// footprintModel loads the model or scene at in and computes its footprint from its visible triangles and the nodes globs name as doors.
func footprintModel(in string, globs []string, o footprint.Options, doc *footprintResult) (*footprint.Result, error) {
	lower := strings.ToLower(in)
	for _, suffix := range []string{".sculpt.yaml", ".cad.yaml", ".assembly.yaml"} {
		if strings.HasSuffix(lower, suffix) {
			return nil, clikit.Usagef("footprint reads models and scenes; export %s to a .glb first with kiln export", in)
		}
	}
	var (
		sc  *sceneclothedit1.Scene
		ds  []diag.Diagnostic
		err error
	)
	if isYAML(lower) {
		sc, ds, err = sceneclothedit1.Load(in, scenecore2.LoadOptions{})
	} else {
		abs, aerr := filepath.Abs(in)
		if aerr != nil {
			return nil, aerr
		}
		sc, ds, err = sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(abs)), filepath.Base(abs), scenecore2.ImportOptions{})
	}
	doc.Diagnostics = append(doc.Diagnostics, ds...)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", in, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, fmt.Errorf("load %s: it has errors", in)
	}
	var tris [][3][3]float64
	for _, m := range sceneclothedit3.WorldMeshes(sc) {
		for _, t := range m.Tris {
			tris = append(tris, [3][3]float64{m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]})
		}
	}
	return footprint.FromTriangles(tris, doorMarkers(sc, globs), o)
}

// doorMarkers returns the nodes whose names match globs, depth first under each layer in name order; a matching node's children are not searched, so a door's own parts do not count again.
func doorMarkers(sc *sceneclothedit1.Scene, globs []string) []footprint.Marker {
	if len(globs) == 0 {
		return nil
	}
	var out []footprint.Marker
	var walk func(n *scene3d.Node)
	walk = func(n *scene3d.Node) {
		lower := strings.ToLower(n.Name)
		for _, g := range globs {
			if ok, _ := path.Match(g, lower); ok {
				t := n.WorldTransform()
				f := t.Rot.RotateVec3(math3d.Vec3{Z: 1})
				out = append(out, footprint.Marker{
					Name:    n.Name,
					Pos:     [3]float64{float64(t.Pos.X), float64(t.Pos.Y), float64(t.Pos.Z)},
					Forward: [3]float64{float64(f.X), float64(f.Y), float64(f.Z)},
				})
				return
			}
		}
		for _, c := range n.Children() {
			walk(c)
		}
	}
	layers := make([]string, 0, len(sc.Built.Layers))
	for l := range sc.Built.Layers {
		layers = append(layers, l)
	}
	sort.Strings(layers)
	for _, l := range layers {
		walk(sc.Built.Layers[l])
	}
	return out
}

// footprintStem is a file's name without its directory and extensions, such as barn for barn.scene.yaml.
func footprintStem(p string) string {
	base := filepath.Base(p)
	if i := strings.IndexByte(base, '.'); i > 0 {
		return base[:i]
	}
	return base
}

func isYAML(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	return ext == ".yaml" || ext == ".yml"
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func mkParent(p string) error {
	if dir := filepath.Dir(p); dir != "." {
		return os.MkdirAll(dir, 0o755)
	}
	return nil
}
