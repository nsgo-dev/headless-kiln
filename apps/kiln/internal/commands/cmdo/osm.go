package cmdo

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/importsidecar"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/osm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/osmcity"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/pathexport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// OsmCommand imports an OpenStreetMap file as a city scene. It is a command of its own rather than a kind of kiln import: import stages one model with a framed camera and a floor, and its flags (-unit, -up, -center, -normalize-size, -look) are about that model, while a map becomes several models, a lane graph and splines placed by latitude and longitude, with flags for the projection, storey heights and terrain.
var OsmCommand = &clikit.Command{
	Name:    "osm",
	Args:    "<map.osm|map.json>",
	Summary: "Import an OpenStreetMap XML or Overpass JSON file as a city scene: buildings extruded with their heights and roofs, a road network with junctions and a lane graph, railway splines, water, parks and land use, optionally draped over an elevation grid, with OpenStreetMap's attribution beside every file",
	Define:  osmDefine,
}

// OsmFile is a file kiln osm wrote, with the credit sidecar beside it.
type OsmFile struct {
	Path   string `json:"path"`
	Role   string `json:"role"` // scene, model, laneGraph or paths
	Bytes  int    `json:"bytes"`
	Credit string `json:"credit"`
}

// OsmResult is kiln osm's -json document.
type OsmResult struct {
	clikit.Result
	Input  string                   `json:"input"`
	Format string                   `json:"format,omitempty"`
	Scene  string                   `json:"scene,omitempty"`
	Files  []OsmFile                `json:"files,omitempty"`
	Models map[string]osmcity.Stats `json:"models,omitempty"`
	Report *osmcity.Report          `json:"report,omitempty"`
}

func osmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out, origin, heightmap string
		levelHeight, laneWidth float64
		levels                 int
		asJSON                 bool
	)
	fs.StringVar(&out, "o", "", "output scene `file` ending in .scene.yaml (default <map dir>/<map stem>.scene.yaml); the models, lane graph and splines are written beside it as <scene stem>.<part>.glb, .lanes.json and .paths.scene.yaml")
	fs.StringVar(&origin, "origin", "", "`lat,lon` in degrees at the scene's origin (default the middle of the file's bounds, or of its nodes)")
	fs.StringVar(&heightmap, "heightmap", "", "elevation grid `file` (SRTM .hgt, Esri .asc or GeoTIFF) to drape the map over: one in degrees is placed by its corner, one in metres centred on the origin")
	fs.Float64Var(&levelHeight, "level-height", osmcity.DefaultLevelHeight, "height of one storey in `metres`, for building:levels, building:min_level and roof:levels")
	fs.IntVar(&levels, "levels", osmcity.DefaultLevels, "storeys `N` of a building that tags no height or levels")
	fs.Float64Var(&laneWidth, "lane-width", osmcity.DefaultLaneWidth, "lane width in `metres` for roads that tag no width")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("osm takes one OpenStreetMap file (.osm or Overpass .json), got %d arguments", len(args))
		}
		in := args[0]
		lower := strings.ToLower(in)
		if strings.HasSuffix(lower, ".pbf") {
			return clikit.Usagef("%s: PBF extracts are not read; convert one to OSM XML first, as osmium cat map.osm.pbf -o map.osm does", in)
		}
		if out == "" {
			stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
			out = filepath.Join(filepath.Dir(in), stem+".scene.yaml")
		}
		if !strings.HasSuffix(out, ".scene.yaml") {
			return clikit.Usagef("-o %q must end with .scene.yaml", out)
		}
		opt := osmcity.Options{LevelHeight: levelHeight, Levels: levels, LaneWidth: laneWidth}
		if levelHeight <= 0 || math.IsNaN(levelHeight) || math.IsInf(levelHeight, 0) {
			return clikit.Usagef("-level-height must be positive metres, got %v", levelHeight)
		}
		if levels < 1 {
			return clikit.Usagef("-levels must be at least 1, got %d", levels)
		}
		if laneWidth <= 0 || math.IsNaN(laneWidth) || math.IsInf(laneWidth, 0) {
			return clikit.Usagef("-lane-width must be positive metres, got %v", laneWidth)
		}
		if origin != "" {
			o, err := parseLatLon(origin)
			if err != nil {
				return clikit.Usagef("-origin: %v", err)
			}
			opt.Origin = &o
		}
		if heightmap != "" {
			g, err := sceneterraingen.LoadTerrainGrid(heightmap)
			if err != nil {
				return err
			}
			if opt.Heightmap, err = osmcity.NewHeightmap(g); err != nil {
				return clikit.Usagef("-heightmap %s: %v", heightmap, err)
			}
		}
		data, err := os.ReadFile(in)
		if err != nil {
			return err
		}
		d, err := osm.Decode(data)
		if err != nil {
			return fmt.Errorf("%s: %w", in, err)
		}
		doc := OsmResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "osm", Diagnostics: []diag.Diagnostic{}}, Input: in, Format: d.Format}
		res, err := osmcity.Build(d, opt)
		if err != nil {
			return fmt.Errorf("%s: %w", in, err)
		}
		if err := writeCity(res, out, &doc); err != nil {
			return err
		}
		doc.Models = res.Stats
		doc.Report = &res.Report
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			c := res.Report.Counts
			fmt.Fprintf(w, "%s: %d buildings, %d building parts, %d roads, %d railways, %d water, %d parks, %d land use", out, c.Buildings, c.BuildingParts, c.Roads, c.Railways, c.Water, c.Parks, c.Landuse)
			if n := len(res.Report.Skipped); n > 0 {
				fmt.Fprintf(w, "; %d skipped (-json lists why)", n)
			}
			fmt.Fprintln(w)
			for _, f := range doc.Files[1:] {
				fmt.Fprintf(w, "  %s (%d bytes)\n", f.Path, f.Bytes)
			}
			fmt.Fprintf(w, "  map data %s\n", osmcity.AttributionNotice)
		})
	}
}

func parseLatLon(s string) ([2]float64, error) {
	a, b, ok := strings.Cut(s, ",")
	if !ok {
		return [2]float64{}, fmt.Errorf("want lat,lon, got %q", s)
	}
	lat, err1 := strconv.ParseFloat(strings.TrimSpace(a), 64)
	lon, err2 := strconv.ParseFloat(strings.TrimSpace(b), 64)
	if err1 != nil || err2 != nil || math.Abs(lat) > 90 || math.Abs(lon) > 180 {
		return [2]float64{}, fmt.Errorf("want a latitude in [-90, 90] and a longitude in [-180, 180], got %q", s)
	}
	return [2]float64{lat, lon}, nil
}

// writeCity writes the models, lane graph and railway splines beside out, then the scene drawing the models, each with OpenStreetMap's credit in its import sidecar, and lists them in doc, the scene first.
func writeCity(res *osmcity.Result, out string, doc *OsmResult) error {
	dir := filepath.Dir(out)
	stem := strings.TrimSuffix(filepath.Base(out), ".scene.yaml")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var files []OsmFile
	write := func(name, role string, data []byte) error {
		p := filepath.Join(dir, name)
		if err := mediaexr.WriteFile(p, data); err != nil {
			return err
		}
		credit, err := writeCredit(p)
		if err != nil {
			return err
		}
		files = append(files, OsmFile{Path: p, Role: role, Bytes: len(data), Credit: credit})
		return nil
	}
	models := map[string]string{}
	for _, key := range osmcity.ModelOrder {
		b := res.Models[key]
		if b == nil {
			continue
		}
		glb, _, err := sceneexportglb.ExportGLB(b, nil)
		if err != nil {
			return fmt.Errorf("osm: export %s: %w", key, err)
		}
		name := stem + "." + key + ".glb"
		if err := write(name, "model", glb); err != nil {
			return err
		}
		models[key] = name
	}
	if res.LaneGraph != nil {
		raw, err := json.MarshalIndent(res.LaneGraph, "", "  ")
		if err != nil {
			return err
		}
		if err := write(stem+".lanes.json", "laneGraph", append(raw, '\n')); err != nil {
			return err
		}
	}
	if len(res.Rails.Paths) > 0 {
		set := res.Rails
		set.Name = stem
		pf, err := pathexport.Files(&set, "nsgo")
		if err != nil {
			return err
		}
		for _, f := range pf {
			if err := write(f.Name, "paths", f.Data); err != nil {
				return err
			}
		}
	}
	scene, err := sceneformat.Encode(res.Scene(stem, models))
	if err != nil {
		return fmt.Errorf("osm: encode scene: %w", err)
	}
	if _, err := sceneformat.ParseWith(scene, sceneformat.ParseOptions{File: out}); err != nil {
		return fmt.Errorf("osm: the written scene does not validate: %w", err)
	}
	if err := write(filepath.Base(out), "scene", scene); err != nil {
		return err
	}
	// The scene leads the list.
	doc.Scene = out
	doc.Files = append([]OsmFile{files[len(files)-1]}, files[:len(files)-1]...)
	return nil
}

// writeCredit records OpenStreetMap's attribution in the NSGo Game import sidecar beside path, as kiln assets records a library asset's licence, so game release and game credits list it.
func writeCredit(path string) (string, error) {
	return importsidecar.Update(path, func(f *importsettings.File) {
		f.Credit = &importsettings.Credit{
			Author:  osmcity.AttributionAuthor,
			License: osmcity.AttributionLicense,
			Source:  osmcity.AttributionSource,
			Notice:  osmcity.AttributionNotice,
		}
	})
}
