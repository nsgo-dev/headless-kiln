package clitests10

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/skills"
)

var (
	// shellLoop matches a for loop of the skill's scripts: its variable, its words and its body.
	shellLoop = regexp.MustCompile(`(?s)\bfor (\w+) in ([^;\n]+); do\b(.*?)\bdone\b`)
	// shellVar matches a variable as the skill's scripts write it: $c, ${s#*:} for what follows a colon, ${s%:*} for what precedes it.
	shellVar = regexp.MustCompile(`\$(?:(\w+)|\{(\w+)(#\*:|%:\*)?\})`)
	// pieceLine matches a line of scene/pieces.sh and forest.sh that generates a piece with their shell function piece.
	pieceLine = regexp.MustCompile(`(?m)^piece (\w+) (.+)$`)
	// shellAssign matches a line that names colours, and shellWord one of them.
	shellAssign = regexp.MustCompile(`(?m)^\w+='[^'\n]*'( \w+='[^'\n]*')*$`)
	shellWord   = regexp.MustCompile(`(\w+)='([^']*)'`)
)

// shellCommands returns the arguments of every kiln command in script, without the leading kiln: loops are run through, quotes, pipes, redirections and comments understood as far as the skill uses them, and a line of the shell function piece stands for the kiln gen mesh it runs.
func shellCommands(t *testing.T, script string) [][]string {
	t.Helper()
	script = shellLoop.ReplaceAllStringFunc(script, func(loop string) string {
		m := shellLoop.FindStringSubmatch(loop)
		var out strings.Builder
		for _, word := range strings.Fields(m[2]) {
			before, after, _ := strings.Cut(word, ":")
			out.WriteString(shellVar.ReplaceAllStringFunc(m[3], func(v string) string {
				switch n := shellVar.FindStringSubmatch(v); {
				case n[1] != m[1] && n[2] != m[1]:
					return v
				case n[3] == "#*:":
					return after
				case n[3] == "%:*":
					return before
				}
				return word
			}))
			out.WriteString("\n")
		}
		return out.String()
	})
	named := map[string]string{}
	for _, line := range shellAssign.FindAllString(script, -1) {
		for _, m := range shellWord.FindAllStringSubmatch(line, -1) {
			named["$"+m[1]] = m[2]
		}
	}
	script = shellVar.ReplaceAllStringFunc(shellAssign.ReplaceAllString(script, ""), func(v string) string {
		if value, ok := named[v]; ok {
			return "'" + value + "'"
		}
		return v
	})
	script = pieceLine.ReplaceAllString(script, "kiln gen mesh $2 -hd -o a/$1.glb")

	var commands [][]string
	var words []string
	var word strings.Builder
	inWord := false
	endWord := func() {
		if inWord {
			words = append(words, word.String())
		}
		word.Reset()
		inWord = false
	}
	endCommand := func() {
		endWord()
		if len(words) > 1 && words[0] == "kiln" && !slices.Contains(words, "$@") {
			commands = append(commands, words[1:])
		}
		words = nil
	}
	for i := 0; i < len(script); i++ {
		switch c := script[i]; c {
		case '\'', '"':
			end := strings.IndexByte(script[i+1:], c)
			if end < 0 {
				t.Fatalf("a quote is not closed in %q", script)
			}
			inWord = true
			// "$n $(kiln inspect ...)" runs a command of its own.
			if inner, ok := strings.CutPrefix(script[i+1:i+1+end], "$n $("); ok {
				commands = append(commands, shellCommands(t, inner)...)
			}
			word.WriteString(script[i+1 : i+1+end])
			i += end + 1
		case ' ', '\t':
			endWord()
		case '#':
			if inWord {
				word.WriteByte(c)
				continue
			}
			for i+1 < len(script) && script[i+1] != '\n' {
				i++
			}
		case '\n', ';', '|', '&', '(', ')', '{', '}':
			if c == '&' && strings.HasSuffix(script[:i], ">") { // 2>&1
				continue
			}
			if (c == '{' || c == '}') && inWord {
				word.WriteByte(c)
				continue
			}
			endCommand()
		case '>':
			if w := word.String(); w == "2" || w == "1" {
				word.Reset()
				inWord = false
			}
			endWord()
			// The redirection's target is not an argument.
			for i+1 < len(script) && script[i+1] == ' ' {
				i++
			}
			for i+1 < len(script) && !strings.ContainsRune(" \n;|)", rune(script[i+1])) {
				i++
			}
		default:
			inWord = true
			word.WriteByte(c)
		}
	}
	endCommand()
	return commands
}

// TestShellCommands pins what shellCommands makes of the shell the skill uses.
func TestShellCommands(t *testing.T) {
	got := shellCommands(t, "kiln a x -o y && kiln b 'p q' 2>&1 | grep -A2 -- '-orbit'   # kiln not\nfor s in w:brick f:stone; do kiln c -slot ${s%:*} t/${s#*:}/$s.png >/dev/null; done\nred='#aa3322' oat='#ddccaa'\npiece desk desk -style scholar -color $red,$oat\npiece() { kiln gen mesh \"$@\" -hd; echo \"$n $(kiln d x | head -1)\"; }\nkiln e '#ffffff' > f.yaml\n")
	want := [][]string{{"a", "x", "-o", "y"}, {"b", "p q"}, {"c", "-slot", "w", "t/brick/w:brick.png"}, {"c", "-slot", "f", "t/stone/f:stone.png"}, {"gen", "mesh", "desk", "-style", "scholar", "-color", "#aa3322,#ddccaa", "-hd", "-o", "a/desk.glb"}, {"d", "x"}, {"e", "#ffffff"}}
	if !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Errorf("shellCommands gave\n%q, want\n%q", got, want)
	}
}

// checkSkillCommand fails unless args, a command line of the skill's file doc without the leading kiln, names a command and flags kiln has, with values those flags take. In prose a command may leave out what it needs, name its argument by a placeholder and give a flag that takes a value without one at the end of the span.
func checkSkillCommand(t *testing.T, doc string, args []string, prose bool) {
	t.Helper()
	line := "kiln " + strings.Join(args, " ")
	name := args[0]
	if name == "help" || strings.HasPrefix(name, "<") {
		return
	}
	if slices.Contains(args, "-h") {
		args = args[:slices.Index(args, "-h")]
	}
	c := cliassetgraph.Lookup(name)
	rest := args[1:]
	if name == "gen" && len(args) > 1 && cligen.IsFamily(args[1]) {
		if len(args) < 3 || strings.HasPrefix(args[2], "<") {
			return
		}
		g, more, err := cligen.Resolve(args[1:])
		if err != nil {
			t.Errorf("%s names `%s`: %v", doc, line, err)
			return
		}
		c, rest = g.Named(), more
	}
	if c == nil {
		t.Errorf("%s names `%s`, which is no command", doc, line)
		return
	}
	if name == "spec" && len(rest) > 0 && !strings.HasPrefix(rest[0], "<") {
		if _, err := clibakemaps.FormatSpec(rest[0]); err != nil {
			t.Errorf("%s names `%s`: %v", doc, line, err)
		}
	}
	if name == "skill" && len(rest) == 1 && !strings.HasPrefix(rest[0], "<") {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Errorf("%s names `%s`: %s", doc, line, stderr)
		}
	}
	set := flagsOf(c)
	if prose && len(rest) > 0 {
		last := rest[len(rest)-1]
		if f := set.Lookup(strings.TrimLeft(last, "-")); strings.HasPrefix(last, "-") && f != nil {
			rest = rest[:len(rest)-1]
		}
	}
	if _, err := clicore.ParseInterspersed(set, rest); err != nil {
		t.Errorf("%s names `%s`: %v", doc, line, err)
	}
}

// TestSkillRecipeCommands checks every kiln command in the code blocks of the skill and in its example scripts, loops run through: the command and its flags exist and take the values given.
func TestSkillRecipeCommands(t *testing.T) {
	scripts := map[string]string{}
	for doc, text := range skillDocs(t) {
		for _, m := range fencedBlock.FindAllStringSubmatch(text, -1) {
			scripts[doc] += m[2]
		}
	}
	files, err := fs.Glob(skills.Kiln(), "recipes/*/*.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range files {
		scripts[p] = skillFile(t, p)
	}
	total := 0
	for doc, script := range scripts {
		for _, args := range shellCommands(t, script) {
			total++
			checkSkillCommand(t, doc, args, false)
		}
	}
	if total < 100 {
		t.Errorf("found only %d kiln commands in the skill's code blocks and scripts", total)
	}
}

// skillFile reads a file of the skill by its path in the skill directory.
func skillFile(t *testing.T, p string) string {
	t.Helper()
	data, err := fs.ReadFile(skills.Kiln(), p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestSkillShape holds the skill to its form: the sizes an agent can afford to read, SKILL.md's table naming every recipe, every recipe naming its example files and nothing else, and ending with what goes wrong and when to stop.
func TestSkillShape(t *testing.T) {
	const maxSkill, maxFile = 6 << 10, 8 << 10
	docs := skillDocs(t)
	if n := len(docs["SKILL.md"]); n > maxSkill {
		t.Errorf("SKILL.md has %d bytes, more than %d; move what one kind of task needs into its recipe", n, maxSkill)
	}
	for doc, text := range docs {
		if doc == "SKILL.md" {
			continue
		}
		name := strings.TrimSuffix(path.Base(doc), ".md")
		if len(text) > maxFile {
			t.Errorf("%s has %d bytes, more than %d", doc, len(text), maxFile)
		}
		if !regexp.MustCompile("(?m)^\\|.*\\| `" + name + "`").MatchString(docs["SKILL.md"]) {
			t.Errorf("SKILL.md's table does not name the recipe %s", name)
		}
		paragraphs := strings.Split(strings.TrimSpace(text), "\n\n")
		if !strings.Contains(text, "\n## What goes wrong\n") || !strings.HasPrefix(paragraphs[len(paragraphs)-1], "Stop ") {
			t.Errorf("%s lacks its What goes wrong section or its last paragraph, when to stop", doc)
		}
		files, err := fs.Glob(skills.Kiln(), "recipes/"+name+"/*")
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range files {
			if n := len(skillFile(t, p)); n > maxFile {
				t.Errorf("%s has %d bytes, more than %d", p, n, maxFile)
			}
			if !strings.Contains(text, strings.TrimPrefix(p, "recipes/")) {
				t.Errorf("%s does not name its example file %s", doc, p)
			}
		}
	}
}

// writeSkillFile writes the example file p of the skill into the current directory, changed by the old and new strings in pairs, each of which must occur.
func writeSkillFile(t *testing.T, p string, oldnew ...string) string {
	t.Helper()
	text := skillFile(t, p)
	for i := 0; i < len(oldnew); i += 2 {
		if !strings.Contains(text, oldnew[i]) {
			t.Fatalf("%s has no %q", p, oldnew[i])
		}
	}
	text = strings.NewReplacer(oldnew...).Replace(text)
	name := path.Base(p)
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return name
}

// runSkill runs kiln in process and fails unless it succeeds.
func runSkill(t *testing.T, args ...string) (stdout, stderr string) {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln %s: exit %d\n%s%s", strings.Join(args, " "), code, stdout, stderr)
	}
	return stdout, stderr
}

// coarse matches the grids of a sculpt.
var coarse = regexp.MustCompile(`\bresolution: \d+`)

// buildCoarse builds the example sculpt p on a coarse grid as <name>.glb; on a grid of 64 the crab's legs would break off. It keeps the sculpt's triangle count, without which the charts of its surfaces would not fit their texture.
func buildCoarse(t *testing.T, p string) string {
	t.Helper()
	text := coarse.ReplaceAllString(skillFile(t, p), "resolution: 128")
	file := path.Base(p)
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	out := strings.TrimSuffix(file, ".sculpt.yaml") + ".glb"
	runSkill(t, "sculpt", file, "-o", out)
	return out
}

// coarseMaps lets the sculpts of a test that does not look at their maps bake only every fourth texel each way, since they cost far more than the shapes.
func coarseMaps(t *testing.T) {
	was := scenepagoda.CoarseMaps
	scenepagoda.CoarseMaps = 4
	t.Cleanup(func() { scenepagoda.CoarseMaps = was })
}

// checkMisplaced holds that kiln check finds the furniture of the example room that floats, is sunk or stands through a wall, by how much and with the line that repairs it.
func checkMisplaced(t *testing.T) {
	stdout, _ := runSkill(t, "check", writeSkillFile(t, "recipes/scene/study.scene.yaml",
		"x: -0.55, y: 0.78,", "x: -0.55, y: 1,",
		"model: a/chair.glb,", "model: a/chair.glb, y: -0.2,",
		"x: -1.65, posZ: -1.8}", "x: -1.65, posZ: -2.2}"))
	for _, want := range []string{
		`"books" floats 0.`, ` m above "desk": nothing holds it`, "to y: 0.8",
		`"chair" is sunk 0.2`, ` m into "floor"`, "to y: 0,",
		`"shelf" stands 0.`, ` m in a wall of "shell"`, "to posZ: -1.8",
		"ok, 3 warnings; checked:",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("check of the misplaced room does not say %q:\n%s", want, stdout)
		}
	}
}

// TestSkillExamplesBuild builds every example file of the skill, the costly ones coarser than they ship, so a change of a format or a command cannot break what agents start from.
func TestSkillExamplesBuild(t *testing.T) {
	coarseMaps(t)
	files, err := fs.Glob(skills.Kiln(), "recipes/*/*")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.Mkdir("a", 0o755); err != nil {
		t.Fatal(err)
	}
	built := map[string]bool{}
	for _, p := range files {
		base := path.Base(p)
		switch {
		case strings.HasSuffix(base, ".cad.yaml"):
			if _, stderr := runSkill(t, "cad", writeSkillFile(t, p), "-o", strings.TrimSuffix(base, ".cad.yaml")+".glb"); strings.Contains(stderr, "warning") {
				t.Errorf("%s builds with warnings:\n%s", p, stderr)
			}
		case strings.HasSuffix(base, ".sculpt.yaml"):
			buildCoarse(t, p)
		case strings.HasSuffix(base, ".texture.yaml"):
			runSkill(t, "texture", writeSkillFile(t, p, "size: 1024", "size: 64"), "-o", strings.TrimSuffix(base, ".texture.yaml"))
		default:
			continue
		}
		built[p] = true
	}

	// The scenes: their pieces as the scripts generate them, without -hd and textures, and one of them standing in for the forest.
	for _, script := range []string{"recipes/scene/pieces.sh", "recipes/scene/forest.sh"} {
		for _, args := range shellCommands(t, skillFile(t, script)) {
			if len(args) > 1 && args[0] == "gen" && args[1] == "mesh" && slices.Contains(args, "-hd") {
				runSkill(t, slices.DeleteFunc(slices.Clone(args), func(w string) bool { return w == "-hd" })...)
			}
		}
		built[script] = true
	}
	copyFile := func(from, to string) {
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	copyFile("shell.glb", "a/shell.glb")
	copyFile("a/rock.glb", "a/pine1.glb")
	copyFile("a/rock.glb", "a/pine2.glb")
	runSkill(t, "gen", "mesh", "grid", "-width", "60", "-depth", "60", "-o", "a/ground.glb")
	runSkill(t, "scatter", "a/ground.glb", "-rules", writeSkillFile(t, "recipes/scene/forest.yaml"), "-seed", "4", "-o", "a/forest.glb")
	built["recipes/scene/forest.yaml"] = true
	for _, p := range []string{"recipes/scene/study.scene.yaml", "recipes/scene/camp.scene.yaml", "recipes/present/shot.scene.yaml"} {
		if stdout, _ := runSkill(t, "check", writeSkillFile(t, p), "-shadow-res", "2048"); !strings.HasPrefix(stdout, "ok; checked: ") || strings.Count(stdout, "\n") != 1 {
			t.Errorf("check of %s says more than that it is ok:\n%s", p, stdout)
		}
		built[p] = true
	}
	checkMisplaced(t)

	// The living room, whose pieces take the names of the study's: whole for the picture, and without its lid to look into.
	for _, args := range shellCommands(t, skillFile(t, "recipes/scene/living.sh")) {
		if slices.Contains(args, "-hd") {
			runSkill(t, slices.DeleteFunc(slices.Clone(args), func(w string) bool { return w == "-hd" || w == "-textured" })...)
		}
	}
	built["recipes/scene/living.sh"] = true
	for _, part := range []string{"shell", "lid", "picture"} {
		copyFile("living-"+part+".glb", "a/"+part+".glb")
	}
	living := writeSkillFile(t, "recipes/scene/living.scene.yaml")
	if stdout, _ := runSkill(t, "check", living, "-shadow-res", "2048"); !strings.HasPrefix(stdout, "ok; checked: ") || strings.Count(stdout, "\n") != 1 {
		t.Errorf("check of the living room says more than that it is ok:\n%s", stdout)
	}
	built["recipes/scene/living.scene.yaml"] = true
	for file, args := range map[string][]string{"whole.glb": nil, "open.glb": {"-hide", "lid"}} {
		runSkill(t, append([]string{"export", living, "-o", file}, args...)...)
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if got := bytes.Contains(data, []byte("ceiling_paint")); got != (args == nil) {
			t.Errorf("export %v: has a ceiling: %v", args, got)
		}
	}

	runSkill(t, "gen", "kit", "dungeon", "-map", writeSkillFile(t, "recipes/scene/level.txt"), "-ceiling", "-scene", "level.scene.yaml", "-o", "level.glb")
	built["recipes/scene/level.txt"] = true

	// Rigs and clips, on the coarse sculpts.
	runSkill(t, "rig", "hero.glb", "-voxels", "96", "-fingers", "-o", "rig.glb")
	clips := regexp.MustCompile("Also `(hit [a-z0-9_ ]+)`").FindStringSubmatch(skillFile(t, "recipes/rig-animate.md"))
	if clips == nil {
		t.Fatal("rig-animate.md does not list the clips")
	}
	for _, c := range append(strings.Fields(clips[1]), "idle", "walk", "run", "attack", "jump") {
		runSkill(t, "clip", c, "rig.glb", "-o", "rig.glb")
	}
	// Without the clips' contact sheets, which take the software renderer longer than sculpting the gnome.
	for _, args := range shellCommands(t, skillFile(t, "recipes/character/gnome.sh")) {
		if i := slices.Index(args, "-sheet"); i >= 0 {
			args = slices.Delete(args, i, i+2)
		}
		if args[0] != "sculpt" {
			runSkill(t, args...)
		}
	}
	built["recipes/character/gnome.sh"] = true
	for body, gaits := range map[string][]string{"fox quadruped": {"idle", "walk", "trot", "canter", "gallop"}, "crab hexapod": {"idle", "tripod"}} {
		name, template, _ := strings.Cut(body, " ")
		runSkill(t, "rig", name+".glb", "-template", template, "-o", name+"-rig.glb")
		for _, g := range gaits {
			if template == "quadruped" {
				runSkill(t, "clip", "quadruped", "-gait", g, name+"-rig.glb", "-o", name+"-rig.glb")
			} else {
				runSkill(t, "clip", "creature", "-gait", g, name+"-rig.glb", "-o", name+"-rig.glb")
			}
		}
	}
	// The bird that flies: the edit the recipe makes with sed, without maps.
	spread := regexp.MustCompile(`(?m)^.*perch.*\n`).ReplaceAllString(coarse.ReplaceAllString(skillFile(t, "recipes/creature/jay.sculpt.yaml"), "resolution: 128"), "")
	if err := os.WriteFile("fly.sculpt.yaml", []byte(strings.Replace(spread, "fold: 1", "fold: 0", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	runSkill(t, "sculpt", "fly.sculpt.yaml", "-color-texture", "off", "-o", "fly.glb")
	runSkill(t, "rig", "fly.glb", "-template", "bird", "-o", "fly.glb")
	runSkill(t, "clip", "idle,take-off,flap,glide,land", "fly.glb", "-o", "fly.glb")
	runSkill(t, "clip", "quadruped", "-gait", "gallop", "-travel-speed", "4", "drake.glb", "-o", "drake.glb")
	runSkill(t, "clip", "creature", "-gait", "flap", "drake.glb", "-o", "drake.glb")
	runSkill(t, "clip", "quadruped", "-gait", "walk", "tortoise.glb", "-o", "tortoise.glb")
	runSkill(t, "clip", "layer", "drake.glb", "-clip", "gallop", "-overlay", "flap", "-mask", "LeftWingUpper,RightWingUpper", "-name", "takeoff", "-repeat", "0", "-o", "drake.glb")

	built["recipes/creature/lantern.tween.yaml"] = true
	runSkill(t, "clip", "tween", "lantern.glb", "-spec", writeSkillFile(t, "recipes/creature/lantern.tween.yaml"), "-o", "lantern.glb")

	// limbs.py adds the octopus' joints.
	built["recipes/creature/limbs.py"] = true
	if python, err := exec.LookPath("python3"); err == nil && runtime.GOOS != "windows" {
		if out, err := exec.Command(python, "-I", writeSkillFile(t, "recipes/creature/limbs.py"), "octopus.sculpt.yaml").CombinedOutput(); err != nil {
			t.Fatalf("limbs.py: %v\n%s", err, out)
		}
		runSkill(t, "sculpt", "octopus.sculpt.yaml", "-o", "octopus.glb")
		runSkill(t, "clip", "idle,sway", "octopus.glb", "-o", "octopus.glb")
	}

	// The fire and the pour, on coarse grids and for a few frames.
	runSkill(t, "gen", "mesh", "campfire", "-radius", "0.4", "-o", "logs.glb")
	runSkill(t, "gen", "mesh", "grid", "-width", "12", "-depth", "12", "-o", "ground.glb")
	runSkill(t, "smokesim", "-type", "fire", "-loop", "-frames", "48", "-resolution", "16", "-cell-size", "16", "-o", "fire.png")
	if stdout, _ := runSkill(t, "check", writeSkillFile(t, "recipes/simulate/fire.scene.yaml"), "-shadow-res", "2048"); !strings.HasPrefix(stdout, "ok; checked: ") || strings.Count(stdout, "\n") != 1 {
		t.Errorf("check of the fire says more than that it is ok:\n%s", stdout)
	}
	built["recipes/simulate/fire.scene.yaml"] = true
	if stdout, _ := runSkill(t, "liquidsim", writeSkillFile(t, "recipes/simulate/pour.scene.yaml"), "-resolution", "32", "-frames", "12", "-velocity", "0,-0.7,0", "-scene", "-sheet", "none", "-o", "pour.glb"); !strings.Contains(stdout, "baked 12 frames") {
		t.Errorf("the pour says:\n%s", stdout)
	}
	built["recipes/simulate/pour.scene.yaml"] = true

	for _, p := range files {
		if !built[p] {
			t.Errorf("no test builds the skill's example file %s", filepath.ToSlash(p))
		}
	}
}
