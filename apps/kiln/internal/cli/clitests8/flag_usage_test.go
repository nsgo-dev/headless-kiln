package clitests8

import (
	"flag"
	"fmt"
	"io"
	iofs "io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// TestFlagUsagePlaceholders holds every flag's usage text to what the flag package reads from it: the first backquoted word names the value, so a boolean flag, which takes none, quotes nothing, and any other flag quotes at most that one word, since every later backquote reaches kiln help and the reference as a literal one.
func TestFlagUsagePlaceholders(t *testing.T) {
	cmds := cliassetgraph.Commands[:len(cliassetgraph.Commands):len(cliassetgraph.Commands)]
	for _, g := range cligen.Catalog {
		cmds = append(cmds, g.Named())
	}
	for _, c := range cmds {
		fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		fs.VisitAll(func(f *flag.Flag) {
			n := strings.Count(f.Usage, "`")
			if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
				if n != 0 {
					t.Errorf("kiln %s -%s is a boolean flag, so its usage quotes no placeholder: %q", c.Name, f.Name, f.Usage)
				}
				return
			}
			if n != 0 && n != 2 {
				t.Errorf("kiln %s -%s quotes %d backquotes in its usage, want one quoted placeholder at most: %q", c.Name, f.Name, n, f.Usage)
			}
		})
	}
}

// TestDefaultsPrintedOnce holds every flag's help to one print of its default: what kiln help adds at the end of a flag's usage, such as (default 12), stands nowhere before it, and a -1, 0x0 or 0s that only marks a flag not given is not shown beside the default the usage states.
func TestDefaultsPrintedOnce(t *testing.T) {
	cmds := cliassetgraph.Commands[:len(cliassetgraph.Commands):len(cliassetgraph.Commands)]
	for _, g := range cligen.Catalog {
		cmds = append(cmds, g.Named())
	}
	for _, c := range cmds {
		var help strings.Builder
		fs := cliassemble2.NewFlagSet(c, &help)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		fs.Usage()
		fs.VisitAll(func(f *flag.Flag) {
			_, usage := flag.UnquoteUsage(f)
			usage = strings.ReplaceAll(usage, "\n", "\n    \t")
			at := regexp.MustCompile(`\n  -` + regexp.QuoteMeta(f.Name) + `[ \t\n]`).FindStringIndex(help.String())
			if at == nil {
				t.Errorf("kiln help %s shows no -%s", c.Name, f.Name)
				return
			}
			_, printed, found := strings.Cut(help.String()[at[1]-1:], usage)
			if !found {
				t.Errorf("kiln help %s shows no -%s with its usage", c.Name, f.Name)
				return
			}
			printed, _, _ = strings.Cut(printed, "\n")
			if printed == "" {
				return
			}
			def := strings.Trim(strings.TrimSuffix(strings.TrimPrefix(printed, " (default "), ")"), `"`)
			if regexp.MustCompile(`defaults?( to)? ` + regexp.QuoteMeta(def) + `($|[ ,;)])`).MatchString(usage) {
				t.Errorf("kiln help %s: -%s prints the default its usage states, %s: %s", c.Name, f.Name, printed, usage)
			}
			if (def == "-1" || def == "0x0" || def == "0s") && strings.Contains(usage, "(default ") {
				t.Errorf("kiln help %s: -%s prints the marker %s beside the default its usage states: %s", c.Name, f.Name, def, usage)
			}
		})
	}
	for _, c := range []struct{ command, flag, usage string }{
		{"camera", "aspect", "viewport ratio width/height (default 16/9)\n"},
		{"ibl", "sky-size", "(default 256x128)\n"},
		{"sky", "sun-size", "(default 0.545)\n"},
		{"spawnwaves", "ramp", "(default the preset's)\n"},
	} {
		_, help, _ := clitest1.RunCapture(t, "help", c.command)
		_, usage, _ := strings.Cut(help, "\n  -"+c.flag+" ")
		usage, _, _ = strings.Cut(usage, "\n  -")
		if !strings.HasSuffix(usage+"\n", c.usage) || strings.Count(usage, "(default") != 1 {
			t.Errorf("kiln help %s: -%s ends in %q, want %q once", c.command, c.flag, usage, c.usage)
		}
	}
}

// TestSizeFlagsTakeN holds every flag that reads a clicore.Size, and every other -size of a width and height, to the placeholder N|WxH, so -size 512 means 512x512 on every command, as kiln texture and kiln gen tex read it.
func TestSizeFlagsTakeN(t *testing.T) {
	cmds := cliassetgraph.Commands[:len(cliassetgraph.Commands):len(cliassetgraph.Commands)]
	for _, g := range cligen.Catalog {
		cmds = append(cmds, g.Named())
	}
	sizes := 0
	for _, c := range cmds {
		fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		fs.VisitAll(func(f *flag.Flag) {
			name, _ := flag.UnquoteUsage(f)
			_, isSize := f.Value.(*clicore.Size)
			if !isSize && (f.Name != "size" || !strings.Contains(name, "WxH") || strings.Contains(name, "WxHx")) {
				return
			}
			sizes++
			if name != "N|WxH" {
				t.Errorf("kiln %s -%s names its value %q, want N|WxH", c.Name, f.Name, name)
			}
		})
	}
	if sizes < 30 {
		t.Errorf("found %d size flags, want the 30 or more kiln has", sizes)
	}
	var s clicore.Size
	if err := s.Set("48"); err != nil || s != (clicore.Size{W: 48, H: 48}) {
		t.Errorf("Size.Set(\"48\") = %+v, %v; want 48x48", s, err)
	}
}

// TestOutputFlagIsO holds every command and generator to one name for its output, -o: none defines -out, one that writes only a folder with -out-dir takes -o for it too, and a generator names itself in its summary and flag usages as kiln gen runs it, never by the command name it had before kiln gen held it.
func TestOutputFlagIsO(t *testing.T) {
	type named struct {
		c   *cliassemble2.Command
		old string
	}
	var cmds []named
	for _, c := range cliassetgraph.Commands {
		cmds = append(cmds, named{c, ""})
	}
	for _, g := range cligen.Catalog {
		cmds = append(cmds, named{g.Named(), g.OldName()})
	}
	for _, n := range cmds {
		fs := flag.NewFlagSet("kiln "+n.c.Name, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		n.c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		if fs.Lookup("out") != nil {
			t.Errorf("kiln %s defines -out; name its output -o", n.c.Name)
		}
		if dir := fs.Lookup("out-dir"); dir != nil {
			o := fs.Lookup("o")
			if o == nil {
				t.Errorf("kiln %s takes -out-dir but not -o", n.c.Name)
			} else if name, _ := flag.UnquoteUsage(o); name == "dir" && strings.HasPrefix(o.Usage, "short for -out-dir") {
				if o.DefValue != dir.DefValue || fs.Set("o", "x") != nil || dir.Value.String() != "x" {
					t.Errorf("kiln %s -o x leaves -out-dir at %q, default %q for %q", n.c.Name, dir.Value, o.DefValue, dir.DefValue)
				}
			}
		}
		if n.old == "" {
			continue
		}
		texts := []string{n.c.Summary, n.c.Args}
		fs.VisitAll(func(f *flag.Flag) { texts = append(texts, f.Usage) })
		for _, s := range texts {
			// An old name such as tavern is also a word for what the generator makes.
			if containsWord(s, n.old) && (strings.HasPrefix(n.old, "mesh") || strings.HasPrefix(n.old, "tex") || strings.Contains(s, "kiln "+n.old)) {
				t.Errorf("kiln %s calls itself %s in %q; name it kiln %s", n.c.Name, n.old, s, n.c.Name)
			}
		}
	}
}

// containsWord reports whether word appears in s as a word of its own, not inside a longer name or a path such as out/texvolume.
func containsWord(s, word string) bool {
	for i := 0; ; {
		j := strings.Index(s[i:], word)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(word)
		if (start == 0 || !isWordByte(s[start-1])) && (end == len(s) || !isWordByte(s[end])) {
			return true
		}
		i = end
	}
}

func isWordByte(b byte) bool {
	return b == '-' || b == '_' || b == '/' || b == '.' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// TestRenamedFlagsPointAtNewName holds a flag kiln renamed, such as -out, to an error that names its new name and describes it, with and without -json, on a command that defines the new name, and to the plain unknown-flag error on one that does not.
func TestRenamedFlagsPointAtNewName(t *testing.T) {
	code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "backpack", "-out", "x.glb")
	want := "flag provided but not defined: -out\n-out is now -o\nusage: kiln gen mesh backpack [flags]\n  -o file\n"
	if code != clicore.ExitUsage || !strings.HasPrefix(stderr, want) {
		t.Errorf("gen mesh backpack -out: exit %d, stderr %q; want exit %d starting %q", code, stderr, clicore.ExitUsage, want)
	}
	code, stdout, _ := clitest1.RunCapture(t, "bake", "-json", "-out", "x.lightmaps.yaml", "scene.yaml")
	if code != clicore.ExitUsage || !strings.Contains(stdout, `"error": "flag provided but not defined: -out; -out is now -o"`) {
		t.Errorf("bake -json -out: exit %d, stdout %q", code, stdout)
	}
	for _, args := range [][]string{{"rotsprite", "-columns", "2"}, {"texdiff", "-tol", "3"}, {"gen", "mesh", "watertower", "-segs", "8"}, {"gen", "tex", "noise", "-color-a", "#000000"}, {"sprite", "-pot", "scene.yaml"}} {
		_, _, stderr := clitest1.RunCapture(t, args...)
		old := args[len(args)-2]
		if line := old + " is now -" + clikit.RenamedFlags[old[1:]] + "\n"; !strings.Contains(stderr, line) {
			t.Errorf("kiln %s: stderr %q lacks %q", strings.Join(args, " "), stderr, line)
		}
	}
	for _, args := range [][]string{{"softbody", "-drop", "1"}, {"settle", "-restitution", "0.5"}, {"retargetmap", "-bonemap", "x.yaml"}, {"animsnap", "-dedup"}, {"animmirror", "-keep-original"}, {"animfilter", "-include", "x"}, {"fcurve", "-node", "x"}, {"animtraj", "-nodes", "x"}, {"texblur", "-tile"}, {"texatlas", "-format", "phaser"}, {"texnormalblend", "-flip-out-y"}, {"texsrgb", "-gamma", "2"}, {"gen", "kit", "observatory", "-style", "polar-research"}, {"gen", "kit", "sewer", "-style", "brick"}} {
		_, _, stderr := clitest1.RunCapture(t, args...)
		flagAt := slices.IndexFunc(args, func(a string) bool { return strings.HasPrefix(a, "-") })
		old, cmd := args[flagAt][1:], strings.Join(args[:flagAt], " ")
		if line := "-" + old + " is now -" + clikit.CommandRenamedFlags[cmd][old] + "\n"; !strings.Contains(stderr, line) {
			t.Errorf("kiln %s: stderr %q lacks %q", strings.Join(args, " "), stderr, line)
		}
	}
	if _, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "checkpoint", "-preset", "olive"); !strings.Contains(stderr, "-preset is now -finish\n") {
		t.Errorf("kiln gen mesh checkpoint -preset: stderr %q lacks the hint", stderr)
	}
	if _, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "abacus", "-preset", "soroban"); !strings.Contains(stderr, "-preset is now -style\n") {
		t.Errorf("kiln gen mesh abacus -preset: stderr %q lacks the hint", stderr)
	}
	if _, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "firetruck", "-preset", "turntable"); !strings.Contains(stderr, "-preset is now -style\n") {
		t.Errorf("kiln gen mesh firetruck -preset: stderr %q lacks the hint", stderr)
	}
	if _, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "lighthouse", "-preset", "stone"); !strings.Contains(stderr, "-preset is now -style\n") {
		t.Errorf("kiln gen mesh lighthouse -preset: stderr %q lacks the hint", stderr)
	}
	if _, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "tractor", "-preset", "vintage"); !strings.Contains(stderr, "-preset is now -style\n") {
		t.Errorf("kiln gen mesh tractor -preset: stderr %q lacks the hint", stderr)
	}
	for _, c := range []struct{ kind, value, name string }{{"felt", "yurt", "style"}, {"ceramic", "pool-aqua", "style"}, {"leather", "oxblood-red", "finish"}, {"carpet", "royal-navy", "finish"}, {"circuitry", "blueprint", "board"}, {"water", "rain", "wave-normal"}} {
		if _, _, stderr := clitest1.RunCapture(t, "gen", "tex", c.kind, "-preset", c.value); !strings.Contains(stderr, "-preset is now -"+c.name+"\n") {
			t.Errorf("kiln gen tex %s -preset: stderr %q lacks the hint for -%s", c.kind, stderr, c.name)
		}
	}
	if _, _, stderr := clitest1.RunCapture(t, "texcurves", "-preset", "x"); strings.Contains(stderr, "is now") {
		t.Errorf("texcurves keeps its -preset, yet -preset points at a new name: %q", stderr)
	}
	if _, _, stderr := clitest1.RunCapture(t, "extrude", "-preset", "x"); strings.Contains(stderr, "is now") {
		t.Errorf("extrude keeps its -preset, yet -preset points at -style: %q", stderr)
	}
	if _, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "rock", "-preset", "boulder"); !strings.Contains(stderr, "-preset is now -type\n") {
		t.Errorf("kiln gen mesh rock -preset: stderr %q lacks the hint", stderr)
	}
	if _, _, stderr := clitest1.RunCapture(t, "touchkit", "-preset", "action"); !strings.Contains(stderr, "-preset is now -layout\n") {
		t.Errorf("kiln touchkit -preset: stderr %q lacks the hint", stderr)
	}
	if _, _, stderr := clitest1.RunCapture(t, "gen", "tex", "shader", "-preset", "clay"); !strings.Contains(stderr, "-preset is now -finish\n") {
		t.Errorf("kiln gen tex shader -preset: stderr %q lacks the hint", stderr)
	}
	if _, _, stderr := clitest1.RunCapture(t, "animshift", "-mask", "arm"); !strings.Contains(stderr, "-mask is now -joints; it takes comma-separated case-insensitive globs, so write *arm* to match names containing arm\n") {
		t.Errorf("kiln animshift -mask: stderr %q lacks the glob note", stderr)
	}
	if _, _, stderr := clitest1.RunCapture(t, "dqs", "-time", "1"); !strings.Contains(stderr, "-time is now -t; -frame now counts from 1, as on render, so the old -frame N is -frame N+1\n") {
		t.Errorf("kiln dqs -time: stderr %q lacks the frame note", stderr)
	}
	if _, _, stderr := clitest1.RunCapture(t, "texemboss", "-angle", "135"); !strings.Contains(stderr, "-angle is now -light-angle; it counts clockwise from the top") {
		t.Errorf("kiln texemboss -angle: stderr %q lacks the direction note", stderr)
	}
	if _, _, stderr := clitest1.RunCapture(t, "texcolorize", "-sat-scale", "2"); !strings.Contains(stderr, "-sat-scale is now -saturation\n") {
		t.Errorf("kiln texcolorize -sat-scale: stderr %q lacks the hint", stderr)
	}
	for _, args := range [][]string{{"animblend", "-mode", "crossfade"}, {"animspeed", "-reverse"}, {"clip", "retime", "-speed", "2"}, {"rigcheck", "-fix"}, {"rigcheck", "-o", "x.glb"}} {
		code, stdout, stderr := clitest1.RunCapture(t, append(args, "-json")...)
		old := args[slices.IndexFunc(args, func(s string) bool { return s[0] == '-' })]
		if want := old + " was removed: " + clikit.RemovedFlags[args[0]][old[1:]]; code != clicore.ExitUsage || !strings.Contains(stderr, want) || !strings.Contains(stdout, old+" was removed: ") {
			t.Errorf("kiln %s: exit %d, stdout %q, stderr %q lacks %q", strings.Join(args, " "), code, stdout, stderr, want)
		}
	}
	if _, _, stderr := clitest1.RunCapture(t, "inspect", "-out", "x"); strings.Contains(stderr, "is now") {
		t.Errorf("inspect has no -o, yet -out points at it: %q", stderr)
	}
}

// TestOneFlagNamePerMeaning holds every command to one name for the joints it works on (-joints), the weight channel (-vgroup), the pose time (-t) and the background colour (-bg-color), and holds a command that had another name to the pointer at the one it has.
func TestOneFlagNamePerMeaning(t *testing.T) {
	cmds := slices.Clone(cliassetgraph.Commands)
	for _, g := range cligen.Catalog {
		cmds = append(cmds, g.Named())
	}
	for _, c := range cmds {
		if g := strings.HasPrefix(c.Name, "gen "); !g && strings.Contains(c.Name, "-") {
			t.Errorf("kiln %s: a command name is one word without hyphens", c.Name)
		}
		fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		fs.VisitAll(func(f *flag.Flag) {
			value, usage := flag.UnquoteUsage(f)
			want := ""
			switch f.Name {
			case "bones": // skinbind and simbones count the bones they make
				if value != "N" {
					want = "joints"
				}
			case "group", "group-b":
				if strings.Contains(usage, "joint:<name>") {
					want = "v" + f.Name
				}
			case "time": // water, emitter and ocean advance a simulation
				if !strings.Contains(usage, "simulation time") {
					want = "t"
				}
			case "bg", "background": // a spec also takes a gradient, an image or a keying method
				if value != "spec" && value != "auto" && value != "background" {
					want = "bg-color"
				}
			case "normal-deg":
				want = "normal-angle"
			case "uv-eps":
				want = "uv-tol"
			case "scene-out": // daylight reads a scene with -scene-in and writes it back
				if fs.Lookup("scene-in") == nil {
					want = "scene"
				}
			}
			if want != "" {
				t.Errorf("kiln %s takes -%s %s (%s); name it -%s", c.Name, f.Name, value, usage, want)
			}
		})
	}
	for _, r := range []struct{ cmd, old, name string }{
		{"weld", "normal-deg", "normal-angle"}, {"meshclean", "uv-eps", "uv-tol"},
		{"bbone", "bones", "joints"}, {"helperbone", "bones", "joints"}, {"smear", "bones", "joints"}, {"spring", "bones", "joints"}, {"mask", "bones", "joints"},
		{"mask", "group", "vgroup"}, {"warp", "group", "vgroup"}, {"vweight", "group", "vgroup"}, {"vweight", "group-b", "vgroup-b"},
		{"animpose", "time", "t"}, {"animpropagate", "time", "t"}, {"animbreakdown", "time", "t"},
		{"cursor", "bg", "bg-color"}, {"dilate", "bg", "bg-color"}, {"flashcheck", "bg", "bg-color"}, {"portrait", "bg", "bg-color"}, {"prompts", "bg", "bg-color"}, {"touchkit", "bg", "bg-color"}, {"spriteshape", "background", "bg-color"},
		{"texcrop", "bg", "bg-color"}, {"texedge", "bg", "bg-color"}, {"texsheet", "bg", "bg-color"}, {"texthreshold", "bg", "bg-color"},
		{"gen tex caustic", "bg", "bg-color"}, {"gen tex dots", "bg", "bg-color"}, {"gen tex grid", "bg", "bg-color"}, {"gen tex rune", "bg", "bg-color"},
		{"gen kit dungeon", "scene-out", "scene"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append(strings.Fields(r.cmd), "-"+r.old, "1")...)
		if want := "\n-" + r.old + " is now -" + r.name + "\n"; code != clicore.ExitUsage || !strings.Contains(stderr, want) {
			t.Errorf("kiln %s -%s: exit %d, stderr %q lacks %q", r.cmd, r.old, code, stderr, want)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "cloth-separate", "a.scene.yaml"); code != clicore.ExitUsage || !strings.Contains(stderr, "kiln clothseparate") {
		t.Errorf("kiln cloth-separate: exit %d, stderr %q lacks the new name", code, stderr)
	}
}

// TestWidthPointsAtWxHSize holds the hint for -width and -height, the names other tools give an image's size: a command whose -size takes WxH points them at it, and one whose -size is something else, such as biome's side in metres, does not.
func TestWidthPointsAtWxHSize(t *testing.T) {
	for _, args := range [][]string{{"frames", "scene.yaml", "-width", "240"}, {"render", "scene.yaml", "-height", "640"}} {
		code, _, stderr := clitest1.RunCapture(t, args...)
		old := args[len(args)-2]
		if line := old + ": this command takes -size WxH, such as -size 640x360\n"; code != clicore.ExitUsage || !strings.Contains(stderr, line) || !strings.Contains(stderr, "\n  -size N|WxH\n") {
			t.Errorf("kiln %s: exit %d, stderr %q; want exit %d with %q and -size's description", strings.Join(args, " "), code, stderr, clicore.ExitUsage, line)
		}
	}
	if _, _, stderr := clitest1.RunCapture(t, "gen", "kit", "biome", "-width", "3"); strings.Contains(stderr, "takes -size") {
		t.Errorf("biome's -size is a side in metres, yet -width points at it: %q", stderr)
	}
}

// ownSizeFlag names the texture generators whose -size is not the family's shared one, with why.
var ownSizeFlag = map[string]string{
	"decalgen": "the side of one of its sheet's cells, an integer",
	"shader":   "WxH or N, and whether it must be square depends on -type",
	"trimpack": "a square's side, an integer, beside a -width in metres",
}

// TestTextureGeneratorSizeFlag holds every texture generator that takes -width and -height to the same -size N|WxH, and to one answer when both are given: a usage error, never one side quietly winning.
func TestTextureGeneratorSizeFlag(t *testing.T) {
	for _, g := range cligen.Catalog {
		if g.Family != "tex" || ownSizeFlag[g.Kind] != "" {
			continue
		}
		c := g.Named()
		fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		if fs.Lookup("width") == nil {
			continue
		}
		size := fs.Lookup("size")
		if size == nil {
			t.Errorf("kiln %s takes -width but not -size", c.Name)
			continue
		}
		if name, _ := flag.UnquoteUsage(size); name != "N|WxH" {
			t.Errorf("kiln %s -size takes %q, want N|WxH", c.Name, name)
		}
		code, _, stderr := clitest1.RunCapture(t, "gen", "tex", g.Kind, "-size", "64", "-width", "32")
		if code != clicore.ExitUsage || !strings.Contains(stderr, "give -size or -width and -height, not both") {
			t.Errorf("kiln %s -size 64 -width 32: exit %d, stderr %q; want a usage error", c.Name, code, stderr)
		}
	}
}

// TestTextureGeneratorWxH renders every texture generator whose -size stands alone at a WxH twice as wide as it is tall, the smallest its range allows, and holds every PNG it writes to that size; a square-only generator must refuse WxH with "square only", and a -size that is not the shared clikit.Size fails.
func TestTextureGeneratorWxH(t *testing.T) {
	for _, g := range cligen.Catalog {
		if g.Family != "tex" || ownSizeFlag[g.Kind] != "" {
			continue
		}
		c := g.Named()
		fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		f := fs.Lookup("size")
		if f == nil || fs.Lookup("width") != nil {
			continue
		}
		size, ok := f.Value.(*clikit.Size)
		if !ok {
			t.Errorf("kiln %s defines its own -size; use clikit.SizeVar, or clikit.SquareSizeVar when its image must be square", c.Name)
			continue
		}
		hasO := fs.Lookup("o") != nil
		lo, hi := size.Range()
		h := max(lo, 16)
		w := min(2*h, hi)
		t.Run(g.Kind, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			wxh := fmt.Sprintf("%dx%d", w, h)
			out := []string{"-o", filepath.Join(dir, "out.png")}
			if !hasO {
				out = []string{"-out-dir", dir}
			}
			code, _, stderr := clitest1.RunCapture(t, append([]string{"gen", "tex", g.Kind, "-size", wxh}, out...)...)
			if size.Square() {
				if code != clicore.ExitUsage || !strings.Contains(stderr, "square only") {
					t.Errorf("kiln %s -size %s: exit %d, stderr %q; want a square-only usage error", c.Name, wxh, code, stderr)
				}
				return
			}
			if code != clicore.ExitOK {
				t.Fatalf("kiln %s -size %s: exit %d, stderr %q", c.Name, wxh, code, stderr)
			}
			// -o is a file for some generators and a directory or prefix for others, so every PNG anywhere under dir counts.
			var pngs []string
			if err := filepath.WalkDir(dir, func(p string, d iofs.DirEntry, err error) error {
				if err == nil && !d.IsDir() && strings.HasSuffix(p, ".png") {
					pngs = append(pngs, p)
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if len(pngs) == 0 {
				t.Fatalf("kiln %s -size %s wrote no PNG", c.Name, wxh)
			}
			for _, p := range pngs {
				img := clitest3.ReadTestNRGBA(t, p)
				if b := img.Bounds(); b.Dx() != w || b.Dy() != h {
					t.Errorf("kiln %s -size %s: %s is %dx%d", c.Name, wxh, filepath.Base(p), b.Dx(), b.Dy())
				}
			}
		})
	}
}

// keepsOldName lists, per RenamedFlags entry, the commands that define both names because their old flag means something else there: a tool's -preset is a parameter bundle applied to its input next to a -style.
var keepsOldName = map[string]map[string]bool{
	"preset": {"extrude": true},
}

// TestRenamedFlagsAreUsed holds clikit.RenamedFlags and CommandRenamedFlags to the commands: every new name is a flag of some command, or of the command named, no command still defines a flag in RemovedFlags, and no command defines both a flag's old and new names unless keepsOldName lists it.
func TestRenamedFlagsAreUsed(t *testing.T) {
	cmds := cliassetgraph.Commands[:len(cliassetgraph.Commands):len(cliassetgraph.Commands)]
	for _, g := range cligen.Catalog {
		cmds = append(cmds, g.Named())
	}
	used := map[string]bool{}
	for _, c := range cmds {
		fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		for old, name := range clikit.RenamedFlags {
			if fs.Lookup(name) != nil {
				used[name] = true
				if fs.Lookup(old) != nil && !keepsOldName[old][c.Name] {
					t.Errorf("kiln %s defines both -%s and -%s, which replaced it", c.Name, old, name)
				}
			}
		}
	}
	for old, name := range clikit.RenamedFlags {
		if !used[name] {
			t.Errorf("no command defines -%s, the new name of -%s", name, old)
		}
	}
	byName := map[string]*cliassemble2.Command{}
	for _, c := range cmds {
		byName[c.Name] = c
	}
	for cmd, renames := range clikit.CommandRenamedFlags {
		c := byName[cmd]
		if c == nil {
			t.Errorf("CommandRenamedFlags names %q, which is no command", cmd)
			continue
		}
		fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		for old, name := range renames {
			if fs.Lookup(name) == nil || fs.Lookup(old) != nil {
				t.Errorf("kiln %s should define -%s and not -%s, which it replaced", cmd, name, old)
			}
		}
	}
	for cmd, removed := range clikit.RemovedFlags {
		c := byName[cmd]
		if c == nil {
			t.Errorf("RemovedFlags names %q, which is no command", cmd)
			continue
		}
		fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		for old := range removed {
			if fs.Lookup(old) != nil {
				t.Errorf("kiln %s still defines -%s, which RemovedFlags lists", cmd, old)
			}
		}
	}
}

// TestGeneratorOpenTakesANumber holds every generator's -open, and each -<part>-open such as -gate-open, to one form, a number from 0 (closed) to 1 (open), so -open 1 opens any of them: none is a boolean switch, and each takes both ends. The flags in openSwitches stay switches because their generator swaps one mesh for another rather than posing a part.
func TestGeneratorOpenTakesANumber(t *testing.T) {
	openSwitches := map[string]bool{"gen mesh dropship -ramp-open": true}
	for _, g := range cligen.Catalog {
		c := g.Named()
		fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		fs.VisitAll(func(f *flag.Flag) {
			if f.Name != "open" && !strings.HasSuffix(f.Name, "-open") {
				return
			}
			key := c.Name + " -" + f.Name
			b, isBool := f.Value.(interface{ IsBoolFlag() bool })
			if isBool && b.IsBoolFlag() {
				if !openSwitches[key] {
					t.Errorf("kiln %s is a boolean switch; it takes 0 to 1 on every generator", key)
				}
				return
			}
			if openSwitches[key] {
				t.Errorf("kiln %s takes a number now: drop it from openSwitches", key)
			}
			for _, v := range []string{"0", "1"} {
				if err := f.Value.Set(v); err != nil {
					t.Errorf("kiln %s %s: %v", key, v, err)
				}
			}
		})
	}
}
