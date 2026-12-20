package clidraw

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritestates"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/animclip"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"
)

// AsepriteStatesResult is what aseprite import -states wrote: the state machine, the clip of each tag beside it, and the scripted run of -states-sim.
type AsepriteStatesResult struct {
	File string `json:"file"`
	// Root is the project directory the clip references are relative to: the nearest one up with a game.yaml, nsgo.yaml or go.mod, else the state machine's.
	Root  string   `json:"root"`
	Clips []string `json:"clips"`
	*spritestates.Result
	Sim *animclip.SimulationReport `json:"sim,omitempty"`
}

// checkStatesFlags refuses -states flags that cannot work together, before anything is written, and reads the states map.
func checkStatesFlags(states, statesMap string, sim, split bool) (*spritestates.Map, error) {
	if states == "" {
		switch {
		case statesMap != "":
			return nil, clicore.Usagef("-states-map needs -states")
		case sim:
			return nil, clicore.Usagef("-states-sim needs -states")
		}
		return nil, nil
	}
	if l := strings.ToLower(states); !strings.HasSuffix(l, ".states.yaml") && !strings.HasSuffix(l, ".states.yml") {
		return nil, clicore.Usagef("-states %s: name the state machine <name>.states.yaml, as NSGo Game's game check finds it", states)
	}
	if split {
		return nil, clicore.Usagef("-states cannot be used with -split-layers, which repeats every tag per layer; import the layers together")
	}
	if statesMap == "" {
		return &spritestates.Map{}, nil
	}
	data, err := os.ReadFile(statesMap)
	if err != nil {
		return nil, err
	}
	return spritestates.ParseMap(statesMap, data)
}

// writeAsepriteStates writes one <states>_<tag>.animation.yaml clip per tag of the atlas, as NSGo Game's animclip.FromAsepriteTag plays it, and the state machine naming them, then plays -states-sim's script through it.
func writeAsepriteStates(in, states string, at *spritesheet.Atlas, m *spritestates.Map, sim bool) (*AsepriteStatesResult, error) {
	atlas, err := nsgoAtlas(at)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(states)
	base := filepath.Base(states)
	if i := strings.Index(strings.ToLower(base), ".states."); i >= 0 {
		base = base[:i]
	}
	root, err := projectRoot(dir)
	if err != nil {
		return nil, err
	}
	res := &AsepriteStatesResult{File: states, Root: root}
	clips := map[string]*resource.Animation{}
	var tags []spritestates.Tag
	var files [][2]string
	used := map[string]bool{}
	for _, t := range at.Tags {
		clip, err := animclip.FromAsepriteTag(atlas, t.Name)
		if err != nil {
			return nil, fmt.Errorf("%s: tag %q: %w", in, t.Name, err)
		}
		stem := base + "_" + fileSlug(t.Name)
		name := stem + ".animation.yaml"
		for n := 2; used[strings.ToLower(name)]; n++ {
			name = fmt.Sprintf("%s_%d.animation.yaml", stem, n)
		}
		used[strings.ToLower(name)] = true
		path := filepath.Join(dir, name)
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		ref, err := filepath.Rel(root, abs)
		if err != nil {
			return nil, err
		}
		ref = filepath.ToSlash(ref)
		data, err := resource.Encode(clip)
		if err != nil {
			return nil, fmt.Errorf("%s: tag %q: %w", in, t.Name, err)
		}
		clips[ref] = clip
		tags = append(tags, spritestates.Tag{Name: t.Name, Clip: ref, Loop: clip.Loop})
		files = append(files, [2]string{path, string(data)})
	}
	name := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
	built, err := spritestates.Build(name, tags, m)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", in, err)
	}
	for i := range built.Diagnostics {
		built.Diagnostics[i].File = in
	}
	res.Result = built
	enc, err := animclip.EncodeStateMachine(built.Doc)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	for _, f := range files {
		if err := mediaexr.WriteFile(f[0], []byte(f[1])); err != nil {
			return nil, err
		}
		res.Clips = append(res.Clips, f[0])
	}
	if err := mediaexr.WriteFile(states, enc); err != nil {
		return nil, err
	}
	if sim {
		rep, ds, err := spritestates.Simulate(built, clips)
		if err != nil {
			return nil, err
		}
		for i := range ds {
			ds[i].File = in
		}
		res.Sim = rep
		built.Diagnostics = append(built.Diagnostics, ds...)
		diag.Sort(built.Diagnostics)
	}
	return res, nil
}

// nsgoAtlas reads at as NSGo Game's sprite.LoadAtlas reads its TexturePacker JSON, without its image.
func nsgoAtlas(at *spritesheet.Atlas) (*sprite.Atlas, error) {
	tp, err := spritesheet.Encode(at, spritesheet.FormatTexturePacker)
	if err != nil {
		return nil, err
	}
	return sprite.LoadAtlas(core.ImageSource{}, tp)
}

// AsepriteSceneResult is what aseprite import -scene wrote: the scene, its one object, the atlas name and frame its sprite shows, and the state machine its animator plays, as the scene names them.
type AsepriteSceneResult struct {
	File   string `json:"file"`
	Object string `json:"object"`
	Atlas  string `json:"atlas"`
	Frame  string `json:"frame"`
	States string `json:"states"`
}

// checkSceneFlag refuses a -scene that NSGo Game could not play, before anything is written: one without -states, an atlas it cannot read, or a scene, atlas and state machine that are not all in one project, which is where the scene's references are resolved from.
func checkSceneFlag(scene, states, atlas, atlasFormat string) error {
	if scene == "" {
		return nil
	}
	if states == "" {
		return clicore.Usagef("-scene needs -states, the state machine its animator plays")
	}
	if l := strings.ToLower(scene); !strings.HasSuffix(l, ".scene.yaml") && !strings.HasSuffix(l, ".scene.yml") {
		return clicore.Usagef("-scene %s: name the scene <name>.scene.yaml, as NSGo Game's game check finds it", scene)
	}
	if atlasFormat != spritesheet.FormatTexturePacker {
		return clicore.Usagef("-scene needs -atlas-format texturepacker, the atlas JSON NSGo Game reads")
	}
	if !strings.EqualFold(filepath.Ext(atlas), ".json") {
		return clicore.Usagef("-scene: the atlas %s must end in .json for NSGo Game to find it", atlas)
	}
	root, err := projectRoot(filepath.Dir(states))
	if err != nil {
		return err
	}
	var ref string
	for _, p := range []string{scene, atlas} {
		if ref, err = projectRef(root, p); err != nil {
			return err
		}
		r, err := projectRoot(filepath.Dir(p))
		if err != nil {
			return err
		}
		if ref == ".." || strings.HasPrefix(ref, "../") || r != root && isProjectDir(r) {
			return clicore.Usagef("-scene: %s is not in the project %s of the state machine %s; write the scene, the atlas (-o) and the state machine into one project", p, root, states)
		}
	}
	// NSGo Game's project walk for atlases skips these directories (nsgo-game v0.7.0 pkg/project/resolver.go:27).
	for _, part := range strings.Split(path.Dir(ref), "/") {
		if part != "." && (strings.HasPrefix(part, ".") || strings.HasPrefix(part, "_") || part == "testdata") {
			return clicore.Usagef("-scene: NSGo Game does not look for atlases in %s, so it would not find %s; write the atlas (-o) elsewhere in the project", part, atlas)
		}
	}
	return nil
}

// writeAsepriteScene writes the -scene file, named name after the Aseprite file: one object of that name, as a file name, whose sprite shows the first frame of the machine's entry state from the atlas at atlasPath, named by its path from the project root, and whose animator plays the state machine st wrote.
func writeAsepriteScene(scene, atlasPath, name string, at *spritesheet.Atlas, st *AsepriteStatesResult) (*AsepriteSceneResult, error) {
	atlas, err := nsgoAtlas(at)
	if err != nil {
		return nil, err
	}
	// Every state is named after its tag, so the entry's first frame is its tag's.
	anim, ok := atlas.Animations[st.Entry]
	if !ok || len(anim.Frames) == 0 {
		return nil, fmt.Errorf("the entry state %q has no tag in the atlas", st.Entry)
	}
	atlasRef, err := projectRef(st.Root, atlasPath)
	if err != nil {
		return nil, err
	}
	statesRef, err := projectRef(st.Root, st.File)
	if err != nil {
		return nil, err
	}
	res := &AsepriteSceneResult{File: scene, Object: fileSlug(name), Atlas: strings.TrimSuffix(atlasRef, path.Ext(atlasRef)), Frame: anim.Frames[0].Frame.Name, States: statesRef}
	data, err := spritestates.EncodeScene(name, res.Object, res.Atlas, anim.Frames[0].Frame, res.States)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(scene), 0o755); err != nil {
		return nil, err
	}
	if err := mediaexr.WriteFile(scene, data); err != nil {
		return nil, err
	}
	return res, nil
}

// projectRef returns file's slash-separated path from the project directory root.
func projectRef(root, file string) (string, error) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

// isProjectDir reports whether dir holds a game.yaml, nsgo.yaml or go.mod, which makes it a project of its own.
func isProjectDir(dir string) bool {
	for _, f := range []string{project.FileName, project.NSGoFileName, "go.mod"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			return true
		}
	}
	return false
}

// projectRoot returns the nearest directory from dir up holding a game.yaml, nsgo.yaml or go.mod, which NSGo Game resolves clip references from, else dir itself, absolute.
func projectRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for d := abs; ; {
		for _, f := range []string{project.FileName, project.NSGoFileName, "go.mod"} {
			if _, err := os.Stat(filepath.Join(d, f)); err == nil {
				return d, nil
			}
		}
		up := filepath.Dir(d)
		if up == d {
			return abs, nil
		}
		d = up
	}
}

// fileSlug lowercases a tag's name for a file name, every run of other characters than letters and digits one underscore.
func fileSlug(s string) string {
	var b strings.Builder
	sep := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if sep && b.Len() > 0 {
				b.WriteByte('_')
			}
			sep = false
			b.WriteRune(r)
			continue
		}
		sep = true
	}
	if b.Len() == 0 {
		return "tag"
	}
	return b.String()
}

// statesSummary is the text report's lines about -states.
func statesSummary(r *AsepriteStatesResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "  %s: %d states from entry %s, %d transitions, %d parameters", r.File, len(r.States), r.Entry, len(r.Transitions), len(r.Params))
	if len(r.Unmapped) > 0 {
		fmt.Fprintf(&b, ", unmapped %s", strings.Join(r.Unmapped, ", "))
	}
	b.WriteByte('\n')
	for _, c := range r.Clips {
		fmt.Fprintf(&b, "  %s\n", c)
	}
	if r.Sim != nil {
		fmt.Fprintf(&b, "  scripted run: %s", strings.Join(r.Sim.Trace, " > "))
		if len(r.Sim.UnvisitedStates) > 0 {
			fmt.Fprintf(&b, " (not visited: %s)", strings.Join(r.Sim.UnvisitedStates, ", "))
		}
		b.WriteByte('\n')
	}
	return b.String()
}
