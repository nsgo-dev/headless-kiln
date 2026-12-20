package cmdsp

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	_ "image/gif"  // decode GIF input
	_ "image/jpeg" // decode JPEG input
	_ "image/png"  // decode PNG input
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritephysics"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spriteshatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// SpriteshatterCommand breaks a sprite into Voronoi shards with colliders.
var SpriteshatterCommand = &clikit.Command{
	Name:    "spriteshatter",
	Args:    "<sprite.png>",
	Summary: "Break a sprite into Voronoi shards for 2D destruction, spread evenly, gathered around an impact point or cut radially like glass, each a trimmed PNG with its offset, pivot, convex collider pieces, area-based mass and outward impulse, packed into an atlas with a JSON sidecar and, with -engine nsgo, an NSGo Game atlas and a 2D scene of the shards flying apart",
	Define:  spriteshatterDefine,
}

// SpriteshatterShard is one shard in the sidecar: where it is on the source and the atlas, and its physics.
type SpriteshatterShard struct {
	spriteshatter.Shard
	// Image is the shard's own trimmed PNG, from the output folder.
	Image string `json:"image"`
	// Frame is the shard's rectangle on the atlas.
	Frame mediasprite.SpriteRect `json:"frame"`
	// Velocity is, with -engine nsgo, the scene body's starting velocity in pixels per second, y down.
	Velocity *[2]float64 `json:"velocity,omitempty"`
}

// SpriteshatterSheet is the sidecar, shatter.json.
type SpriteshatterSheet struct {
	Version int    `json:"version"`
	Source  string `json:"source"`
	// Image is the atlas PNG, Width and Height its size; SourceW and SourceH are the sprite's.
	Image      string               `json:"image"`
	Width      int                  `json:"width"`
	Height     int                  `json:"height"`
	SourceW    int                  `json:"sourceW"`
	SourceH    int                  `json:"sourceH"`
	Seeding    string               `json:"seeding"`
	Seed       int64                `json:"seed"`
	Pieces     int                  `json:"pieces"`
	Impact     *[2]float64          `json:"impact,omitempty"`
	ImpactBias float64              `json:"impactBias,omitempty"`
	Origin     [2]float64           `json:"origin"`
	MinArea    float64              `json:"minArea"`
	Threshold  float64              `json:"threshold"`
	Tolerance  float64              `json:"tolerance"`
	Mass       float64              `json:"mass"`
	Speed      float64              `json:"speed,omitempty"`
	Momentum   float64              `json:"momentum,omitempty"`
	EmptyCells int                  `json:"emptyCells"`
	Merged     int                  `json:"merged"`
	Seeds      [][2]float64         `json:"seeds"`
	Shards     []SpriteshatterShard `json:"shards"`
}

type spriteshatterResult struct {
	clikit.Result
	Input   string             `json:"input"`
	Output  string             `json:"output"`
	Atlas   string             `json:"atlas"`
	Meta    string             `json:"meta"`
	Preview string             `json:"preview,omitempty"`
	Engine  []string           `json:"engine,omitempty"`
	Sheet   SpriteshatterSheet `json:"sheet"`
}

// pointFlag is a flag of x,y pixels.
type pointFlag struct {
	set bool
	p   spriteshatter.Vec
}

func (f *pointFlag) String() string {
	if f == nil || !f.set {
		return ""
	}
	return strconv.FormatFloat(f.p[0], 'g', -1, 64) + "," + strconv.FormatFloat(f.p[1], 'g', -1, 64)
}

func (f *pointFlag) Set(s string) error {
	xs, ys, ok := strings.Cut(s, ",")
	x, errX := strconv.ParseFloat(strings.TrimSpace(xs), 64)
	y, errY := strconv.ParseFloat(strings.TrimSpace(ys), 64)
	if !ok || errX != nil || errY != nil || math.IsNaN(x+y) || math.IsInf(x+y, 0) {
		return fmt.Errorf("want x,y in pixels, got %q", s)
	}
	f.set, f.p = true, spriteshatter.Vec{x, y}
	return nil
}

func readSprite(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, clikit.Usagef("%s: %v", path, err)
	}
	return img, nil
}

func spriteshatterDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	opts := spriteshatter.DefaultOptions()
	var (
		out, preview string
		engine       string
		speed        float64
		impact       pointFlag
		asJSON       bool
	)
	fs.IntVar(&opts.Pieces, "pieces", opts.Pieces, fmt.Sprintf("most `shards` (1-%d): one Voronoi seed each, fewer once empty cells drop and small ones merge", spriteshatter.MaxPieces))
	fs.Int64Var(&opts.Seed, "seed", 0, "random `seed` of the seeds' placement; the same seed gives the same shards")
	fs.Var(&impact, "impact", "gather seeds around this point, `x,y` pixels from the top left, so shards are small there, and fling shards away from it (default: they fly from the centre)")
	fs.Float64Var(&opts.ImpactBias, "impact-bias", opts.ImpactBias, "`share` of seeds (0-1) drawn towards -impact")
	fs.BoolVar(&opts.Radial, "radial", false, "cut like cracked glass instead: rings of spokes around -impact (or the centre)")
	fs.Float64Var(&opts.MinArea, "min-area", opts.MinArea, "merge shards of fewer opaque `pixels` into a neighbour")
	fs.Float64Var(&opts.Threshold, "threshold", opts.Threshold, "alpha `fraction` (0-1) a pixel must exceed to be inside a collider")
	fs.Float64Var(&opts.Tolerance, "tolerance", opts.Tolerance, "farthest `pixels` a collider's outline may stray from the traced one")
	fs.Float64Var(&opts.Mass, "mass", opts.Mass, "the whole sprite's `mass`, shared between the shards by area")
	fs.StringVar(&out, "o", "", "output `folder` for shards/*.png, atlas.png and shatter.json (default <sprite>-shatter)")
	fs.StringVar(&preview, "preview", "", "write a PNG `file` of the shards pushed outwards with their collider outlines")
	fs.StringVar(&engine, "engine", "", "also write engine `files` to the output folder: nsgo (shatter.nsgo.json, an NSGo Game atlas of the shards with their pieces as frame shapes, and shatter.scene.yaml, a 2D scene of the shards where they lie on the sprite as dynamic bodies flying apart)")
	fs.Float64Var(&speed, "speed", spriteshatter.DefaultSpeed, "with -engine, the `pixels` per second a shard of the mean mass flies off at; every shard gets the same momentum along its impulse, so lighter ones fly faster")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) != 1 {
			return clikit.Usagef("spriteshatter takes one sprite, got %d arguments", len(args))
		}
		in := args[0]
		if set["impact-bias"] && !impact.set {
			return clikit.Usagef("-impact-bias needs -impact")
		}
		if engine != "" && engine != spriteshatter.EngineNSGo {
			return clikit.Usagef("-engine must be %s, got %q", spriteshatter.EngineNSGo, engine)
		}
		if set["speed"] && engine == "" {
			return clikit.Usagef("-speed needs -engine")
		}
		if !(speed >= 0) || math.IsInf(speed, 0) {
			return clikit.Usagef("-speed must be 0 or more pixels per second, got %v", speed)
		}
		if impact.set {
			p := impact.p
			opts.Impact = &p
		}
		if err := opts.Validate(); err != nil {
			return clikit.Usagef("%v", err)
		}
		if preview != "" && !strings.EqualFold(filepath.Ext(preview), ".png") {
			return clikit.Usagef("-preview must end in .png, got %q", preview)
		}
		if out == "" {
			out = strings.TrimSuffix(in, filepath.Ext(in)) + "-shatter"
		}

		img, err := readSprite(in)
		if err != nil {
			return err
		}
		res, err := spriteshatter.Shatter(img, opts)
		if err != nil {
			return clikit.Usagef("%s: %v", in, err)
		}
		inputs := make([]mediasprite.SpriteAtlasInput, len(res.Shards))
		for i, s := range res.Shards {
			inputs[i] = mediasprite.SpriteAtlasInput{Name: s.Name, Image: s.Image}
		}
		ao := mediasprite.DefaultSpriteAtlasOptions()
		ao.MaxSize, ao.Trim = mediasprite.MaxSpriteAtlasMaxSize, false
		atlas, err := mediasprite.PackSpriteAtlas(inputs, ao)
		if err != nil {
			return err
		}
		frames := map[string]mediasprite.SpriteRect{}
		for _, e := range atlas.Entries {
			frames[e.Name] = e.Frame
		}

		if err := os.MkdirAll(filepath.Join(out, "shards"), 0o755); err != nil {
			return err
		}
		sheet := SpriteshatterSheet{
			Version: 1, Source: filepath.Base(in), Image: "atlas.png", Width: atlas.Width, Height: atlas.Height,
			SourceW: res.Width, SourceH: res.Height, Seeding: res.Seeding, Seed: opts.Seed, Pieces: opts.Pieces, Origin: res.Origin,
			MinArea: opts.MinArea, Threshold: opts.Threshold, Tolerance: opts.Tolerance, Mass: opts.Mass,
			EmptyCells: res.EmptyCells, Merged: res.Merged, Seeds: res.Seeds, Shards: []SpriteshatterShard{},
		}
		if opts.Impact != nil {
			sheet.Impact = &[2]float64{opts.Impact[0], opts.Impact[1]}
			if !opts.Radial {
				sheet.ImpactBias = opts.ImpactBias
			}
		}
		var momentum float64
		if engine != "" {
			momentum = res.Momentum(speed)
			sheet.Speed, sheet.Momentum = speed, momentum
		}
		for _, s := range res.Shards {
			rel := "shards/" + s.Name + ".png"
			if err := mediaexr.WritePNG(filepath.Join(out, filepath.FromSlash(rel)), s.Image); err != nil {
				return err
			}
			sh := SpriteshatterShard{Shard: s, Image: rel, Frame: frames[s.Name]}
			if engine != "" && len(s.Pieces) > 0 {
				v := s.Velocity(momentum)
				sh.Velocity = &v
			}
			sheet.Shards = append(sheet.Shards, sh)
		}
		atlasPath, meta := filepath.Join(out, "atlas.png"), filepath.Join(out, "shatter.json")
		if err := mediaexr.WritePNG(atlasPath, atlas.Image); err != nil {
			return err
		}
		data, err := json.MarshalIndent(sheet, "", "  ")
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(meta, append(data, '\n')); err != nil {
			return err
		}
		var engineFiles []string
		if engine == spriteshatter.EngineNSGo {
			ps, err := res.NSGoSheet(frames, atlas.Width, atlas.Height)
			if err != nil {
				return err
			}
			atlasFile, sceneFile := filepath.Join(out, "shatter.nsgo.json"), filepath.Join(out, "shatter.scene.yaml")
			data, err := spritephysics.EncodeNSGoAtlas(ps, "atlas.png")
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(atlasFile, data); err != nil {
				return err
			}
			// NSGo Game's project resolver names an atlas by its file's base name without .json.
			data, err = res.EncodeNSGoScene(ps, strings.TrimSuffix(filepath.Base(in), filepath.Ext(in)), "shatter.nsgo", momentum)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneFile, data); err != nil {
				return err
			}
			engineFiles = []string{atlasFile, sceneFile}
		}
		if preview != "" {
			if err := os.MkdirAll(filepath.Dir(preview), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(preview, res.Preview(spriteshatter.DefaultSpread, 0)); err != nil {
				return err
			}
		}
		doc := spriteshatterResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "spriteshatter", Diagnostics: []diag.Diagnostic{}},
			Input:  in, Output: out, Atlas: atlasPath, Meta: meta, Preview: preview, Engine: engineFiles, Sheet: sheet,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "%d shard(s) of %s (%s, %d empty cell(s) dropped, %d merged) -> %s\n", len(res.Shards), in, res.Seeding, res.EmptyCells, res.Merged, out)
			fmt.Fprintf(w, "atlas %dx%d -> %s, shards -> %s\n", atlas.Width, atlas.Height, atlasPath, meta)
			if len(engineFiles) > 0 {
				fmt.Fprintf(w, "nsgo -> %s\n", strings.Join(engineFiles, ", "))
			}
			if preview != "" {
				fmt.Fprintf(w, "preview -> %s\n", preview)
			}
		})
	}
}
