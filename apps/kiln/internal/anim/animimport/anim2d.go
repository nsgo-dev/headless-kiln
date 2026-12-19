package animimport

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// load2D binds the parsed timeline cutscene to a 2D scene (sc.Built2D) through cutscene.TimelineTarget.Scene, where actor clips move objects' x and y, animation clips key 2D properties such as sprite.frame, and camera clips move the scene's 2D camera. It reports a track or clip target the scene lacks as anim-node-missing and a 3D-only track as anim-rejected; whatever else the player refuses is anim-rejected on the clip or track at fault. Animation files are read by the player from the cutscene's root.
func (l *loader) load2D(o Options) (*Clip, []diag.Diagnostic, error) {
	built := l.sc.Built2D
	for ti := range l.c.Tracks {
		tr := &l.c.Tracks[ti]
		tp := loaderr.Path("tracks", ti)
		if tr.Target != "" && tr.Kind != cutscene.TrackCamera {
			l.object2D(tr.Target, loaderr.Join(tp, "target"))
		}
		for ci, cl := range tr.Clips {
			if cl.Action.Is3DOnly() {
				l.errorf(diag.CodeAnimRejected, loaderr.Join(tp, "clips", ci, "action"), tr.Target, "use the 2D actions: hold, pan or follow on camera tracks, walk, drop, patrol or state on actor tracks",
					"action %q is a 3D action, and %s is a 2D scene", cl.Action, l.sc.Path)
			}
			if cl.Target != "" {
				l.object2D(cl.Target, loaderr.Join(tp, "clips", ci, "target"))
			}
		}
	}
	if diag.HasErrors(l.ds) {
		return nil, l.sorted(), nil
	}
	clip := &Clip{
		File: l.file, Data: l.data, Cutscene: *l.c, Root: l.root,
		FPS: o.FPS, Loop: o.Loop, Frames: int(math.Round(time.Duration(l.c.Length).Seconds() * float64(o.FPS))),
		sc: l.sc, aspect: o.Aspect, by: l.by,
	}
	var playerFS fs.FS
	cutsceneRel := filepath.ToSlash(l.file)
	if l.fsys != nil {
		playerFS = l.fsys
		if l.root != "" && l.root != "." {
			if sub, err := fs.Sub(l.fsys, l.root); err == nil {
				playerFS = sub
				cutsceneRel = strings.TrimPrefix(cutsceneRel, l.root+"/")
			}
		}
	} else {
		playerFS = os.DirFS(filepath.FromSlash(l.root))
		if r, err := filepath.Rel(filepath.FromSlash(l.root), l.file); err == nil && !strings.HasPrefix(r, "..") {
			cutsceneRel = filepath.ToSlash(r)
		}
	}
	p, err := cutscene.NewTimelinePlayer(*l.c, cutscene.TimelineTarget{
		Scene:        built,
		FS:           playerFS,
		CutscenePath: cutsceneRel,
	})
	if err != nil {
		l.rejected(err)
		return nil, l.sorted(), nil
	}
	clip.player = p
	return clip, l.sorted(), nil
}

// object2D reports anim-node-missing on field when the 2D scene has no object id.
func (l *loader) object2D(id, field string) {
	if l.sc.Built2D.Objects[id] != nil {
		return
	}
	msg := fmt.Sprintf("no object %q in the scene", id)
	fix := "name an object id from the scene file"
	if slices.Contains(l.sc.Skipped, id) {
		msg = fmt.Sprintf("object %q was left out of the build because it failed", id)
	} else if near := nearest(id, l.sc.Order); near != "" {
		fix = fmt.Sprintf("the nearest id is %q", near)
	}
	l.Report(diag.Error, diag.CodeAnimNodeMissing, field, id, nil, msg, fix)
}

// Is2D reports whether the clip plays on a 2D scene, whose camera is the scene's 2D camera rather than Camera's.
func (c *Clip) Is2D() bool { return c.sc != nil && c.sc.Built2D != nil }
