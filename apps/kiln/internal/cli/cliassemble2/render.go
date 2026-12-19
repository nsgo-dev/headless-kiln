package cliassemble2

import (
	"errors"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

// loadRenderInputs loads the scene at scenePath through -camera, or stages a model file as loadModelScene does, and, with -anim, loads the cutscene and binds it to the built scene at -fps, with -loop. Problems in the files are diagnostics; the error is non-nil only when a file cannot be read, nothing explains why the scene was not built, or the cutscene's length does not fit the frame rate (a usage error).
func LoadRenderInputs(scenePath string, c *clicore.Common) (*climesh.RenderInputs, error) {
	// kiln's other YAML files would only fail the scene schema with every top-level key unknown, which hides the mistake.
	for _, f := range []struct{ suffix, what, fix string }{
		{".cutscene.yaml", "a cutscene", "pass it with -anim and the scene its scene field names as the argument"},
		{".animation.yaml", "an animation clip", "play it from an animation track of a cutscene passed with -anim, and pass the scene as the argument"},
		{".material.yaml", "a material", "name it in an object's material: in a scene and pass the scene"},
	} {
		if strings.HasSuffix(strings.ToLower(scenePath), f.suffix) {
			return nil, clicore.Usagef("%q is %s, not a scene: %s", scenePath, f.what, f.fix)
		}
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
	if c.Anim == "" || sc == nil {
		return in, nil
	}
	clip, ads, err := animimport.Load(c.Anim, sc, animimport.Options{FPS: c.Fps, Loop: c.Loop, Aspect: float32(c.Size.W) / float32(c.Size.H)})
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
			return nil, clicore.Usagef("%s is %v long, less than one frame at -fps %d", c.Anim, length, c.Fps)
		case c.Loop && !clip.FramesExact():
			return nil, clicore.Usagef("-loop needs a length that is a whole number of frames: %s is %v long, %.4g frames at -fps %d; change its length or -fps", c.Anim, length, length.Seconds()*float64(c.Fps), c.Fps)
		}
	}
	return in, nil
}

// finish ends a command that writes a document: it sets r.OK, then with -json writes doc, whose embedded result is r, to stdout, and without it writes the warnings and errors to stderr, one line each; r.Error goes to stderr either way. It returns errReported when any diagnostic is an error or r.Error is set.
func (a *App) Finish(asJSON bool, doc any, r *clicore.JSONResult) error {
	if a.OnResult != nil {
		a.OnResult(r)
	}
	return a.KitIO().Finish(asJSON, doc, r)
}
