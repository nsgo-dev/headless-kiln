package spritestates

import (
	"fmt"
	"slices"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/animclip"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

// SimDuration is how long Simulate plays its script.
const SimDuration = 11 * time.Second

// Script is the input Simulate plays at 60 steps a second, through NSGo Game's animclip.InputDriver: rest, walk at between walk and run, run and jump, rest, a double attack press, damage, crouch, dash, a climb and death, each pulse only reaching the states that read it.
func Script(walk, run float64) []animclip.ScriptStep {
	ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
	return []animclip.ScriptStep{
		{At: ms(500), Duration: ms(1000), MoveX: (walk + run) / 2},
		{At: ms(1500), Duration: ms(2000), MoveX: 1},
		{At: ms(2000), Jump: true},
		{At: ms(4000), Attack: true},
		{At: ms(4100), Attack: true},
		{At: ms(5500), Hurt: true},
		{At: ms(6500), Duration: ms(700), Bools: map[string]bool{ParamCrouch: true}},
		{At: ms(7200), Bools: map[string]bool{ParamCrouch: false}},
		{At: ms(7700), Triggers: []string{ParamDash}},
		{At: ms(8500), Duration: ms(700), Bools: map[string]bool{ParamClimbing: true}},
		{At: ms(9200), Bools: map[string]bool{ParamClimbing: false}},
		{At: ms(10000), Bools: map[string]bool{ParamDead: true}},
	}
}

// Simulate plays Script through res's state machine with its clips by clip reference, headless and deterministic, and reports as stuck the mapped states other than die's that NSGo Game's simulation finds stuck at the end of their clip, and a one-shot role's state the run ends in.
func Simulate(res *Result, clips map[string]*resource.Animation) (*animclip.SimulationReport, []diag.Diagnostic, error) {
	rep, err := animclip.SimulateStateMachine(res.Doc, animclip.ClipMap(clips), nil, nil, animclip.SimulationOptions{Duration: SimDuration, Rate: 60, Script: Script(res.Walk, res.Run)})
	if err != nil {
		return nil, nil, err
	}
	last := rep.Trace[len(rep.Trace)-1]
	var ds []diag.Diagnostic
	for _, s := range res.States {
		if s.Role == "" || s.Role == RoleDie || !slices.Contains(rep.VisitedStates, s.Name) {
			continue
		}
		if !slices.Contains(rep.StuckStates, s.Name) && (s.Name != last || !slices.Contains(oneShot, s.Role)) {
			continue
		}
		ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: CodeStuck, Stage: diag.StageAnim, Field: "tags." + s.Name, Message: fmt.Sprintf("the scripted run entered %q (%s) and never left it", s.Name, s.Role), Fix: "play the tag once (a repeat count in Aseprite, or loop: false in the states map), or give the state a way out in the written file"})
	}
	return rep, ds, nil
}
