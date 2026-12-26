package cmdp

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/pointcache"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// PcacheCommand bakes VFX point caches from a model's surface, volume or vertices.
var PcacheCommand = &clikit.Command{
	Name:    "pcache",
	OutExts: []string{".pcache", ".exr", ".png"},
	Args:    "<model|scene>",
	Summary: "Bake a VFX point cache from a model's surface, volume or vertices, with normals, vertex colours, UVs and base colour, as a Unity VFX Graph .pcache or as EXR/PNG point textures with a JSON sidecar",
	Define:  pcacheDefine,
}

// defaultPoints is -points in surface and volume mode when it is not given.
const defaultPoints = 4096

// PcacheResult is kiln pcache's -json document.
type PcacheResult struct {
	clikit.Result
	Input     string             `json:"input"`
	Output    string             `json:"output"`
	Format    pointcache.Format  `json:"format"`
	Encoding  string             `json:"encoding,omitempty"`
	Mode      pointcache.Mode    `json:"mode"`
	Seed      int64              `json:"seed"`
	Uniform   bool               `json:"uniform,omitempty"`
	Points    int                `json:"points"`
	Attrs     []pointcache.Attr  `json:"attrs"`
	Triangles int                `json:"triangles"`
	Area      float64            `json:"area"`
	Volume    float64            `json:"volume,omitempty"`
	Min       [3]float32         `json:"min"`
	Max       [3]float32         `json:"max"`
	Sidecar   string             `json:"sidecar,omitempty"`
	Textures  map[string]string  `json:"textures,omitempty"`
	Preview   string             `json:"preview,omitempty"`
	Notes     []string           `json:"notes,omitempty"`
	Layout    *pcacheLayoutBrief `json:"layout,omitempty"`
}

type pcacheLayoutBrief struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

func pcacheDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out      string
		points   int
		mode     string
		seed     int64
		uniform  bool
		attrList string
		format   string
		encoding string
		preview  string
		asJSON   bool
	)
	fs.StringVar(&out, "o", "", "output `file`: a .pcache, or for -format exr|png the position texture, with <stem>.<attribute>.<ext> textures and the <stem>.json sidecar beside it")
	fs.IntVar(&points, "points", defaultPoints, fmt.Sprintf("exact number of `points`, at most %d (%d with -uniform); in vertex mode 0 keeps every vertex and fewer keeps a seeded subset (default %d, and every vertex in vertex mode)", pointcache.MaxPoints, pointcache.MaxUniformPoints, defaultPoints))
	fs.StringVar(&mode, "mode", string(pointcache.Surface), "where points go: surface (area-weighted on the triangles), volume (inside the closed mesh, taking the nearest surface point's other attributes) or vertex (on each vertex)")
	fs.Int64Var(&seed, "seed", 1, "`seed` of every random draw; the same seed writes the same bytes")
	fs.BoolVar(&uniform, "uniform", false, "relax surface and volume points into blue noise (Poisson-disk-like spacing) by weighted sample elimination from five times as many candidates")
	fs.StringVar(&attrList, "attrs", "position,normal", "comma-separated `attributes` to write: position (required), normal, color (interpolated linear vertex colour), uv, albedo (linear base colour factor times the base colour texture at the uv)")
	fs.StringVar(&format, "format", "", "`format`: pcache, exr (float32 point textures) or png (16-bit point textures over each attribute's range) (default from -o's extension, else pcache)")
	fs.StringVar(&encoding, "encoding", "binary", "`encoding` of a .pcache: binary (little-endian float32) or ascii")
	fs.StringVar(&preview, "preview", "", "also write a PNG `file` of the mesh beside its points from the same view")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) != 1 {
			return clikit.Usagef("pcache takes one model (.glb, .gltf, .obj, .stl, .fbx) or scene (.scene.yaml)")
		}
		in := args[0]
		if out == "" {
			return clikit.Usagef("-o is required: the .pcache, or the position texture for -format exr|png")
		}
		m := pointcache.Mode(strings.ToLower(mode))
		if !slices.Contains(pointcache.Modes, m) {
			return clikit.Usagef("-mode must be surface, volume or vertex, got %q", mode)
		}
		if m == pointcache.Vertex && !set["points"] {
			points = 0
		}
		if points < 0 || points > pointcache.MaxPoints || (points == 0 && m != pointcache.Vertex) {
			return clikit.Usagef("-points must lie in 1..%d, got %d", pointcache.MaxPoints, points)
		}
		if uniform && m == pointcache.Vertex {
			return clikit.Usagef("-uniform relaxes surface and volume points; vertex points sit on the vertices")
		}
		if uniform && points > pointcache.MaxUniformPoints {
			return clikit.Usagef("-uniform takes at most %d points, got %d", pointcache.MaxUniformPoints, points)
		}
		attrs, err := pointcache.ParseAttrs(attrList)
		if err != nil {
			return clikit.Usagef("-attrs: %v", err)
		}
		f := pointcache.Format(strings.ToLower(format))
		if f == "" {
			f = pointcache.PCache
			if e := pointcache.Format(strings.TrimPrefix(strings.ToLower(filepath.Ext(out)), ".")); slices.Contains(pointcache.Formats, e) {
				f = e
			}
		}
		if !slices.Contains(pointcache.Formats, f) {
			return clikit.Usagef("-format must be pcache, exr or png, got %q", format)
		}
		if want := "." + string(f); !strings.EqualFold(filepath.Ext(out), want) {
			return clikit.Usagef("-o must end in %s for -format %s, got %q", want, f, out)
		}
		if encoding != "binary" && encoding != "ascii" {
			return clikit.Usagef("-encoding must be binary or ascii, got %q", encoding)
		}
		if set["encoding"] && f != pointcache.PCache {
			return clikit.Usagef("-encoding applies to -format pcache only")
		}
		if preview != "" && !strings.EqualFold(filepath.Ext(preview), ".png") {
			return clikit.Usagef("-preview must end in .png, got %q", preview)
		}

		doc := PcacheResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "pcache", Diagnostics: []diag.Diagnostic{}}, Input: in, Output: out, Format: f, Mode: m, Seed: seed, Uniform: uniform, Attrs: attrs}
		mesh, err := loadPcacheMesh(in, &doc)
		if err != nil {
			return err
		}
		cloud, err := pointcache.Sample(mesh, pointcache.Options{Mode: m, Points: points, Seed: seed, Uniform: uniform})
		if err != nil {
			return err
		}
		doc.Points, doc.Triangles, doc.Area, doc.Volume, doc.Min, doc.Max = cloud.Len(), len(mesh.Tris), mesh.Area(), cloud.Volume, cloud.Min, cloud.Max
		for _, at := range attrs {
			switch {
			case at == pointcache.Color && !mesh.HasColors:
				doc.Notes = append(doc.Notes, "the model has no vertex colours, so color is white")
			case at == pointcache.UV && !mesh.HasUVs:
				doc.Notes = append(doc.Notes, "the model has no UVs, so uv is 0")
			case at == pointcache.Albedo && !mesh.HasTexture:
				doc.Notes = append(doc.Notes, "the model has no base colour texture, so albedo is the base colour factor")
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if f == pointcache.PCache {
			doc.Encoding = encoding
			comments := []string{fmt.Sprintf("Baked by kiln pcache from %s: mode %s, seed %d, uniform %t", filepath.Base(in), m, seed, uniform)}
			if err := pointcache.WritePCache(out, cloud, attrs, encoding == "binary", comments); err != nil {
				return err
			}
		} else {
			sc, err := pointcache.WriteTextures(out, cloud, attrs, f, pointcache.Sidecar{Generator: "kiln pcache", Mode: m, Seed: seed, Uniform: uniform})
			if err != nil {
				return err
			}
			files, sidecar := pointcache.TexturePaths(out, attrs)
			doc.Sidecar = sidecar
			doc.Textures = map[string]string{}
			for at, p := range files {
				doc.Textures[string(at)] = p
			}
			doc.Layout = &pcacheLayoutBrief{Width: sc.Width, Height: sc.Height}
		}
		if preview != "" {
			if err := os.MkdirAll(filepath.Dir(preview), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(preview, pointcache.Preview(mesh, cloud)); err != nil {
				return err
			}
			doc.Preview = preview
		}

		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			names := make([]string, len(attrs))
			for i, at := range attrs {
				names[i] = string(at)
			}
			fmt.Fprintf(w, "%s: %d %s points from %d triangles (%s) -> %s\n", filepath.Base(in), doc.Points, m, doc.Triangles, strings.Join(names, ", "), out)
			if doc.Sidecar != "" {
				fmt.Fprintf(w, "textures: %dx%d, sidecar %s\n", doc.Layout.Width, doc.Layout.Height, doc.Sidecar)
			}
			if doc.Preview != "" {
				fmt.Fprintf(w, "preview: %s\n", doc.Preview)
			}
			for _, n := range doc.Notes {
				fmt.Fprintf(w, "note: %s\n", n)
			}
		})
	}
}

// loadPcacheMesh loads the model or scene at in and collects its visible triangles.
func loadPcacheMesh(in string, doc *PcacheResult) (*pointcache.Mesh, error) {
	lower := strings.ToLower(in)
	for _, suffix := range []string{".sculpt.yaml", ".cad.yaml", ".assembly.yaml"} {
		if strings.HasSuffix(lower, suffix) {
			return nil, clikit.Usagef("pcache reads models and scenes; export %s to a .glb first with kiln export", in)
		}
	}
	var (
		sc  *sceneclothedit1.Scene
		ds  []diag.Diagnostic
		err error
	)
	if ext := filepath.Ext(lower); ext == ".yaml" || ext == ".yml" {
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
	return pointcache.FromBuilt(sc.Built)
}
