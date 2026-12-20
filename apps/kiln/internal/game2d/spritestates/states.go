// Package spritestates builds an NSGo Game 2D animation state machine (*.states.yaml) from a sprite's animation tags, as Unity's Aseprite Importer builds an Animator Controller: tag names map to gameplay roles such as idle, run, jump and attack, and the roles get the parameters and transitions a platformer drives them with. It is the engine behind kiln aseprite import -states.
package spritestates

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/animclip"
)

// Roles a tag can play, in the order the state machine lists them.
const (
	RoleIdle   = "idle"
	RoleWalk   = "walk"
	RoleRun    = "run"
	RoleJump   = "jump"
	RoleFall   = "fall"
	RoleLand   = "land"
	RoleAttack = "attack"
	RoleHurt   = "hurt"
	RoleDie    = "die"
	RoleCrouch = "crouch"
	RoleDash   = "dash"
	RoleClimb  = "climb"
	// RoleNone leaves a tag unmapped in a Map: a state without automatic transitions.
	RoleNone = "none"
)

// Roles are the roles Build knows, in the order it lists their states.
var Roles = []string{RoleIdle, RoleWalk, RoleRun, RoleJump, RoleFall, RoleLand, RoleAttack, RoleHurt, RoleDie, RoleCrouch, RoleDash, RoleClimb}

// oneShot are the roles whose state must finish its clip to leave it, so a looping tag plays once in them.
var oneShot = []string{RoleLand, RoleAttack, RoleHurt, RoleDie, RoleDash}

// Parameter names, those NSGo Game's animclip.InputDriver feeds (move.x, velocity.y, on_floor, jump, attack, hurt) and the ones a game sets itself.
const (
	ParamMoveX    = "move.x"
	ParamVelY     = "velocity.y"
	ParamOnFloor  = "on_floor"
	ParamJump     = "jump"
	ParamAttack   = "attack"
	ParamHurt     = "hurt"
	ParamDead     = "dead"
	ParamCrouch   = "crouch"
	ParamDash     = "dash"
	ParamClimbing = "climb"
)

// candidateParams are every parameter Build may declare, in declaration order; it keeps those a transition reads.
var candidateParams = []animclip.ParamDoc{
	{Name: ParamMoveX, Type: animclip.ParamFloat},
	{Name: ParamVelY, Type: animclip.ParamFloat},
	{Name: ParamOnFloor, Type: animclip.ParamBool, Default: true},
	{Name: ParamJump, Type: animclip.ParamTrigger},
	{Name: ParamAttack, Type: animclip.ParamTrigger},
	{Name: ParamHurt, Type: animclip.ParamTrigger},
	{Name: ParamDead, Type: animclip.ParamBool},
	{Name: ParamCrouch, Type: animclip.ParamBool},
	{Name: ParamDash, Type: animclip.ParamTrigger},
	{Name: ParamClimbing, Type: animclip.ParamBool},
}

// Default thresholds.
const (
	DefaultWalk = 0.1
	DefaultRun  = 0.6
	DefaultFall = 0
)

// Diagnostic codes Build and Simulate report.
const (
	CodeUnmappedTag = diag.CodeAsepriteStatesUnmappedTag
	CodeNoIdle      = diag.CodeAsepriteStatesNoIdle
	CodeOneShot     = diag.CodeAsepriteStatesOneShot
	CodeStuck       = diag.CodeAsepriteStatesStuck
)

// Tag is one animation tag as its clip plays it.
type Tag struct {
	// Name is the tag's name, which becomes its state's name.
	Name string
	// Clip is the clip reference the state names, a project-relative path such as anim/hero_idle.animation.yaml.
	Clip string
	// Loop says the clip loops: an Aseprite tag that does not say how often it repeats.
	Loop bool
}

// State is one state Build wrote.
type State struct {
	Name string `json:"name"`
	Role string `json:"role,omitempty"`
	Clip string `json:"clip"`
	// Loop is whether the state plays its clip in a loop, after a one-shot role or the map's loop override.
	Loop bool `json:"loop"`
}

// Transition is one transition Build wrote.
type Transition struct {
	From  string `json:"from"`
	To    string `json:"to"`
	When  string `json:"when,omitempty"`
	OnEnd bool   `json:"onEnd,omitempty"`
	Label string `json:"label,omitempty"`
}

// Param is one parameter Build declared.
type Param struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Result is a state machine and what Build found building it.
type Result struct {
	Doc         *animclip.StateMachineDoc `json:"-"`
	Entry       string                    `json:"entry"`
	States      []State                   `json:"states"`
	Params      []Param                   `json:"params"`
	Transitions []Transition              `json:"transitions"`
	// Unmapped are the tags that play no role, in tag order.
	Unmapped    []string          `json:"unmapped,omitempty"`
	Diagnostics []diag.Diagnostic `json:"-"`
	// Walk and Run are the |move.x| thresholds above which walk and run play.
	Walk float64 `json:"walk"`
	Run  float64 `json:"run"`
}

var attackRe = regexp.MustCompile(`^(?:attack|atk)(\d{0,3})$`)

// synonyms map a tag's name, lowercased without separators, to its role.
var synonyms = map[string]string{
	"idle": RoleIdle, "stand": RoleIdle,
	"walk": RoleWalk,
	"run":  RoleRun, "sprint": RoleRun,
	"jump": RoleJump, "jumpstart": RoleJump, "jumpup": RoleJump, "takeoff": RoleJump, "rise": RoleJump,
	"fall": RoleFall, "falling": RoleFall, "jumpfall": RoleFall,
	"land": RoleLand, "landing": RoleLand, "jumpland": RoleLand, "jumpend": RoleLand,
	"hurt": RoleHurt, "hit": RoleHurt, "damage": RoleHurt, "damaged": RoleHurt,
	"die": RoleDie, "death": RoleDie, "dead": RoleDie, "dying": RoleDie,
	"crouch": RoleCrouch, "duck": RoleCrouch,
	"dash":  RoleDash,
	"climb": RoleClimb, "ladder": RoleClimb,
}

// fold lowercases name and drops spaces, '_', '-' and '.', so Jump Start, jump-start and JUMP_START read alike.
func fold(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch r {
		case ' ', '_', '-', '.', '\t':
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// GuessRole returns the role a tag's name suggests and, for an attack, its place in a combo (attack, attack1, attack_2: 0, 1, 2), or "" when the name suggests none.
func GuessRole(name string) (role string, combo int) {
	f := fold(name)
	if r, ok := synonyms[f]; ok {
		return r, 0
	}
	if m := attackRe.FindStringSubmatch(f); m != nil {
		n, _ := strconv.Atoi(m[1])
		return RoleAttack, n
	}
	return "", 0
}

type node struct {
	tag   Tag
	role  string
	combo int
	order int
}

// Build maps tags to roles, from m's roles first and their names otherwise, and returns the state machine that plays them: one state per tag, named after it, and the transitions a platformer drives with NSGo Game's standard parameters. Tags that play no role, or a role another tag took, become states without automatic transitions. The document is validated and every condition compiled before it is returned.
func Build(name string, tags []Tag, m *Map) (*Result, error) {
	if len(tags) == 0 {
		return nil, fmt.Errorf("the file has no tags, so there is nothing to make states of; tag the frames of each animation in Aseprite")
	}
	if m == nil {
		m = &Map{}
	}
	seen := map[string]bool{}
	for _, t := range tags {
		if strings.TrimSpace(t.Name) == "" || t.Name != strings.TrimSpace(t.Name) || t.Name == animclip.AnyState {
			return nil, fmt.Errorf("tag %q cannot name a state; rename it in Aseprite without leading or trailing spaces", t.Name)
		}
		if seen[t.Name] {
			return nil, fmt.Errorf("two tags are named %q; rename one in Aseprite so each names its own state", t.Name)
		}
		seen[t.Name] = true
	}
	for _, tag := range m.sortedKeys() {
		if !seen[tag] {
			return nil, fmt.Errorf("the states map names tag %q, which the file does not have (its tags: %s)", tag, tagNames(tags))
		}
	}
	if m.Entry != "" && !seen[m.Entry] {
		return nil, fmt.Errorf("the states map's entry %q is not a tag of the file (its tags: %s)", m.Entry, tagNames(tags))
	}
	walk, run, fall := m.thresholds()
	res := &Result{Walk: walk, Run: run}

	// Roles: the map's first, then names, each single role to the first tag that claims it.
	nodes := make([]*node, len(tags))
	for i, t := range tags {
		nodes[i] = &node{tag: t, order: i}
	}
	taken := map[string]*node{}
	why := map[*node]string{}
	claim := func(n *node, role string, combo int) {
		if role == RoleAttack {
			n.role, n.combo = role, combo
			return
		}
		if prev := taken[role]; prev != nil {
			why[n] = fmt.Sprintf("it would play %s, which tag %q already plays", role, prev.tag.Name)
			return
		}
		taken[role] = n
		n.role = role
	}
	for _, n := range nodes {
		if r, ok := m.Roles[n.tag.Name]; ok {
			if r == RoleNone {
				why[n] = "the states map leaves it unmapped"
				continue
			}
			_, combo := GuessRole(n.tag.Name)
			claim(n, r, combo)
		}
	}
	for _, n := range nodes {
		if _, ok := m.Roles[n.tag.Name]; ok {
			continue
		}
		r, combo := GuessRole(n.tag.Name)
		if r == "" {
			why[n] = "its name matches no role"
			continue
		}
		claim(n, r, combo)
	}
	byRole := map[string]*node{}
	var attacks []*node
	for _, n := range nodes {
		switch {
		case n.role == RoleAttack:
			attacks = append(attacks, n)
		case n.role != "":
			byRole[n.role] = n
		}
	}
	slices.SortStableFunc(attacks, func(a, b *node) int { return a.combo - b.combo })

	has := func(role string) bool {
		if role == RoleAttack {
			return len(attacks) > 0
		}
		return byRole[role] != nil
	}
	st := func(role string) string { return byRole[role].tag.Name }

	// Entry: the map's, else idle, else the slowest ground state, else the first tag.
	entry := m.Entry
	if entry == "" {
		switch {
		case has(RoleIdle):
			entry = st(RoleIdle)
		case has(RoleWalk):
			entry = st(RoleWalk)
		case has(RoleRun):
			entry = st(RoleRun)
		default:
			entry = tags[0].Name
		}
		if !has(RoleIdle) {
			res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: CodeNoIdle, Stage: diag.StageAnim, Message: fmt.Sprintf("no tag plays idle, so the state machine starts in %q and nothing returns to rest", entry), Fix: "name a tag idle, or give the states map an entry and a role idle"})
		}
	}
	res.Entry = entry

	// Ground states, slowest first, and the |move.x| band each plays in.
	var ground []string
	var lower []float64
	if has(RoleIdle) {
		ground, lower = append(ground, st(RoleIdle)), append(lower, 0)
	}
	if has(RoleWalk) {
		ground, lower = append(ground, st(RoleWalk)), append(lower, walk)
	}
	if has(RoleRun) {
		lo := run
		if !has(RoleWalk) {
			lo = walk
		}
		ground, lower = append(ground, st(RoleRun)), append(lower, lo)
	}
	band := func(i int) string {
		var parts []string
		if i > 0 {
			parts = append(parts, "|move.x| > "+num(lower[i]))
		}
		if i+1 < len(ground) {
			parts = append(parts, "|move.x| <= "+num(lower[i+1]))
		}
		return strings.Join(parts, " && ")
	}
	airborne := has(RoleJump) || has(RoleFall)

	var trs []Transition
	add := func(from, to, when string, onEnd bool, label string) {
		if from == to {
			return
		}
		trs = append(trs, Transition{From: from, To: to, When: when, OnEnd: onEnd, Label: label})
	}
	// ret returns from to locomotion when prefix holds (or its clip ends): falling when off the floor, else the ground state for the current speed.
	ret := func(from, prefix string, onEnd bool, label string) {
		if has(RoleFall) && airborne && from != st(RoleFall) {
			add(from, st(RoleFall), and(prefix, "!on_floor"), onEnd, label+", in the air")
		}
		if len(ground) == 0 {
			if prefix != "" || onEnd {
				add(from, entry, prefix, onEnd, label)
			}
			return
		}
		for i, g := range ground {
			when := and(prefix, band(i))
			if when == "" && !onEnd {
				continue
			}
			add(from, g, when, onEnd, label)
		}
	}

	dead := has(RoleDie)
	if dead {
		add(animclip.AnyState, st(RoleDie), "dead", false, "died")
	}
	if has(RoleHurt) {
		when := "hurt"
		if dead {
			when = "hurt && !dead"
		}
		add(animclip.AnyState, st(RoleHurt), when, false, "took damage")
	}
	// actions are what a character standing on the ground can start.
	actions := func(from string) {
		if has(RoleJump) {
			add(from, st(RoleJump), "jump && on_floor", false, "jump pressed, on floor")
		}
		if has(RoleFall) && has(RoleJump) {
			add(from, st(RoleFall), "!on_floor && velocity.y > "+num(fall), false, "walked off a ledge")
		}
		if has(RoleAttack) {
			add(from, attacks[0].tag.Name, "attack", false, "attack pressed")
		}
		if has(RoleDash) {
			add(from, st(RoleDash), "dash", false, "dash pressed")
		}
		if has(RoleCrouch) {
			add(from, st(RoleCrouch), "crouch", false, "crouch held")
		}
		if has(RoleClimb) {
			add(from, st(RoleClimb), "climb", false, "climb")
		}
	}
	speedLabel := func(i int) string {
		switch {
		case i == 0 && has(RoleIdle):
			return "stopped"
		case ground[i] == stOr(byRole, RoleRun):
			return "running"
		default:
			return "walking"
		}
	}
	for _, g := range ground {
		actions(g)
		for i, g2 := range ground {
			if g2 != g {
				add(g, g2, band(i), false, speedLabel(i))
			}
		}
	}
	if has(RoleJump) {
		j := st(RoleJump)
		switch {
		case has(RoleFall):
			add(j, st(RoleFall), "velocity.y > "+num(fall), false, "falling")
		case has(RoleLand):
			add(j, st(RoleLand), "on_floor", false, "lands")
		default:
			ret(j, "on_floor", false, "lands")
		}
		if has(RoleClimb) {
			add(j, st(RoleClimb), "climb", false, "grabs a ladder")
		}
	}
	if has(RoleFall) {
		f := st(RoleFall)
		if has(RoleLand) {
			add(f, st(RoleLand), "on_floor", false, "lands")
		} else {
			ret(f, "on_floor", false, "lands")
		}
		if has(RoleClimb) {
			add(f, st(RoleClimb), "climb", false, "grabs a ladder")
		}
	}
	if has(RoleLand) {
		l := st(RoleLand)
		if has(RoleJump) {
			add(l, st(RoleJump), "jump && on_floor", false, "jump pressed, on floor")
		}
		ret(l, "", true, "clip ends")
	}
	for i, a := range attacks {
		if i+1 < len(attacks) {
			add(a.tag.Name, attacks[i+1].tag.Name, "attack", false, "combo")
		}
		ret(a.tag.Name, "", true, "clip ends")
	}
	if has(RoleHurt) {
		ret(st(RoleHurt), "", true, "clip ends")
	}
	if has(RoleDash) {
		ret(st(RoleDash), "", true, "clip ends")
	}
	if has(RoleCrouch) {
		c := st(RoleCrouch)
		if has(RoleJump) {
			add(c, st(RoleJump), "jump && on_floor", false, "jump pressed, on floor")
		}
		ret(c, "!crouch", false, "crouch released")
	}
	if has(RoleClimb) {
		c := st(RoleClimb)
		if has(RoleJump) {
			add(c, st(RoleJump), "jump", false, "jumps off")
		}
		ret(c, "!climb", false, "let go")
	}

	// States in tag order, with the map's loop, else one shot for a role that must end, else the clip's own.
	doc := &animclip.StateMachineDoc{Version: animclip.StateMachineVersion, Name: name, Entry: entry}
	for _, n := range nodes {
		sd := animclip.StateDoc{Name: n.tag.Name, Clip: n.tag.Clip}
		loop := n.tag.Loop
		if v, ok := m.Loop[n.tag.Name]; ok {
			loop = v
		} else if loop && slices.Contains(oneShot, n.role) {
			loop = false
			res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{Severity: diag.Info, Code: CodeOneShot, Stage: diag.StageAnim, Field: "tags." + n.tag.Name, Message: fmt.Sprintf("tag %q loops in Aseprite but plays %s, which leaves when its clip ends, so its state plays it once", n.tag.Name, n.role), Fix: "give the tag a repeat count in Aseprite so it plays once there too"})
		}
		if loop != n.tag.Loop {
			sd.Loop = &loop
		}
		x, y := position(n, attacks, nodes)
		sd.X, sd.Y = &x, &y
		doc.States = append(doc.States, sd)
		res.States = append(res.States, State{Name: n.tag.Name, Role: n.role, Clip: n.tag.Clip, Loop: loop})
		if n.role == "" {
			res.Unmapped = append(res.Unmapped, n.tag.Name)
			res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{Severity: diag.Info, Code: CodeUnmappedTag, Stage: diag.StageAnim, Field: "tags." + n.tag.Name, Message: fmt.Sprintf("tag %q plays no role (%s), so its state has no automatic transitions", n.tag.Name, why[n]), Fix: "give it a role in the states map's roles, or switch to it from game code with SetState"})
		}
	}
	for _, t := range trs {
		doc.Transitions = append(doc.Transitions, animclip.TransitionDoc{From: t.From, To: t.To, Label: t.Label, When: t.When, OnEnd: t.OnEnd})
	}
	res.Transitions = trs

	// Declare every candidate parameter, then keep those a transition reads.
	doc.Parameters = slices.Clone(candidateParams)
	if err := animclip.ValidateStateMachine(doc); err != nil {
		return nil, fmt.Errorf("spritestates: built an invalid state machine: %w", err)
	}
	used := doc.UsedParameters()
	doc.Parameters = slices.DeleteFunc(doc.Parameters, func(p animclip.ParamDoc) bool { return !used[p.Name] })
	if len(doc.Parameters) == 0 {
		doc.Parameters = nil
	}
	if err := animclip.ValidateStateMachine(doc); err != nil {
		return nil, fmt.Errorf("spritestates: built an invalid state machine: %w", err)
	}
	types := map[string]animclip.ParamType{}
	for _, p := range doc.Parameters {
		types[p.Name] = p.Type
		res.Params = append(res.Params, Param{Name: p.Name, Type: string(p.Type)})
	}
	for _, t := range doc.Transitions {
		if t.When == "" {
			continue
		}
		if _, err := animclip.CompileCondition(t.When, types); err != nil {
			return nil, fmt.Errorf("spritestates: transition %s -> %s condition %q: %w", t.From, t.To, t.When, err)
		}
	}
	res.Doc = doc
	diag.Sort(res.Diagnostics)
	return res, nil
}

// position lays a state out on the editor graph: locomotion on the middle row, the air above, actions below and unmapped tags at the bottom.
func position(n *node, attacks, nodes []*node) (x, y float32) {
	col := func(c int) float32 { return 40 + 170*float32(c) }
	switch n.role {
	case RoleIdle:
		return col(0), 230
	case RoleWalk:
		return col(1), 230
	case RoleRun:
		return col(2), 230
	case RoleHurt:
		return col(3), 230
	case RoleDie:
		return col(4), 230
	case RoleClimb:
		return col(0), 70
	case RoleJump:
		return col(1), 70
	case RoleFall:
		return col(2), 70
	case RoleLand:
		return col(3), 70
	case RoleCrouch:
		return col(0), 400
	case RoleDash:
		return col(1), 400
	case RoleAttack:
		return col(2 + slices.Index(attacks, n)), 400
	}
	i := 0
	for _, o := range nodes {
		if o == n {
			break
		}
		if o.role == "" {
			i++
		}
	}
	return col(i), 560
}

func stOr(byRole map[string]*node, role string) string {
	if n := byRole[role]; n != nil {
		return n.tag.Name
	}
	return ""
}

// and joins conditions with &&, leaving out empty ones.
func and(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + " && " + b
}

// num writes v as a condition literal: digits and a point, never an exponent, which conditions do not read.
func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func tagNames(tags []Tag) string {
	names := make([]string, len(tags))
	for i, t := range tags {
		names[i] = t.Name
	}
	return strings.Join(names, ", ")
}
