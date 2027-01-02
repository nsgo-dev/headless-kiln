package clitests15

import (
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// mapStyles picks, for each generator that writes an image with its default style, a style that writes a set of maps instead.
var mapStyles = map[string][]string{
	"asphalt":      {"-style", "zebra"},
	"bamboo":       {"-style", "woven-mat"},
	"bark":         {"-species", "ponderosa"},
	"carpet":       {"-pattern", "medallion"},
	"ceramic":      {"-style", "crazed-subway"},
	"circuitry":    {"-style", "server"},
	"cobblestone":  {"-style", "rain"},
	"concrete":     {"-mode", "aged-formwork"},
	"cork":         {"-style", "bulletin"},
	"corrugated":   {"-style", "barn"},
	"denim":        {"-style", "indigo"},
	"dirt":         {"-style", "steppe"},
	"glass":        {"-mode", "glassblock"},
	"gravel":       {"-style", "pea"},
	"houndstooth":  {"-style", "wool-suiting"},
	"ice":          {"-style", "crevasse"},
	"knit":         {"-style", "aran-cable"},
	"knurl":        {"-pattern", "machined-diamond"},
	"lava":         {"-style", "magma"},
	"leather":      {"-style", "stitched-saddle"},
	"marble":       {"-pattern", "carrara"},
	"mud":          {"-mode", "wheel-ruts"},
	"paper":        {"-mode", "shoji-washi"},
	"parquet":      {"-pattern", "walnut-chevron"},
	"plaster":      {"-mode", "exposed-brick"},
	"roof":         {"-mode", "mossy-slate"},
	"sand":         {"-mode", "sahara"},
	"sandstone":    {"-style", "ashlar"},
	"scale":        {"-style", "gilded-dragon"},
	"shader":       {"-type", "pack"},
	"shingle":      {"-style", "weathered"},
	"sky":          {"-layout", "cubemap", "-face-size", "16"},
	"slate":        {"-style", "ashlar"},
	"snow":         {"-mode", "tire-tracks"},
	"stainedglass": {"-pattern", "tiffany"},
	"stucco":       {"-style", "lime-stucco"},
	"tartan":       {"-style", "highland-wool"},
	"terrazzo":     {"-style", "modern-tile"},
	"velvet":       {"-style", "royal"},
	"wallpaper":    {"-pattern", "victorian"},
	"wood":         {"-pattern", "timber"},
}

// imageArgs are the flags a generator of one image cannot do without.
var imageArgs = map[string][]string{"lettering": {"-text", "A"}}

// TestTextureGeneratorsNameTheirOutputAlike runs every texture generator with -o d/, -o d and -o x.png: a set of maps is the folder d of albedo.png, normal.png and so on, or x.png with x_normal.png and so on beside it, and a single image needs the .png.
func TestTextureGeneratorsNameTheirOutputAlike(t *testing.T) {
	for i := range cligen.Catalog {
		g := &cligen.Catalog[i]
		if g.Family != cligen.Tex {
			continue
		}
		t.Run(g.Kind, func(t *testing.T) {
			switch g.Command.Out {
			case clikit.OutImage:
				checkImageOut(t, g.Kind, imageArgs[g.Kind])
			case clikit.OutMaps:
				checkMapsOut(t, g.Kind, nil)
			case clikit.OutFolder:
				checkFolderOut(t, g.Kind, nil)
			case clikit.OutByStyle:
				if g.Kind == "carbonfiber" {
					checkMapsOut(t, g.Kind, nil)
					checkImageOut(t, g.Kind, []string{"-style", "silver-twill"})
					return
				}
				style, ok := mapStyles[g.Kind]
				if !ok {
					t.Fatal("list a style of each kind in mapStyles")
				}
				if g.Kind == "shader" {
					checkImageOut(t, g.Kind, []string{"-type", "matcap"})
					checkFolderOut(t, g.Kind, style)
					return
				}
				checkImageOut(t, g.Kind, nil)
				if g.Kind == "sky" {
					checkFolderOut(t, g.Kind, style)
					return
				}
				checkMapsOut(t, g.Kind, style)
			}
		})
	}
}

// TestPerforatedMetalWritesOverItsAlbedo runs the generator twice with one -o: the .png of the first run is the albedo to replace, not a file in the place of the folder.
func TestPerforatedMetalWritesOverItsAlbedo(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "x.png")
	for range 2 {
		if code, _, stderr := clitest1.RunCapture(t, "gen", "tex", "perforatedmetal", "-size", "64", "-o", out); code != clicore.ExitOK {
			t.Fatalf("exit %d\n%s", code, stderr)
		}
	}
	file := filepath.Join(dir, "file")
	clitest1.WriteTestFile(t, file, "")
	if code, _, _ := clitest1.RunCapture(t, "gen", "tex", "perforatedmetal", "-size", "64", "-o", file); code != clicore.ExitUsage {
		t.Errorf("-o an existing file: exit %d, want %d", code, clicore.ExitUsage)
	}
}

func checkImageOut(t *testing.T, kind string, args []string) {
	t.Helper()
	for _, out := range []string{"d", "d/", "x.jpg"} {
		if kind == "water" && out == "x.jpg" {
			continue // a -wave-normal map may be a JPEG.
		}
		run := textureRun(t, kind, args, out)
		if run.code != clicore.ExitUsage || !strings.Contains(run.stderr, "must end with .png") || len(run.files) > 0 {
			t.Errorf("-o %s: exit %d, wrote %v, %s", out, run.code, run.files, run.stderr)
		}
	}
	run := textureRun(t, kind, args, "new/x.png")
	if run.code != clicore.ExitOK || !slices.Contains(run.files, "new/x.png") {
		t.Errorf("-o new/x.png: exit %d, wrote %v, %s", run.code, run.files, run.stderr)
	}
	if len(run.files) > 1 && kind != "haircard" {
		t.Errorf("-o new/x.png wrote %v; a generator of a set of maps sets clikit.OutMaps", run.files)
	}
}

func checkFolderOut(t *testing.T, kind string, args []string) {
	t.Helper()
	if run := textureRun(t, kind, args, "x.png"); run.code != clicore.ExitUsage || len(run.files) > 0 {
		t.Errorf("-o x.png: exit %d, wrote %v", run.code, run.files)
	}
	run := textureRun(t, kind, args, "new/d")
	if run.code != clicore.ExitOK || len(run.files) < 2 || slices.ContainsFunc(run.files, func(f string) bool { return !strings.HasPrefix(f, "new/d/") }) {
		t.Errorf("-o new/d: exit %d, wrote %v, %s", run.code, run.files, run.stderr)
	}
}

func checkMapsOut(t *testing.T, kind string, args []string) {
	t.Helper()
	folder := textureRun(t, kind, args, "new/d")
	if folder.code != clicore.ExitOK || !slices.Contains(folder.files, "new/d/albedo.png") || !slices.Contains(folder.files, "new/d/normal.png") {
		t.Fatalf("-o new/d: exit %d, wrote %v, %s", folder.code, folder.files, folder.stderr)
	}
	var beside []string
	for _, f := range folder.files {
		name := strings.TrimPrefix(f, "new/d/")
		if name == f || strings.ContainsAny(name, "_/") {
			t.Errorf("-o new/d wrote %s", f)
		}
		beside = append(beside, strings.Replace("new/x_"+name, "_albedo.png", ".png", 1))
	}
	slices.Sort(beside)
	if run := textureRun(t, kind, args, "new/d/"); run.code != clicore.ExitOK || !slices.Equal(run.files, folder.files) {
		t.Errorf("-o new/d/: exit %d, wrote %v, want %v, %s", run.code, run.files, folder.files, run.stderr)
	}
	if run := textureRun(t, kind, args, "new/x.png"); run.code != clicore.ExitOK || !slices.Equal(run.files, beside) {
		t.Errorf("-o new/x.png: exit %d, wrote %v, want %v, %s", run.code, run.files, beside, run.stderr)
	}
	if run := textureRun(t, kind, args, "x.jpg"); run.code != clicore.ExitUsage || len(run.files) > 0 {
		t.Errorf("-o x.jpg: exit %d, wrote %v", run.code, run.files)
	}
}

type textureResult struct {
	code   int
	files  []string // the files written, with forward slashes, sorted
	stderr string
}

// textureRun runs a texture generator at the smallest size it takes with -o out in a new folder.
func textureRun(t *testing.T, kind string, args []string, out string) textureResult {
	t.Helper()
	dir := t.TempDir()
	base := append([]string{"gen", "tex", kind, "-o", dir + string(filepath.Separator) + filepath.FromSlash(out)}, args...)
	var run textureResult
	for _, size := range textureSizes(kind) {
		run.code, _, run.stderr = clitest1.RunCapture(t, append(slices.Clone(base), size...)...)
		if run.code != clicore.ExitUsage || strings.Contains(run.stderr, `-o "`) {
			break
		}
	}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if filepath.Ext(p) == ".png" {
				t.Errorf("-o %s made the folder %s", out, filepath.Base(p))
			}
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		run.files = append(run.files, filepath.ToSlash(rel))
		return err
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	slices.Sort(run.files)
	return run
}

// textureSizes are the size flags to try on a generator, smallest first, and none last.
func textureSizes(kind string) [][]string {
	var tries [][]string
	g := cligen.Lookup(cligen.Tex, kind)
	set := flag.NewFlagSet(kind, flag.ContinueOnError)
	g.Command.Define(&cliassemble2.App{}, set)
	for _, n := range []string{"64", "128", "256"} {
		switch {
		case set.Lookup("size") != nil:
			tries = append(tries, []string{"-size", n})
		case set.Lookup("width") != nil && set.Lookup("height") != nil:
			tries = append(tries, []string{"-width", n, "-height", n})
		case set.Lookup("face-size") != nil:
			tries = append(tries, []string{"-face-size", n})
		case set.Lookup("frame-size") != nil:
			tries = append(tries, []string{"-frame-size", n})
		case set.Lookup("resolution") != nil:
			tries = append(tries, []string{"-resolution", "32", "-frequency", "4", "-octaves", "2"})
		}
	}
	return append(tries, nil)
}
