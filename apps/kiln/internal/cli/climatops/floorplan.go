package climatops

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// floorplanCommand generates walkable building interiors from a footprint.
var FloorplanCommand = &cliassemble2.Command{
	Name:    "floorplan",
	Summary: "Generate a walkable multi-storey building interior and its room graph from a footprint",
	Define:  defineFloorplan,
}

type FloorplanResult struct {
	clicore.JSONResult
	File        string                     `json:"file"`
	GraphFile   string                     `json:"graphFile"`
	Bytes       int                        `json:"bytes"`
	Meshes      int                        `json:"meshes"`
	Style       string                     `json:"style"`
	Floors      int                        `json:"floors"`
	Seed        int64                      `json:"seed"`
	Materials   []string                   `json:"materials"`
	Vertices    int                        `json:"vertices"`
	Triangles   int                        `json:"triangles"`
	Bounds      scenecore4.Box             `json:"bounds"`
	HasTangents bool                       `json:"hasTangents"`
	Graph       scenespline.FloorplanGraph `json:"graph"`
	NSGo        *FloorplanNSGoResult       `json:"nsgo,omitempty"`
}

// FloorplanNSGoResult is what -engine nsgo wrote: the scene, the other files it names, and its CSG primitive and opening counts.
type FloorplanNSGoResult struct {
	Scene      string   `json:"scene"`
	Files      []string `json:"files"`
	Primitives int      `json:"primitives"`
	Openings   int      `json:"openings"`
}

// parseFootprint reads -footprint: a preset name, or corners "x,z x,z ..." in metres.
func parseFootprint(raw string) (shape string, poly [][2]float64, err error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if slices.Contains(scenespline.FloorplanShapes(), s) {
		return s, nil, nil
	}
	for _, pt := range strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ';' }) {
		xs, zs, ok := strings.Cut(pt, ",")
		x, errX := strconv.ParseFloat(strings.TrimSpace(xs), 64)
		z, errZ := strconv.ParseFloat(strings.TrimSpace(zs), 64)
		if !ok || errX != nil || errZ != nil {
			return "", nil, fmt.Errorf("-footprint wants one of %s or corners \"x,z x,z ...\", got %q", strings.Join(scenespline.FloorplanShapes(), ", "), raw)
		}
		poly = append(poly, [2]float64{x, z})
	}
	return "", poly, nil
}

func defineFloorplan(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		footprint string
		spec      scenespline.FloorplanSpec
		out       string
		graphOut  string
		engine    string
		asJSON    bool
	)
	fs.StringVar(&footprint, "footprint", scenespline.DefaultFloorplanShape, fmt.Sprintf("footprint `shape` (%s) sized by -width and -depth, or corners \"x,z x,z ...\" in metres with axis-aligned edges on a %g m grid", strings.Join(scenespline.FloorplanShapes(), ", "), scenespline.FloorplanGrid))
	fs.Float64Var(&spec.Width, "width", 0, "preset footprint width along X in `metres` (0 uses 12 for rect, 16 for l, 18 for u and t)")
	fs.Float64Var(&spec.Depth, "depth", 0, "preset footprint depth along Z in `metres` (0 uses 8 for rect, 14 otherwise)")
	fs.IntVar(&spec.Floors, "floors", scenespline.DefaultFloorplanFloors, fmt.Sprintf("number of storeys `N` (%d-%d)", scenespline.MinBuildingFloors, scenespline.MaxBuildingFloors))
	fs.Float64Var(&spec.FloorHeight, "floor-height", scenespline.DefaultFloorplanFloorHeight, "floor-to-floor height in `metres`")
	fs.StringVar(&spec.Style, "style", scenespline.DefaultBuildingStyle, "facade, stairs and furniture `style`: "+strings.Join(scenespline.BuildingStyles(), ", "))
	fs.Int64Var(&spec.Seed, "seed", scenespline.DefaultFloorplanSeed, "deterministic `seed` for the room layout, lit windows and furniture")
	fs.Float64Var(&spec.WallThickness, "wall-thickness", scenespline.DefaultFloorplanWallThickness, "interior wall thickness in `metres`")
	fs.Float64Var(&spec.DoorWidth, "door-width", scenespline.DefaultFloorplanDoorWidth, "doorway width in `metres`")
	fs.Float64Var(&spec.DoorHeight, "door-height", scenespline.DefaultFloorplanDoorHeight, "doorway height in `metres`")
	fs.Float64Var(&spec.MinRoom, "min-room", scenespline.DefaultFloorplanMinRoom, "smallest clear room width and depth in `metres`")
	fs.Float64Var(&spec.CorridorWidth, "corridor-width", scenespline.DefaultFloorplanCorridorWidth, "smallest clear corridor width in `metres`")
	fs.BoolVar(&spec.Furnish, "furnish", false, "furnish rooms by type: living, bed, kitchen, office and storage")
	fs.StringVar(&out, "o", "", "output `.glb` file")
	fs.StringVar(&graphOut, "graph", "", "room graph `JSON` file (empty writes <out>.rooms.json)")
	fs.StringVar(&engine, "engine", "", "also write the level for this `engine` beside -o: nsgo, an NSGo Game <stem>.scene.yaml that keeps it editable as CSG, each storey and the roof a combiner with a collider whose box primitives are the walls, slabs and trim and whose subtract boxes are the doorways and windows, with its <stem>.<material>.material.yaml files and the stairs and furniture in <stem>.props.glb")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clicore.Usagef("floorplan takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clicore.Usagef("floorplan needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		engine = strings.ToLower(strings.TrimSpace(engine))
		if engine != "" && engine != "nsgo" {
			return clicore.Usagef("-engine must be nsgo, got %q", engine)
		}
		stem := strings.TrimSuffix(out, filepath.Ext(out))
		if graphOut == "" {
			graphOut = stem + ".rooms.json"
		}
		shape, poly, err := parseFootprint(footprint)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		spec.Shape, spec.Footprint = shape, poly

		var nsgo *scenespline.FloorplanNSGo
		var sc *sceneclothedit1.Scene
		var st scenespline.FloorplanStats
		if engine == "nsgo" {
			sc, st, nsgo, err = scenespline.BuildFloorplanNSGo(spec, filepath.Base(stem))
		} else {
			sc, st, err = scenespline.BuildFloorplan(spec)
		}
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
		if err != nil {
			return err
		}
		graph, err := json.MarshalIndent(st.Graph, "", "  ")
		if err != nil {
			return err
		}
		type file struct {
			path string
			data []byte
		}
		files := []file{{out, glb}, {graphOut, append(graph, '\n')}}
		var nsgoDoc *FloorplanNSGoResult
		if nsgo != nil {
			dir := filepath.Dir(out)
			nsgoFiles, err := floorplanNSGoFiles(nsgo)
			if err != nil {
				return err
			}
			nsgoDoc = &FloorplanNSGoResult{Scene: filepath.Join(dir, nsgo.Doc.Name+".scene.yaml"), Files: []string{}, Primitives: nsgo.Primitives, Openings: nsgo.Openings}
			for _, name := range slices.Sorted(maps.Keys(nsgoFiles)) {
				path := filepath.Join(dir, name)
				files = append(files, file{path, nsgoFiles[name]})
				if path != nsgoDoc.Scene {
					nsgoDoc.Files = append(nsgoDoc.Files, path)
				}
			}
		}
		for _, f := range files {
			if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(f.path, f.data); err != nil {
				return err
			}
		}

		doc := FloorplanResult{
			JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "floorplan", Diagnostics: []diag.Diagnostic{}},
			File:        out,
			GraphFile:   graphOut,
			Bytes:       len(glb),
			Meshes:      report.Meshes,
			Style:       st.Style,
			Floors:      st.Floors,
			Seed:        spec.Seed,
			Materials:   st.Materials,
			Vertices:    st.Vertices,
			Triangles:   st.Triangles,
			Bounds:      st.Bounds,
			HasTangents: st.HasTangents,
			Graph:       st.Graph,
			NSGo:        nsgoDoc,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "generated %d-storey %s floorplan (%d rooms, %d doors, %d stairs, %d windows, %d tris) -> %s (%d bytes), room graph -> %s\n",
				st.Floors, st.Style, len(st.Graph.Rooms), len(st.Graph.Doors), len(st.Graph.Stairs), len(st.Graph.Windows), st.Triangles, out, len(glb), graphOut)
			if nsgoDoc != nil {
				fmt.Fprintf(w, "NSGo Game CSG scene (%d box primitives, %d openings) -> %s\n", nsgoDoc.Primitives, nsgoDoc.Openings, nsgoDoc.Scene)
			}
		})
	}
}

// floorplanNSGoFiles encodes the files of an -engine nsgo floorplan by name: the scene, its materials, the emission map and the props model.
func floorplanNSGoFiles(n *scenespline.FloorplanNSGo) (map[string][]byte, error) {
	files := map[string][]byte{}
	scene, err := sceneformat.Encode(n.Doc)
	if err != nil {
		return nil, err
	}
	files[n.Doc.Name+".scene.yaml"] = scene
	for name, m := range n.Materials {
		if files[name], err = resource.Encode(m); err != nil {
			return nil, err
		}
	}
	if n.EmissiveMap != "" {
		img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
		img.Set(0, 0, color.White)
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, err
		}
		files[n.EmissiveMap] = buf.Bytes()
	}
	if n.Props != nil {
		glb, _, err := sceneexportglb.ExportGLB(n.Props, nil)
		if err != nil {
			return nil, err
		}
		files[n.PropsFile] = glb
	}
	return files, nil
}
