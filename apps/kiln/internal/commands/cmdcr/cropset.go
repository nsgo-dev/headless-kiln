package cmdcr

import (
	"flag"
	"fmt"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/cropart"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Output file names in the -o directory.
const (
	FileImage = "cropset.png"
	FileAtlas = "cropset.json"
	FileData  = "crops.json"
	FileGo    = "crops.go"
	FileCrops = "cropset.crops.yaml"
)

// CropsetCommand draws a farming game's crop growth stages and soil tiles with their NSGo Game farming.CropKind data.
var CropsetCommand = &clikit.Command{
	Name:    "cropset",
	Args:    "",
	Summary: "Draw a farming game's crop art as Stardew Valley-style crop sheets do: each crop's growth stages from seed and sprout through growing to ripe with its produce showing, a browned, drooping withered frame, and tilled, watered and untilled soil tiles, as pixel art or flat shapes in a 3/4 view, packed into a TexturePacker atlas sprite.LoadAtlas reads with frames <crop>_<stage> and soil_<state>; with the crops as an NSGo Game crops document, as farming.CropKind values in a JSON data file and a Go file, one stage a frame up to ripe",
	Define:  cropsetDefine,
}

// CropsetResult is cropset's -json document.
type CropsetResult struct {
	clikit.Result
	Style     string         `json:"style,omitempty"`
	Size      int            `json:"size,omitempty"`
	Scale     int            `json:"scale,omitempty"`
	Image     string         `json:"image,omitempty"`
	Atlas     string         `json:"atlas,omitempty"`
	Data      string         `json:"data,omitempty"`
	Go        string         `json:"go,omitempty"`
	CropsYAML string         `json:"cropsYaml,omitempty"`
	Width     int            `json:"width,omitempty"`
	Height    int            `json:"height,omitempty"`
	Frames    []string       `json:"frames"`
	Crops     []cropart.Kind `json:"crops"`
}

func cropsetDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out, crops, style, pkg           string
		growing, size, scale, days, cols int
		seed                             uint64
		asJSON                           bool
	)
	fs.StringVar(&out, "o", "cropset", "`dir` to write the sheet "+FileImage+", its TexturePacker atlas "+FileAtlas+", the NSGo Game crops document "+FileCrops+", the crop data "+FileData+" and the Go file "+FileGo+" to")
	fs.StringVar(&crops, "crops", strings.Join(cropart.CropIDs(), ","), "comma-separated built-in `crops` to draw, in order")
	fs.IntVar(&growing, "growing", 2, fmt.Sprintf("growing `stages` between sprout and ripe, 1 to %d; each crop has this plus three farming stages (seed, sprout, ripe)", cropart.MaxGrowing))
	fs.StringVar(&style, "style", string(cropart.StylePixel), "drawing `style`: pixel (hard-edged, banded shading, dark outline, enlarged by -scale without smoothing) or flat (antialiased, smooth shading)")
	fs.IntVar(&size, "size", 32, fmt.Sprintf("frame side in art `pixels`, a multiple of 4 from %d to %d", cropart.MinSize, cropart.MaxSize))
	fs.IntVar(&scale, "scale", 1, fmt.Sprintf("`times` each art pixel is enlarged, 1 to %d", cropart.MaxScale))
	fs.IntVar(&days, "days", 0, "watered `days` a stage takes, farming.CropKind.DaysPerStage, for every crop (default each crop's own)")
	fs.IntVar(&cols, "cols", 0, "frames a `row` of the sheet (default one crop a row)")
	fs.StringVar(&pkg, "package", "crops", "Go `package` name of "+FileGo)
	fs.Uint64Var(&seed, "seed", 1, "random `seed` of the leaves' jitter and the soil's speckles; the same flags and seed write the same bytes")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("cropset takes no arguments; name the crops with -crops")
		}
		if !token.IsIdentifier(pkg) || token.IsKeyword(pkg) {
			return clikit.Usagef("-package must be a Go package name, got %q", pkg)
		}
		if cols < 0 {
			return clikit.Usagef("-cols must be 0 or more, got %d", cols)
		}
		var ids []string
		for id := range strings.SplitSeq(crops, ",") {
			if id = strings.TrimSpace(id); id != "" {
				ids = append(ids, id)
			}
		}
		o := cropart.Options{Crops: ids, Growing: growing, Size: size, Scale: scale, Style: cropart.Style(style), Days: days, Seed: seed}
		if err := o.Validate(); err != nil {
			return clikit.Usagef("%v", err)
		}
		set, err := cropart.Build(o)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		for _, k := range set.Kinds {
			if err := k.CropKind().Validate(); err != nil {
				return fmt.Errorf("crop %s: %w", k.ID, err)
			}
		}
		sheet, meta, err := set.Sheet(FileImage, cols)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		data, err := set.DataFile(FileAtlas, FileImage)
		if err != nil {
			return err
		}
		book, err := set.CropsFile()
		if err != nil {
			return err
		}
		src, err := set.GoFile(pkg)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		doc := CropsetResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "cropset", Diagnostics: []diag.Diagnostic{}},
			Style:  style, Size: size, Scale: scale, Width: sheet.Rect.Dx(), Height: sheet.Rect.Dy(), Crops: set.Kinds,
			Image: filepath.Join(out, FileImage), Atlas: filepath.Join(out, FileAtlas), Data: filepath.Join(out, FileData), Go: filepath.Join(out, FileGo), CropsYAML: filepath.Join(out, FileCrops),
		}
		if err := mediaexr.WritePNG(doc.Image, sheet); err != nil {
			return err
		}
		for _, f := range []struct {
			path string
			data []byte
		}{{doc.Atlas, meta}, {doc.CropsYAML, book}, {doc.Data, data}, {doc.Go, src}} {
			if err := mediaexr.WriteFile(f.path, f.data); err != nil {
				return err
			}
		}
		for _, f := range set.Frames {
			doc.Frames = append(doc.Frames, f.Name)
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) { cropsetText(w, &doc) })
	}
}

func cropsetText(w io.Writer, doc *CropsetResult) {
	var cs []string
	for _, k := range doc.Crops {
		cs = append(cs, fmt.Sprintf("%s %d stages x %d days", k.ID, k.Stages, k.DaysPerStage))
	}
	fmt.Fprintf(w, "%d crops (%s), %s style, %d pixels x%d: %d frames -> %s, %s, %s, %s, %s\n", len(doc.Crops), strings.Join(cs, ", "), doc.Style, doc.Size, doc.Scale, len(doc.Frames), doc.Image, doc.Atlas, doc.CropsYAML, doc.Data, doc.Go)
}
