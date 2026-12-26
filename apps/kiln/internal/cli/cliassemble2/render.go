package cliassemble2

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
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
		clip, ads, err = animimport.Load(name, sc, opts)
	} else {
		var data []byte
		if name, data, err = modelClipCutscene(scenePath, sc, *c.ModelClip); err != nil {
			return nil, err
		}
		clip, ads, err = animimport.LoadBytes(filepath.Join(filepath.Dir(scenePath), clicore.SceneBase(scenePath)+".cutscene.yaml"), data, sc, opts)
		for i := range ads {
			// The cutscene is written here, so the model is the file to change.
			ads[i].File, ads[i].Line, ads[i].Column = scenePath, 0, 0
		}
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

// modelClipCutscene writes a cutscene that plays one clip of the model at path, loaded as sc, once from start to end: the clip selector names, or the only one without a selector. It returns what messages call the clip with it.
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
		return fmt.Sprintf("clip %q of %s", clip, path), fmt.Appendf(nil, "version: 2\nkind: timeline\nscene: %q\nlength: %s\ntracks:\n  - id: clip\n    kind: animation\n    target: %q\n    clips:\n      - {start: 0s, duration: %s, gltfClip: %q}\n", filepath.Base(path), length, id, length, clip), nil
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
