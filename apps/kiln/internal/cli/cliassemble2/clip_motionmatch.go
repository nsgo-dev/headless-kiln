package cliassemble2

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

type motionMatchFlags struct {
	clips string
	from  string
	at    float64
	to    string
	top   int
	db    string
}

func (f *motionMatchFlags) Register(fs *flag.FlagSet) {
	fs.StringVar(&f.clips, "clips", "all", "database: comma-separated clip `names` or 0-based indices to index, or all; depenetrate, physics: the clips to correct, or all; blend2d: weighted clip:weight pairs (2-4 clips), e.g. walk_fwd:0.5,walk_left:0.5")
	fs.StringVar(&f.from, "from", "", "search: source clip `name` or 0-based index to transition out of; turn, start: the standing pose, idle (default) or idle_alt; stop: the gait it stops from, walk (default) or run")
	fs.Float64Var(&f.at, "at", 0, "search: query time in `seconds` within -from")
	fs.StringVar(&f.to, "to", "all", "search: target clip `name` or 0-based index, comma-separated for several, or all; start: the gait it sets off into, walk (default) or run; stop: the standing pose, idle (default) or idle_alt")
	fs.IntVar(&f.top, "top", 5, "search: number of lowest-cost transition `frames` to return")
	fs.StringVar(&f.db, "db", "", "search: optional pre-built Motion Matching database JSON `file` from clip database")
}

func (f *motionMatchFlags) Run(a *App, op, in, out, mapFile string, fps int, asJSON bool) error {
	if !strings.EqualFold(filepath.Ext(in), ".glb") {
		return clicore.Usagef("%q must be a .glb rig file", in)
	}
	if fps < 1 || fps > 240 {
		return clicore.Usagef("-fps must be 1 to 240, got %d", fps)
	}
	if op == animclipedit.ClipDatabase {
		if out == "" {
			out = strings.TrimSuffix(in, filepath.Ext(in)) + ".motiondb.json"
		}
		if !strings.EqualFold(filepath.Ext(out), ".json") {
			return clicore.Usagef("clip database: -o %q must end with .json", out)
		}
	} else {
		if strings.TrimSpace(f.from) == "" {
			return clicore.Usagef("clip search needs -from, the source clip name")
		}
		if math.IsNaN(f.at) || math.IsInf(f.at, 0) || f.at < 0 {
			return clicore.Usagef("clip search: -at must be finite and nonnegative, got %g", f.at)
		}
		if f.top < 1 {
			return clicore.Usagef("clip search: -top must be at least 1, got %d", f.top)
		}
	}

	doc := clispatial.ClipResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clip"}, Op: op, Input: in}
	fail := func(err error) error {
		return a.Fail(asJSON, &doc, &doc.JSONResult, err)
	}

	bm, d, err := clispatial.LoadBoneMap(mapFile)
	if d != nil {
		doc.Diagnostics = append(doc.Diagnostics, *d)
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	if err != nil {
		return fail(err)
	}
	glb, err := os.ReadFile(in)
	if err != nil {
		return fail(err)
	}
	model, err := modelfile.Load(glb, nil)
	if err != nil {
		return fail(fmt.Errorf("load %s: %w", in, err))
	}

	if op == animclipedit.ClipDatabase {
		db, rep, err := animrootmotion.BuildMotionDatabase(model, animclipedit.MotionDatabaseOptions{
			Clips: clicore.SplitClipList(f.clips),
			FPS:   fps,
			Map:   bm,
		})
		if err != nil {
			return fail(err)
		}
		raw, err := json.MarshalIndent(db, "", "  ")
		if err != nil {
			return fail(fmt.Errorf("marshal database: %w", err))
		}
		raw = append(raw, '\n')
		if err := mediaexr.WriteFile(out, raw); err != nil {
			return fail(err)
		}
		doc.Output = out
		doc.MotionDB = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (database: %d clips, %d frames @ %d fps, %d features)\n",
				out, len(rep.Clips), rep.TotalFrames, rep.FPS, rep.FeatureDim)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}

	var prebuilt *animclipedit.MotionDatabase
	if f.db != "" {
		raw, err := os.ReadFile(f.db)
		if err != nil {
			return fail(err)
		}
		var loaded animclipedit.MotionDatabase
		if err := json.Unmarshal(raw, &loaded); err != nil {
			return fail(fmt.Errorf("load database %s: %w", f.db, err))
		}
		prebuilt = &loaded
	}

	rep, err := animrootmotion.SearchMotionTransitions(model, animclipedit.MotionSearchOptions{
		FromClip: f.from,
		At:       f.at,
		ToClips:  clicore.SplitClipList(f.to),
		Top:      f.top,
		FPS:      fps,
		Map:      bm,
		Database: prebuilt,
	})
	if err != nil {
		return fail(err)
	}
	doc.MotionSearch = &rep
	if !asJSON {
		fmt.Fprintf(a.Stdout, "from %s@%.4gs -> %s (%d candidates @ %d fps):\n",
			rep.FromClip, rep.At, strings.Join(rep.ToClips, ","), rep.CandidateCount, rep.FPS)
		for i, m := range rep.Matches {
			fmt.Fprintf(a.Stdout, "  #%d  %s  frame=%d  time=%.4gs  cost=%.4f  (pose=%.4f, vel=%.4f, traj=%.4f, contactMatch=%v)\n",
				i+1, m.Clip, m.Frame, m.Time, m.Cost, m.PoseCost, m.VelCost, m.TrajCost, m.ContactMatch)
		}
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}
