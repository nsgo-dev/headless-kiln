package spritestates

import (
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/animclip"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

func tagsOf(loops map[string]bool, names ...string) []Tag {
	out := make([]Tag, len(names))
	for i, n := range names {
		loop, ok := loops[n]
		if !ok {
			loop = true
		}
		out[i] = Tag{Name: n, Clip: "anim/hero_" + strings.ToLower(n) + ".animation.yaml", Loop: loop}
	}
	return out
}

func transition(r *Result, from, to string) *Transition {
	for i, t := range r.Transitions {
		if t.From == from && t.To == to {
			return &r.Transitions[i]
		}
	}
	return nil
}

func codes(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Code)
	}
	return out
}

// TestGuessRole maps tag names ignoring case and separators, and numbers attack combos.
func TestGuessRole(t *testing.T) {
	for name, want := range map[string]string{
		"Idle": RoleIdle, "WALK": RoleWalk, "run": RoleRun, "Jump Start": RoleJump, "jump_start": RoleJump, "jump-start": RoleJump,
		"Fall": RoleFall, "landing": RoleLand, "Hit": RoleHurt, "hurt": RoleHurt, "Death": RoleDie, "die": RoleDie,
		"crouch": RoleCrouch, "Dash": RoleDash, "climb": RoleClimb, "attack": RoleAttack, "Attack_2": RoleAttack, "taunt": "", "idle2": "",
	} {
		if got, _ := GuessRole(name); got != want {
			t.Errorf("GuessRole(%q) = %q, want %q", name, got, want)
		}
	}
	if _, n := GuessRole("Attack 3"); n != 3 {
		t.Errorf("Attack 3 is combo %d", n)
	}
}

// TestBuildPlatformer builds every role and checks the transitions a platformer needs, the parameters they read, the one-shot override, validation and a round trip through NSGo Game's parser.
func TestBuildPlatformer(t *testing.T) {
	tags := tagsOf(map[string]bool{"attack1": false, "Attack2": false, "hurt": false, "die": false}, "Idle", "walk", "run", "jump", "fall", "land", "Attack2", "attack1", "hurt", "die", "crouch", "dash", "climb", "Taunt")
	r, err := Build("hero", tags, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Entry != "Idle" || !reflect.DeepEqual(r.Unmapped, []string{"Taunt"}) {
		t.Fatalf("entry %q unmapped %v", r.Entry, r.Unmapped)
	}
	var params []string
	for _, p := range r.Params {
		params = append(params, p.Name)
	}
	if want := []string{"move.x", "velocity.y", "on_floor", "jump", "attack", "hurt", "dead", "crouch", "dash", "climb"}; !reflect.DeepEqual(params, want) {
		t.Errorf("params %v, want %v", params, want)
	}
	for _, c := range []struct{ from, to, when string }{
		{"Idle", "walk", "|move.x| > 0.1 && |move.x| <= 0.6"},
		{"Idle", "run", "|move.x| > 0.6"},
		{"walk", "Idle", "|move.x| <= 0.1"},
		{"run", "walk", "|move.x| > 0.1 && |move.x| <= 0.6"},
		{"Idle", "jump", "jump && on_floor"},
		{"jump", "fall", "velocity.y > 0"},
		{"fall", "land", "on_floor"},
		{"Idle", "attack1", "attack"},
		{"attack1", "Attack2", "attack"},
		{"*", "die", "dead"},
		{"*", "hurt", "hurt && !dead"},
		{"crouch", "Idle", "!crouch && |move.x| <= 0.1"},
		{"climb", "fall", "!climb && !on_floor"},
	} {
		tr := transition(r, c.from, c.to)
		if tr == nil || tr.When != c.when || tr.OnEnd {
			t.Errorf("%s -> %s: %+v, want when %q", c.from, c.to, tr, c.when)
		}
	}
	for _, from := range []string{"attack1", "Attack2", "hurt", "dash", "land"} {
		if tr := transition(r, from, "Idle"); tr == nil || !tr.OnEnd || tr.When != "|move.x| <= 0.1" {
			t.Errorf("%s -> Idle: %+v, want onEnd at rest", from, tr)
		}
		if tr := transition(r, from, "fall"); tr == nil || !tr.OnEnd || tr.When != "!on_floor" {
			t.Errorf("%s -> fall: %+v, want onEnd in the air", from, tr)
		}
	}
	for _, tr := range r.Transitions {
		if tr.From == "die" || tr.From == "Taunt" {
			t.Errorf("%s has a way out: %+v", tr.From, tr)
		}
	}
	if r.Transitions[0].To != "die" || r.Transitions[1].To != "hurt" {
		t.Errorf("death and damage do not come first: %+v", r.Transitions[:2])
	}

	// land loops in Aseprite but must end: its state plays once, and says so.
	land := r.Doc.State("land")
	if land.Loop == nil || *land.Loop || r.Doc.State("Idle").Loop != nil {
		t.Errorf("land loop %v, idle loop %v", land.Loop, r.Doc.State("Idle").Loop)
	}
	if got := codes(r.Diagnostics); !reflect.DeepEqual(got, []string{CodeOneShot, CodeOneShot, CodeUnmappedTag}) {
		t.Errorf("diagnostics %v", got)
	}

	data, err := animclip.EncodeStateMachine(r.Doc)
	if err != nil {
		t.Fatal(err)
	}
	back, err := animclip.ParseStateMachine(data)
	if err != nil {
		t.Fatal(err)
	}
	again, err := animclip.EncodeStateMachine(back)
	if err != nil || string(again) != string(data) {
		t.Fatalf("round trip changed the file (%v):\n%s\n---\n%s", err, data, again)
	}
	if unused := back.UnusedParameters(); len(unused) != 0 {
		t.Errorf("unused parameters %v", unused)
	}
	r2, _ := Build("hero", tags, nil)
	if d2, _ := animclip.EncodeStateMachine(r2.Doc); string(d2) != string(data) {
		t.Error("a second build wrote different bytes")
	}
}

// TestBuildPartial declares only what the tags need: a walk-and-run-only sprite gets one speed parameter and starts walking, warning there is no idle.
func TestBuildPartial(t *testing.T) {
	r, err := Build("slime", tagsOf(nil, "Walk", "Run"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Entry != "Walk" || len(r.Params) != 1 || r.Params[0].Name != "move.x" {
		t.Fatalf("entry %q params %+v", r.Entry, r.Params)
	}
	if tr := transition(r, "Walk", "Run"); tr == nil || tr.When != "|move.x| > 0.6" {
		t.Errorf("Walk -> Run %+v", tr)
	}
	if got := codes(r.Diagnostics); !reflect.DeepEqual(got, []string{CodeNoIdle}) {
		t.Errorf("diagnostics %v", got)
	}

	// Only idle and attack: attack returns to idle when its clip ends, with no condition.
	r, err = Build("box", tagsOf(map[string]bool{"attack": false}, "idle", "attack"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if tr := transition(r, "attack", "idle"); tr == nil || !tr.OnEnd || tr.When != "" {
		t.Errorf("attack -> idle %+v", tr)
	}
	if len(r.Params) != 1 || r.Params[0].Name != "attack" || r.Params[0].Type != "trigger" {
		t.Errorf("params %+v", r.Params)
	}

	// A file of unknown tags is valid: states without transitions.
	r, err = Build("fx", tagsOf(nil, "sparkle", "glow"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Transitions) != 0 || len(r.Params) != 0 || r.Entry != "sparkle" || len(r.Unmapped) != 2 {
		t.Errorf("%+v", r)
	}
}

// TestBuildMap overrides roles, entry, loops and thresholds, and refuses a map naming a tag the file lacks.
func TestBuildMap(t *testing.T) {
	m, err := ParseMap("hero.statesmap.yaml", []byte("entry: Rest\nroles: {Rest: idle, Sword Slash: attack, idle: none}\nloop: {Rest: false}\nwalk: 0.2\nrun: 0.8\nfall: 10\n"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build("hero", tagsOf(map[string]bool{"Sword Slash": false}, "idle", "Rest", "walk", "run", "jump", "fall", "Sword Slash"), m)
	if err != nil {
		t.Fatal(err)
	}
	if r.Entry != "Rest" || !reflect.DeepEqual(r.Unmapped, []string{"idle"}) {
		t.Fatalf("entry %q unmapped %v", r.Entry, r.Unmapped)
	}
	if tr := transition(r, "Rest", "run"); tr == nil || tr.When != "|move.x| > 0.8" {
		t.Errorf("Rest -> run %+v", tr)
	}
	if tr := transition(r, "jump", "fall"); tr == nil || tr.When != "velocity.y > 10" {
		t.Errorf("jump -> fall %+v", tr)
	}
	if tr := transition(r, "Rest", "Sword Slash"); tr == nil || tr.When != "attack" {
		t.Errorf("Rest -> Sword Slash %+v", tr)
	}
	if rest := r.Doc.State("Rest"); rest.Loop == nil || *rest.Loop {
		t.Errorf("Rest loop %v", rest.Loop)
	}
	if _, err := Build("hero", tagsOf(nil, "idle"), m); err == nil || !strings.Contains(err.Error(), `"Rest"`) {
		t.Errorf("a map naming a missing tag: %v", err)
	}
	if _, err := Build("hero", tagsOf(nil, "idle", "idle"), nil); err == nil {
		t.Error("duplicate tags were accepted")
	}
	if _, err := Build("hero", nil, nil); err == nil {
		t.Error("no tags were accepted")
	}
}

// TestParseMapErrors refuses unknown keys and roles and thresholds out of order.
func TestParseMapErrors(t *testing.T) {
	for _, src := range []string{"", "rols: {a: idle}\n", "roles: {a: sleep}\n", "walk: 0.7\nrun: 0.5\n", "walk: -1\n", "entry: a\n---\nentry: b\n"} {
		if _, err := ParseMap("m.statesmap.yaml", []byte(src)); err == nil {
			t.Errorf("%q was accepted", src)
		}
	}
	f, err := MapFormat()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseMap("example.statesmap.yaml", []byte(f.Example)); err != nil {
		t.Errorf("the spec example: %v", err)
	}
}

// clipsFor makes each tag a short clip of frames 100 ms long, looping as the tag says.
func clipsFor(t *testing.T, tags []Tag, frames map[string]int) map[string]*resource.Animation {
	t.Helper()
	out := map[string]*resource.Animation{}
	for _, tg := range tags {
		n := max(frames[tg.Name], 1)
		names := make([]string, n)
		for i := range names {
			names[i] = tg.Name + "_" + string(rune('a'+i))
		}
		c, err := animclip.FromFrames(tg.Name, names, 10, tg.Loop)
		if err != nil {
			t.Fatal(err)
		}
		out[tg.Clip] = c
	}
	return out
}

// TestSimulate plays the scripted run through a full platformer and visits every mapped state in gameplay order, ending dead.
func TestSimulate(t *testing.T) {
	tags := tagsOf(map[string]bool{"attack1": false, "attack2": false, "hurt": false, "die": false, "dash": false}, "idle", "walk", "run", "jump", "fall", "land", "attack1", "attack2", "hurt", "die", "crouch", "dash", "climb", "taunt")
	r, err := Build("hero", tags, nil)
	if err != nil {
		t.Fatal(err)
	}
	rep, ds, err := Simulate(r, clipsFor(t, tags, map[string]int{"attack1": 2, "attack2": 2, "die": 2}))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"idle", "walk", "run", "jump", "fall", "land", "run", "idle", "attack1", "attack2", "idle", "hurt", "idle", "crouch", "idle", "dash", "idle", "climb", "idle", "die"}
	if !reflect.DeepEqual(rep.Trace, want) {
		t.Errorf("trace %v\nwant  %v", rep.Trace, want)
	}
	if !reflect.DeepEqual(rep.UnvisitedStates, []string{"taunt"}) || len(ds) != 0 {
		t.Errorf("unvisited %v diagnostics %v", rep.UnvisitedStates, ds)
	}

	// A hurt the map keeps looping never ends, so the run ends in it and reports it stuck.
	tags = tagsOf(map[string]bool{"hurt": false}, "idle", "run", "hurt")
	r, err = Build("hero", tags, &Map{Loop: map[string]bool{"hurt": true}})
	if err != nil {
		t.Fatal(err)
	}
	rep, ds, err = Simulate(r, clipsFor(t, tags, nil))
	if err != nil {
		t.Fatal(err)
	}
	if rep.Trace[len(rep.Trace)-1] != "hurt" || len(ds) != 1 || ds[0].Code != CodeStuck || ds[0].Severity != diag.Warning {
		t.Errorf("trace %v diagnostics %v", rep.Trace, ds)
	}
}
