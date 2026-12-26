package cliassemble2

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

// loadRenderInputs loads the scene at scenePath through -camera, or stages a model file as loadModelScene does, and, with -anim, loads the cutscene, or with ModelClip writes the one that plays the model's clip, and binds it to the built scene at -fps, with -loop. Problems in the files are diagnostics; the error is non-nil only when a file cannot be read, nothing explains why the scene was not built, or the cutscene's length does not fit the frame rate (a usage error).
func LoadRenderInputs(scenePath string, c *clicore.Common) (*climesh.RenderInputs, error) {
	// kiln's other YAML files would only fail the scene schema with every top-level key unknown, which hides the mistake.
	if msg, ok := authoruv.NotSceneMessage(scenePath); ok {
		return nil, clicore.Usagef("%s", msg)
	}
	if scenefbx.IsScene2DFile(scenePath) {
		return nil, clicore.Usagef("%s is a 2D scene; kiln render, frames, inspect and check take 2D scenes, and the other commands 3D ones", scenePath)
	}
	var (
		sc  *sceneclothedit1.Scene
		ds  []diag.Diagnostic
		use climesh.BuildCacheUse
		err error
	)
	if clispatial.IsModelFile(scenePath) {
		if c.AssetRoot != "" {
			return nil, clicore.Usagef("-asset-root requires a 3D scene")
		}
		if sc, ds, use, err = LoadModelScene(scenePath, c.Camera, float32(c.Size.W)/float32(c.Size.H), c.Vars); err != nil {
			return nil, err
		}
	} else {
		sc, ds, err = climesh.LoadProjectScene(scenePath, c.Camera, c.AssetRoot)
		if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
			return nil, err
		}
		if err != nil && !diag.HasErrors(ds) {
			return nil, err
		}
	}
	in := &climesh.RenderInputs{Sc: sc, Ds: ds, BuildCache: use}
	if (c.Anim == "" && c.ModelClip == nil) || sc == nil {
		return in, nil
	}
	name, opts := c.Anim, animimport.Options{FPS: c.Fps, Loop: c.Loop, Aspect: float32(c.Size.W) / float32(c.Size.H)}
	var (
		clip *animimport.Clip
		ads  []diag.Diagnostic
	)
	if name != "" {
		if _, serr := os.Stat(name); errors.Is(serr, fs.ErrNotExist) {
			if hint := clipHint(scenePath, sc, name); hint != "" {
				return nil, clicore.Usagef("-anim takes a cutscene file, and there is no %s; %s", name, hint)
			}
		}
		clip, ads, err = animimport.Load(name, sc, opts)
	} else {
		var played string
		if played, clip, ads, err = LoadModelClip(scenePath, sc, *c.ModelClip, opts); err != nil {
			return nil, err
		}
		name = fmt.Sprintf("clip %q of %s", played, scenePath)
	}
	if err != nil {
		return nil, err
	}
	in.Clip = clip
	in.AnimFailed = diag.HasErrors(ads)
	in.Ds = append(in.Ds, ads...)
	diag.Sort(in.Ds)
	if clip != nil {
		length := clip.Length()
		switch {
		case clip.Frames < 1:
			return nil, clicore.Usagef("%s is %v long, less than one frame at -fps %d", name, length, c.Fps)
		case c.Loop && !clip.FramesExact():
			return nil, clicore.Usagef("-loop needs a length that is a whole number of frames: %s is %v long, %.4g frames at -fps %d; change its length or -fps", name, length, length.Seconds()*float64(c.Fps), c.Fps)
		}
	}
	return in, nil
}

// LoadModelClip binds one clip of the model at path, loaded as sc, to its scene as a cutscene does: the clip selector names by name or 0-based index, or the model's only one when it is empty. It returns the clip's name with it.
func LoadModelClip(path string, sc *sceneclothedit1.Scene, selector string, o animimport.Options) (string, *animimport.Clip, []diag.Diagnostic, error) {
	name, data, err := modelClipCutscene(path, sc, selector)
	if err != nil {
		return "", nil, nil, err
	}
	clip, ds, err := animimport.LoadBytes(filepath.Join(filepath.Dir(path), clicore.SceneBase(path)+".cutscene.yaml"), data, sc, o)
	for i := range ds {
		// The cutscene is written here, so the model is the file to change.
		ds[i].File, ds[i].Line, ds[i].Column = path, 0, 0
	}
	return name, clip, ds, err
}

// ModelClipName returns the name LoadModelClip gives the clip selector names.
func ModelClipName(path string, sc *sceneclothedit1.Scene, selector string) (string, error) {
	name, _, err := modelClipCutscene(path, sc, selector)
	return name, err
}

// ModelClipNames lists the clips of the models in sc by the names -clip takes, an unnamed one by its index.
func ModelClipNames(sc *sceneclothedit1.Scene) []string {
	var names []string
	if sc == nil || sc.Built == nil {
		return nil
	}
	for _, id := range slices.Sorted(maps.Keys(sc.Built.Models)) {
		if doc := sc.Built.Models[id].Doc; doc != nil {
			for i, a := range doc.Animations {
				if a.Name == "" {
					names = append(names, strconv.Itoa(i))
				} else {
					names = append(names, a.Name)
				}
			}
		}
	}
	return names
}

// NoAnimError is the usage error of -t given without -anim to a command that draws the scene or model at path at one moment. For a model it names the clips it holds and the commands that show them.
func NoAnimError(path string) error {
	if clispatial.IsModelFile(path) {
		if sc, _, err := climesh.LoadMeshInput(path); err == nil {
			if hint := clipHint(path, sc, ""); hint != "" {
				return clicore.Usagef("-t needs -anim, a cutscene file; %s", hint)
			}
		}
	}
	return clicore.Usagef("-t needs -anim: without an animation nothing moves")
}

// clipHint names the clips of the model at path, loaded as sc, and the commands that show the one called want, or the first; it is empty for a scene or a model without clips.
func clipHint(path string, sc *sceneclothedit1.Scene, want string) string {
	names := ModelClipNames(sc)
	if !clispatial.IsModelFile(path) || len(names) == 0 {
		return ""
	}
	clip := names[0]
	if slices.Contains(names, want) {
		clip = want
	}
	return fmt.Sprintf("%s holds the clips %s: kiln frames -clip %s %s renders one, and kiln pose bake -clip %s -t <seconds> -o pose.glb %s writes the model as it stands at one moment", path, strings.Join(names, ", "), clip, path, clip, path)
}

// modelClipCutscene writes a cutscene that plays one clip of the model at path, loaded as sc, once from start to end: the clip selector names, or the only one without a selector. It returns the clip's name with it.
func modelClipCutscene(path string, sc *sceneclothedit1.Scene, selector string) (string, []byte, error) {
	for _, id := range slices.Sorted(maps.Keys(sc.Built.Models)) {
		doc := sc.Built.Models[id].Doc
		if doc == nil {
			continue
		}
		i, err := animcore.OneClip(doc, selector)
		if err != nil {
			return "", nil, clicore.Usagef("%s: %v", path, err)
		}
		if i < 0 {
			break
		}
		clip := doc.Animations[i].Name
		if clip == "" {
			// gltfClip finds a clip by its name.
			clip = fmt.Sprintf("animation%d", i)
			doc.Animations[i].Name = clip
		}
		seconds, _ := scenecore5.GLTFClipDuration(sc.Built, clip)
		if seconds <= 0 {
			return "", nil, clicore.Usagef("%s: clip %q holds a single pose, so it has no frames to render", path, clip)
		}
		length := strconv.FormatFloat(seconds, 'f', -1, 64) + "s"
		return clip, fmt.Appendf(nil, "version: 2\nkind: timeline\nscene: %q\nlength: %s\ntracks:\n  - id: clip\n    kind: animation\n    target: %q\n    clips:\n      - {start: 0s, duration: %s, gltfClip: %q}\n", filepath.Base(path), length, id, length, clip), nil
	}
	return "", nil, clicore.Usagef("%s has no animation clip to play; -anim plays a cutscene", path)
}

// finish ends a command that writes a document: it sets r.OK, then with -json writes doc, whose embedded result is r, to stdout, and without it writes the warnings and errors to stderr, one line each; r.Error goes to stderr either way. It returns errReported when any diagnostic is an error or r.Error is set.
func (a *App) Finish(asJSON bool, doc any, r *clicore.JSONResult) error {
	if a.OnResult != nil {
		a.OnResult(r)
	}
	return a.KitIO().Finish(asJSON, doc, r)
}

// Fail ends a command that failed with err, as clikit.IO.Fail does.
func (a *App) Fail(asJSON bool, doc any, r *clicore.JSONResult, err error) error {
	if a.OnResult != nil && !clikit.IsUsage(err) {
		r.Error = err.Error()
		a.OnResult(r)
	}
	return a.KitIO().Fail(asJSON, doc, r, err)
}
