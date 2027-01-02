package clitests14

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// unknownValue is a value no flag with a fixed set of values takes.
const unknownValue = "zzbogus"

// textFlags returns the flags of c whose values are text rather than numbers or on and off, but for its outputs.
func textFlags(c *cliassemble2.Command) []*flag.Flag {
	fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
	var flags []*flag.Flag
	fs.VisitAll(func(f *flag.Flag) {
		if g, ok := f.Value.(flag.Getter); ok {
			if _, text := g.Get().(string); !text {
				return
			}
		}
		if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() || f.Name == "o" || f.Name == "out-dir" {
			return
		}
		flags = append(flags, f)
	})
	return flags
}

var (
	outputExt    = regexp.MustCompile(`-o "[^"]*" must end (?:with|in) (\.[a-z0-9.]*[a-z0-9])|-o must end in (\.[a-z0-9.]*[a-z0-9])`)
	outputFolder = regexp.MustCompile(`-o "[^"]*" must be a folder`)
)

// refusal runs kiln with args, an -o in dir whose extension follows what the command says it writes, and f set to value. It returns the exit code and the error, without the usage after it.
func refusal(t *testing.T, dir string, c *cliassemble2.Command, args []string, f *flag.Flag, value string) (int, string) {
	t.Helper()
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
	ext := ".glb"
	for try := 0; ; try++ {
		run := append(strings.Fields(c.Name), args...)
		switch {
		case fs.Lookup("o") != nil && c.Name != "matlib" && !slices.Contains(args, "import-settings"):
			run = append(run, "-o", filepath.Join(dir, "w"+ext))
		case fs.Lookup("out-dir") != nil:
			run = append(run, "-out-dir", filepath.Join(dir, "w"))
		}
		code, _, stderr := clitest1.RunCapture(t, append(run, "-"+f.Name, value)...)
		msg, _, _ := strings.Cut(stderr, "\nusage: ")
		if m := outputExt.FindStringSubmatch(msg); m != nil && try < 2 {
			ext = m[1] + m[2]
			continue
		}
		if outputFolder.MatchString(msg) && try < 2 {
			ext = ""
			continue
		}
		return code, msg
	}
}

// refused reports whether code and msg, as refusal returns them, refuse value for f as a wrong call.
func refused(code int, msg string, f *flag.Flag, value string) bool {
	return code == clicore.ExitUsage && (strings.Contains(msg, value) || strings.Contains(msg, "-"+f.Name))
}

// generatorArgs are the flags a generator needs before it looks at any other.
var generatorArgs = map[string][]string{
	"gen mesh text3d":   {"-text", "A"},
	"gen mesh vfx":      {"-type", "slash-arc"},
	"gen mesh weather":  {"-type", "rain-sheets"},
	"gen tex lettering": {"-text", "A"},
}

// generatorText are the text flags of the generators that take any value.
var generatorText = []string{
	"gen kit floorplan -graph", "gen mesh billboard -material", "gen mesh grid -material", "gen mesh sign -text", "gen mesh text3d -text", "gen tex cookie -prefix", "gen tex lettering -text",
}

// fileValue are the placeholders of flags that name a file or folder, whose error exits 1 when it is the file that fails.
var fileValue = []string{"file", "folder", "directory", "dir", "path", "image", "png", ".png", ".glb", ".json", ".scene.yaml", "model", "scene"}

// mergedValues are the values a flag's usage adds for the generators merged into its own, the list after its last ", or ".
func mergedValues(usage string) []string {
	i := strings.LastIndex(usage, ", or ")
	if i < 0 {
		return nil
	}
	values := strings.Split(strings.ReplaceAll(usage[i+len(", or "):], " or ", ", "), ", ")
	if slices.ContainsFunc(values, func(v string) bool { return strings.ContainsAny(v, " ;:()") }) {
		return nil
	}
	return values
}

// TestGeneratorFlagsRefuseUnknownValues gives every text flag of every generator, such as -style, -type and -finish, a value it does not know: each is a wrong call, which exits 2, and the error names the flag or the value and, where it lists the values, those of merged generators too. TestGeneratorColorsRefuseMalformedValues covers the colors.
func TestGeneratorFlagsRefuseUnknownValues(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	checked := 0
	for _, g := range cligen.Catalog {
		c := g.Named()
		for _, f := range textFlags(c) {
			value, usage := flag.UnquoteUsage(f)
			text := strings.ToLower(f.Name + " " + value + " " + usage)
			if slices.Contains(fileValue, value) || strings.Contains(text, "#rrggbb") || strings.Contains(text, "color") && !strings.Contains(usage, ", ") || slices.Contains(generatorText, c.Name+" -"+f.Name) {
				continue
			}
			checked++
			code, msg := refusal(t, dir, c, generatorArgs[c.Name], f, unknownValue)
			if !refused(code, msg, f, unknownValue) {
				t.Errorf("kiln %s -%s %s: exit %d, want %d and an error that names it: %q", c.Name, f.Name, unknownValue, code, clicore.ExitUsage, msg)
			}
			if !strings.Contains(msg, "must be one of") {
				continue
			}
			for _, v := range mergedValues(usage) {
				if !strings.Contains(msg, v) {
					t.Errorf("kiln %s -%s %s: the error leaves out %s, which the usage lists: %q", c.Name, f.Name, unknownValue, v, msg)
				}
			}
		}
	}
	if checked < 1500 {
		t.Errorf("checked %d flags of the generators, want the 1500 or more they have", checked)
	}
}

// malformedColors are values that are no color: a word, a hex color with a digit missing and one with letters that are no hex digits.
var malformedColors = []string{unknownValue, "#12345", "#gggggg"}

// colorText matches the name, placeholder and usage of a flag that takes a color.
var colorText = regexp.MustCompile(`(?i)#rrggbb|#rgb|colou?r|tint|\bhex\b|palette`)

// styleAside is a note in parentheses in a list of styles, and styleList the list at the start of what remains.
var (
	styleAside = regexp.MustCompile(`\s*\([^()]*\)`)
	styleList  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(?:, [a-z0-9][a-z0-9-]*)*(?: or [a-z0-9][a-z0-9-]*)?`)
	styleOr    = regexp.MustCompile(`[,;] or `)
)

// mergedStyles returns the flag that picks what c makes, -style or -type, and the values its usage lists after an ", or " or "; or ": those of the generators merged into c, which read the flags on their own.
func mergedStyles(c *cliassemble2.Command) (pick string, styles []string) {
	for _, f := range textFlags(c) {
		if f.Name != "style" && f.Name != "type" {
			continue
		}
		for _, list := range styleOr.Split(styleAside.ReplaceAllString(f.Usage, ""), -1)[1:] {
			styles = append(styles, strings.Split(strings.ReplaceAll(styleList.FindString(list), " or ", ", "), ", ")...)
		}
		if len(styles) > 0 {
			return f.Name, slices.DeleteFunc(styles, func(s string) bool { return s == "" })
		}
	}
	return "", nil
}

// TestGeneratorColorsRefuseMalformedValues gives every flag of every generator that takes a color, such as -body-color and -tint, values that are no color, with the default style and with each style of a merged generator: each is a wrong call, which exits 2, and the error names the flag or the value.
func TestGeneratorColorsRefuseMalformedValues(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	checked, merged := 0, 0
	for _, g := range cligen.Catalog {
		c := g.Named()
		pick, styles := mergedStyles(c)
		for _, f := range textFlags(c) {
			value, usage := flag.UnquoteUsage(f)
			if slices.Contains(fileValue, value) || !colorText.MatchString(f.Name+" "+value+" "+usage) {
				continue
			}
			checked++
			for _, v := range malformedColors {
				if code, msg := refusal(t, dir, c, generatorArgs[c.Name], f, v); !refused(code, msg, f, v) {
					t.Errorf("kiln %s -%s %s: exit %d, want %d and an error that names it: %q", c.Name, f.Name, v, code, clicore.ExitUsage, msg)
				}
			}
			for _, style := range styles {
				if f.Name == pick {
					break
				}
				code, msg := refusal(t, dir, c, append(slices.Clone(generatorArgs[c.Name]), "-"+pick, style), f, malformedColors[1])
				switch {
				case refused(code, msg, f, malformedColors[1]):
					merged++
				case code != clicore.ExitUsage || !strings.Contains(msg, "-"+pick) && !strings.Contains(msg, strconv.Quote(style)): // else a word of the usage that is no style
					t.Errorf("kiln %s -%s %s -%s %s: exit %d, want %d and an error that names it: %q", c.Name, pick, style, f.Name, malformedColors[1], code, clicore.ExitUsage, msg)
				}
			}
		}
	}
	if checked < 1400 {
		t.Errorf("checked %d flags of the generators, want the 1400 or more they have", checked)
	}
	if merged < 2300 {
		t.Errorf("checked %d flags with the styles of merged generators, want the 2300 or more they have", merged)
	}
}

// fixedValue are the placeholders of tools' flags whose values are a fixed set the usage lists.
var fixedValue = []string{
	"algorithm", "alignment", "axis", "axes", "backend", "basis", "blend", "border", "brush", "category", "channel", "channels", "content", "convention", "curve", "direction", "elements", "encoding", "engine", "engines", "falloff", "field", "filter", "format", "formats",
	"interpolation", "kind", "kinds", "layout", "look", "mapping", "method", "mode", "operation", "order", "orientation", "pack", "paper", "platform", "preset", "profile", "rank", "scheme", "severity", "shape", "side", "space", "style", "styles", "theme", "type", "unit", "units",
}

// valueList matches two words of a list in a flag's usage, such as "hull, box".
var valueList = regexp.MustCompile(`[A-Za-z0-9][\w-]*(?: \([^()]*\))?(?:, or |, | or |\|)[A-Za-z0-9][\w-]*`)

// openTools are the flags with one of those placeholders and a list in their usage that take other values too.
var openTools = map[string]string{
	"fcurve -key":        "a keyed curve, with -engine only",
	"normaledit -vgroup": "a vertex group by name",
}

// skippedTools are the commands without a run to check: they start a server or call a service.
var skippedTools = []string{"character", "gen", "mcp", "preview", "tripo", "assets"}

// toolArgs are the arguments a tool needs before it looks at the flag under test, an alternative for each of its operations; {x} is the fixture x. A tool not listed takes a model or an image, as its usage line says.
var toolArgs = map[string][]string{
	"abilityicons":   {"{abilityicons.yaml}"},
	"animbreakdown":  {"-t 0.5 {walk.glb}"},
	"animconcat":     {"-clips walk,walk {walk.glb}"},
	"animpropagate":  {"-t 0.5 {walk.glb}"},
	"animshift":      {"-tx 1 {walk.glb}"},
	"animsplit":      {"-ranges 0:10 {walk.glb}"},
	"aseprite":       {"import {sprite.aseprite}"},
	"assetgraph":     {"."},
	"audiobake":      {"-sound {coin.wav} -target Hips/translation.y {walk.glb}"},
	"audiopack":      {"{coin.wav}"},
	"babble":         {"-text hello"},
	"bake":           {"{crate.scene.yaml}"},
	"bakemaps":       {"{crate.glb}"},
	"bbone":          {"-joints Spine {walk.glb}"},
	"boids":          {"-agent {crate.glb}"},
	"budgetfit":      {"-profile mobile {crate.glb}"},
	"buildmod":       {"-attr alpha {crate.glb}"},
	"bullets":        {"-style spiral"},
	"cad":            {"{part.cad.yaml}"},
	"cardface":       {"{cards.yaml}"},
	"clip":           {"import-settings {walk.glb}", "layer -clip walk -overlay walk {walk.glb}"},
	"clothmask":      {"-anchor-joints Hips {rig.glb}"},
	"clothproxy":     {"-anchor-joints Hips {rig.glb}"},
	"clothseparate":  {"-object crate {crate.scene.yaml}"},
	"collision":      {"-mode hull {crate.glb}"},
	"colorcycle":     {"-range 1:4 {image.png}"},
	"curve":          {"-points 0,0,0;1,0,0"},
	"decalstamp":     {"-preset crack {crate.glb}"},
	"dismember":      {"-cuts auto {walk.glb}"},
	"dynpaint":       {"-canvas {crate.glb} -path 0,0,0;1,0,0"},
	"edgemark":       {"-crease 1 {crate.glb}"},
	"enginenames":    {"-engine unreal {walk.glb}"},
	"fcurve":         {"-mod stepped:step=2 {walk.glb}"},
	"footprint":      {"{crate.glb}"},
	"grip":           {"-preset fist {rig.glb}"},
	"gsplat":         {"{crate.ply}"},
	"heatmap":        {"-events {events.csv} {crate.glb}"},
	"hidemask":       {"-outfit {crate.glb} {walk.glb}"},
	"hook":           {"-hook crate {crate.glb}"},
	"ibl":            {"-sky-preset noon"},
	"interiormap":    {"-facade {crate.glb}"},
	"jumpcheck":      {"{level.tmx}"},
	"knife":          {"-outline 0,0;1,0;1,1 {crate.glb}"},
	"laplacian":      {"-handle group:a -anchor group:b {crate.glb}"},
	"lattice":        {"-preset taper -axis y {crate.glb}"},
	"lineup":         {"{crate.glb} {rig.glb}"},
	"lip":            {"-text hello {walk.glb}"},
	"localize":       {"{sign.localize.yaml}"},
	"matlib":         {"-list"},
	"matops":         {"merge {crate.glb}"},
	"matswap":        {"-color #ff0000 {crate.glb}"},
	"meshcache":      {"apply -cache {cache.pc2} {crate.glb}"},
	"meshdeform":     {"-cage {crate.glb} -deformed {crate.glb} {crate.glb}"},
	"meshsculpt":     {"-stroke 0,0,0 {crate.glb}"},
	"mood":           {"-preset forest {crate.scene.yaml}"},
	"movelist":       {"{moves.movelist.yaml}"},
	"multires":       {"-target {crate.glb} {crate.glb}"},
	"osm":            {"{block.osm}"},
	"palettecheck":   {"-colors #ff0000,#00ff00"},
	"particlebake":   {"{sparks.json}"},
	"parts":          {"filter -keep * {crate.glb}"},
	"pathplace":      {"-points 0,0,0;5,0,0 {crate.glb}"},
	"plan":           {"-check ."},
	"pose":           {"save {walk.glb}"},
	"project":        {"-view front={image.png} {crate.glb}"},
	"reference":      {"-height 1.8 {image.png}"},
	"retarget":       {"-from {walk.glb} -to {rig.glb}"},
	"road":           {"-points 0,0;5,0"},
	"roadnet":        {"-points 0,0;20,0"},
	"rumble":         {"{coin.wav}"},
	"sculpt":         {"{head.sculpt.yaml}"},
	"sfx":            {"coin"},
	"shape":          {"transfer {crate.glb}", "check {crate.glb}", "compress {crate.glb}"},
	"skinmesh":       {"-edges 0,0,0:0.1->0,1,0:0.1"},
	"spawnwaves":     {"{td.tmx}"},
	"splat":          {"-heightmap {image.png}"},
	"splineik":       {"-chain Head -points 0,0,0;0,1,0 {walk.glb}"},
	"storyboard":     {"-anim {cut.cutscene.yaml} {crate.scene.yaml}"},
	"strokes":        {"-preset slash"},
	"surfacetype":    {"-auto {crate.glb}"},
	"tex9slice":      {"-width 99 -height 99 {image.png}"},
	"texgradientmap": {"-preset fire {image.png}"},
	"texlevels":      {"-auto {image.png}"},
	"texmotionvec":   {"-grid 4x4 {image.png}"},
	"texpack":        {"-r {image.png}"},
	"texrotate":      {"-angle 10 {image.png}"},
	"texspritelight": {"-preview lit.png {image.png}"},
	"tilemap":        {"-tileset {image.png}"},
	"tilemap3d":      {"{meadow.ldtk}"},
	"tileset":        {"{kit}"},
	"transfer":       {"-from {crate.glb} {crate.glb}"},
	"ugc":            {"-platform roblox {crate.glb}", "-platform vrchat {crate.glb}"},
	"uv":             {"-project box {crate.glb}"},
	"vcolor":         {"-r ao {crate.glb}"},
	"vectorfield":    {"-curl 1"},
	"vehiclerig":     {"-convention unreal {crate.glb}"},
	"vrm":            {"-author x {walk.glb}"},
	"vweight":        {"mix -vgroup joint:Hips -vgroup-b joint:Spine {walk.glb}", "proximity -vgroup joint:Hips -target Head -mode geometry {walk.glb}", "edit -vgroup joint:Hips {walk.glb}"},
	"warp":           {"-from crate -to crate {crate.glb}"},
	"warpwin":        {"-window a:0:0.1 {walk.glb}"},
	"wfc":            {"-kit {modular} -size 4x1x4"},
}

// defaultToolArgs are the arguments of a tool toolArgs does not list, by its usage line.
func defaultToolArgs(c *cliassemble2.Command) []string {
	models := []string{"{walk.glb}", "{crate.glb}", "{crate.scene.yaml}"}
	image := strings.Contains(c.Args, "image") || strings.Contains(c.Args, ".png")
	two := strings.Contains(c.Args, "> <")
	switch {
	case c.Args == "":
		return []string{""}
	case image && !strings.Contains(c.Args, ".glb"):
		models = []string{"{image.png}"}
	}
	if two {
		for i, m := range models {
			models[i] = m + " " + m
		}
	}
	return models
}

// writeToolFixtures writes the files toolArgs name to dir and returns the path of each by its name.
func writeToolFixtures(t *testing.T, dir string) func(args string) []string {
	t.Helper()
	at := func(name string) string { return filepath.Join(dir, name) }
	run := func(args ...string) {
		t.Helper()
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d: %s", strings.Join(args, " "), code, stderr)
		}
	}
	for _, f := range []struct{ name, from string }{
		{"level.tmx", "game2d/jumpcheck/testdata/level.tmx"}, {"td.tmx", "level/spawnwaves/testdata/td.tmx"}, {"meadow.ldtk", "level/tilemap3d/testdata/meadow.ldtk"}, {"block.osm", "level/osmcity/testdata/block.osm"},
		{"sprite.aseprite", "formats/aseprite/testdata/rgba.aseprite"}, {"cache.pc2", "formats/blendgen/testdata/cache.pc2"},
		{"head.sculpt.yaml", "../examples/pelican/models/head.sculpt.yaml"}, {"part.cad.yaml", "../examples/modelview/assets/dial.cad.yaml"},
	} {
		data, err := os.ReadFile(filepath.Join("..", filepath.FromSlash(f.from)))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at(f.name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{
		"abilityicons.yaml":   "abilities:\n  - {id: fireball, element: fire, glyph: flame}\n",
		"cards.yaml":          "version: 1\ncards: []\n",
		"cut.cutscene.yaml":   "version: 1\nduration: 1\ntracks: []\n",
		"events.csv":          "x,y,z,type\n0,0,0,death\n1,0,1,kill\n",
		"moves.movelist.yaml": "version: 1\nname: Fighter\nbuttons:\n  - {label: P, action: punch}\nmoves:\n  - {name: Jab, input: 5P}\n",
		"shop.csv":            "key,en\na,Hi\n",
		"sign.localize.yaml":  "version: 1\nstrings: [shop.csv]\ntexture:\n  width: 256\n  height: 128\n  boxes:\n    - {key: a, rect: [16, 12, 224, 64], size: [12, 40]}\n",
	} {
		if err := os.WriteFile(at(name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("gen", "mesh", "crate", "-o", at("crate.glb"))
	run("gen", "mesh", "mannequin", "-o", at("man.glb"))
	run("rig", at("man.glb"), "-o", at("rig.glb"))
	run("clip", "walk", at("rig.glb"), "-o", at("walk.glb"))
	run("import", at("crate.glb"), "-o", at("crate.scene.yaml"))
	run("export", at("crate.glb"), "-o", at("crate.ply"))
	run("gen", "tex", "dirt", "-size", "64", "-o", at("image.png"))
	run("sfx", "coin", "-o", dir)
	run("emitter", "-o", at("sparks.json"))
	run("modular", "-o", at("modular"))
	if err := os.Mkdir(at("kit"), 0o755); err != nil {
		t.Fatal(err)
	}
	crate, err := os.ReadFile(at("crate.glb"))
	if err != nil {
		t.Fatal(err)
	}
	for _, piece := range []string{"center", "edge", "outer", "inner"} {
		if err := os.WriteFile(filepath.Join(at("kit"), piece+".glb"), crate, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	names := regexp.MustCompile(`\{([^}]+)\}`)
	return func(args string) []string {
		fields := strings.Fields(args)
		for i, f := range fields {
			fields[i] = names.ReplaceAllStringFunc(f, func(m string) string { return at(strings.Trim(m, "{}")) })
		}
		return fields
	}
}

// TestToolFlagsRefuseUnknownValues gives every flag of a tool whose usage lists the values it takes, such as -mode, -preset and -format, a value it does not know: each is a wrong call, which exits 2, and the error names the flag or the value.
func TestToolFlagsRefuseUnknownValues(t *testing.T) {
	dir := t.TempDir()
	expand := writeToolFixtures(t, dir)
	t.Chdir(dir)
	checked := 0
	for _, c := range cliassetgraph.Commands {
		if slices.Contains(skippedTools, c.Name) {
			continue
		}
		runs := toolArgs[c.Name]
		if runs == nil {
			runs = defaultToolArgs(c)
		}
		for _, f := range textFlags(c) {
			value, usage := flag.UnquoteUsage(f)
			if name := c.Name + " -" + f.Name; !slices.Contains(fixedValue, value) || !valueList.MatchString(usage) || openTools[name] != "" {
				continue
			}
			checked++
			var tries []string
			ok := slices.ContainsFunc(runs, func(args string) bool {
				code, msg := refusal(t, dir, c, expand(args), f, unknownValue)
				tries = append(tries, fmt.Sprintf("%s: exit %d: %q", args, code, msg))
				return refused(code, msg, f, unknownValue)
			})
			if !ok {
				t.Errorf("kiln %s -%s %s: want exit %d and an error that names it, got\n\t%s", c.Name, f.Name, unknownValue, clicore.ExitUsage, strings.Join(tries, "\n\t"))
			}
		}
	}
	if checked < 600 {
		t.Errorf("checked %d flags of the tools, want the 600 or more they have", checked)
	}
}

// notColor are the tools' flags that take no color although their usage speaks of colors.
var notColor = map[string]string{
	"dissolve -vgroup":   "vertex groups by name",
	"hook -hook":         "a node and a vertex group by name",
	"kitbash -palette":   "a palette of the spec by name",
	"normaledit -vgroup": "a vertex group by name",
}

// colorOrName are the tools' flags that take a color or an image file or material, which a word names.
var colorOrName = []string{"appicon -bg", "crowd -lock-materials", "storeart -bg"}

// TestToolColorsRefuseMalformedValues gives every flag of a tool that takes a color, such as -tint and -bg-color, values that are no color: each is a wrong call, which exits 2, and the error names the flag or the value.
func TestToolColorsRefuseMalformedValues(t *testing.T) {
	dir := t.TempDir()
	expand := writeToolFixtures(t, dir)
	t.Chdir(dir)
	checked := 0
	for _, c := range cliassetgraph.Commands {
		if slices.Contains(skippedTools, c.Name) {
			continue
		}
		runs := toolArgs[c.Name]
		if runs == nil {
			runs = defaultToolArgs(c)
		}
		for _, f := range textFlags(c) {
			value, usage := flag.UnquoteUsage(f)
			name := c.Name + " -" + f.Name
			if slices.Contains(fileValue, value) || !colorText.MatchString(f.Name+" "+value+" "+usage) || notColor[name] != "" {
				continue
			}
			checked++
			for _, v := range malformedColors {
				if v == unknownValue && slices.Contains(colorOrName, name) {
					continue
				}
				var tries []string
				ok := slices.ContainsFunc(runs, func(args string) bool {
					code, msg := refusal(t, dir, c, expand(args), f, v)
					tries = append(tries, fmt.Sprintf("%s: exit %d: %q", args, code, msg))
					return refused(code, msg, f, v)
				})
				if !ok {
					t.Errorf("kiln %s %s: want exit %d and an error that names it, got\n\t%s", name, v, clicore.ExitUsage, strings.Join(tries, "\n\t"))
				}
			}
		}
	}
	if checked < 240 {
		t.Errorf("checked %d flags of the tools, want the 240 or more they have", checked)
	}
}

// TestBlankAndCapitalValues runs commands with a blank value, which a script passes for a setting it leaves out, and with one in capitals: both keep working, as the default and as the value.
func TestBlankAndCapitalValues(t *testing.T) {
	dir := t.TempDir()
	expand := writeToolFixtures(t, dir)
	t.Chdir(dir)
	for _, c := range []struct{ args, flag, value string }{
		{"clothmask -anchor-joints Hips {rig.glb} -o o.glb", "falloff", "SMOOTH"},
		{"clothproxy -anchor-joints Hips {rig.glb} -o o.glb", "falloff", "SMOOTH"},
		{"curve -points 0,0,0;1,0,0 -o o.glb", "profile", "RECT"},
		{"curve -points 0,0,0;1,0,0 -o o.glb", "spline", "BEZIER"},
		{"footprint -lattice hex {crate.glb} -o o.yaml", "hex", "FLAT"},
		{"gen mesh haircard -o o.glb", "style", "LONG"},
		{"gen mesh water -o o.glb", "preset", "CALM"},
		{"gen mesh water -flowmap-out o.png", "flow-mode", "RADIAL"},
		{"gen mesh waterbody -o o.glb", "type", "POND"},
		{"road -points 0,0;5,0 -o o.glb", "mode", "SLAB"},
		{"terrain -o o.glb", "vertex-colors", "BIOME"},
	} {
		for _, value := range []string{"", c.value} {
			if c.flag == "hex" && value == "" {
				continue // footprint never took a blank -hex
			}
			args := append(expand(c.args), "-"+c.flag+"="+value)
			if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
				t.Errorf("kiln %s: exit %d: %s", strings.Join(args, " "), code, stderr)
			}
		}
	}
}
