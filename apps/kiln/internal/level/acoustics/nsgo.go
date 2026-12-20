package acoustics

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediabuses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// NSGo Game sound zones, ported from Wwise's AkRoom and AkPortal, Unity's AudioReverbZone and Godot's Area3D reverb bus: kiln acoustics -engine nsgo adds one soundZone object per room to the level scene, as NSGo Game's sceneformat.BuildSoundEmitters3D and sound.ZoneRouter read them (nsgo-game pkg/sceneformat/sound.go, pkg/sound/zone.go).
const (
	// EngineNSGo is the engine whose zones go into the level scene itself rather than into files of their own.
	EngineNSGo = "nsgo"
	// ZoneGroup tags the object holding the zones, and each zone, so a later run replaces them.
	ZoneGroup = "kiln-acoustics"
	// ZoneHolderID is the id of the object holding the zones.
	ZoneHolderID = "acoustics"
	// OutdoorsZoneID is the zone over the whole level outside every room, Wwise's outdoors room, which keeps the effects bus audible since a scene cannot set the zone router's default bus: https://github.com/nsgo-dev/nsgo-game/issues/4166
	OutdoorsZoneID = "acoustics_outdoors"
	// DefaultListenerSpeed is the walking speed in m/s a zone's fade is the time to cross its doorway margin at, a person's typical walking pace.
	DefaultListenerSpeed = 1.4
)

// ZoneOptions configures PlanZones. SendDistance is the distance in metres whose diffuse to direct energy ratio each zone's send reproduces, 0 for the distance at which the most reverberant room's send reaches 1. Layout, when set, is the audio section of the kiln audiopack -buses file LayoutFile, whose reverb buses the zones must find and are levelled against; without it the zones are levelled against the buses mediabuses.PlanReverbs lays out.
type ZoneOptions struct {
	ListenerSpeed float64
	SendDistance  float64
	Layout        *project.Audio
	LayoutFile    string
}

// DefaultZoneOptions returns the defaults of kiln acoustics -engine nsgo.
func DefaultZoneOptions() ZoneOptions { return ZoneOptions{ListenerSpeed: DefaultListenerSpeed} }

// SoundZone is one NSGo Game soundZone: an axis-aligned box at Center of Size metres in glTF axes, which while it holds the listener makes Bus the active bus and drives the auxiliary send from it to SendBus at ReverbSend, crossfading over Fade seconds, the time to walk its doorway Margin at the listener speed. Diffuse is the reverberant to direct energy ratio Sabine's diffuse field gives the room at the send distance, which the send reproduces; SendClamped is set when that needs a send above 1. Priority decides between overlapping zones, the smaller room winning.
type SoundZone struct {
	ID          string     `json:"id"`
	Room        string     `json:"room,omitempty"`
	Center      [3]float64 `json:"center"`
	Size        [3]float64 `json:"size"`
	Bus         string     `json:"bus"`
	SendBus     string     `json:"sendBus,omitempty"`
	ReverbSend  float64    `json:"reverbSend"`
	Diffuse     float64    `json:"diffuse"`
	SendClamped bool       `json:"sendClamped,omitempty"`
	Margin      float64    `json:"margin"`
	Fade        float64    `json:"fade"`
	Priority    int        `json:"priority"`
}

// Box is the zone's box.
func (z *SoundZone) Box() scenecore4.Box {
	var b scenecore4.Box
	for k := range 3 {
		b.Min[k], b.Max[k] = z.Center[k]-z.Size[k]/2, z.Center[k]+z.Size[k]/2
	}
	return b
}

// SoundZones are a level's sound zones and the reverb buses they send to. Margins are the doorway volumes two rooms' zones both cover, where the listener crosses from one to the other.
type SoundZones struct {
	Bus           string                 `json:"bus"`
	ListenerSpeed float64                `json:"listenerSpeed"`
	SendDistance  float64                `json:"sendDistance"`
	Layout        string                 `json:"layout,omitempty"`
	Reverbs       []mediabuses.ReverbBus `json:"reverbs"`
	Zones         []SoundZone            `json:"zones"`
	Margins       []scenecore4.Box       `json:"margins"`
	Diagnostics   []diag.Diagnostic      `json:"-"`
}

// BusRooms converts lv's rooms to the rooms mediabuses reads from a kiln acoustics report.
func BusRooms(lv *Level) []mediabuses.Room {
	out := make([]mediabuses.Room, len(lv.Rooms))
	for i, r := range lv.Rooms {
		out[i] = mediabuses.Room{Name: r.Name, Volume: r.Volume, RT60: r.RT60}
	}
	return out
}

// portalBox is the box around a portal's volume, Width along Right, Height along Up and Depth along Normal.
func portalBox(p *Portal) scenecore4.Box {
	var b scenecore4.Box
	for k := range 3 {
		h := math.Abs(p.Right[k])*p.Width/2 + math.Abs(p.Up[k])*p.Height/2 + math.Abs(p.Normal[k])*p.Depth/2
		b.Min[k], b.Max[k] = p.Center[k]-h, p.Center[k]+h
	}
	return b
}

func union(a, b scenecore4.Box) scenecore4.Box {
	for k := range 3 {
		a.Min[k], a.Max[k] = math.Min(a.Min[k], b.Min[k]), math.Max(a.Max[k], b.Max[k])
	}
	return a
}

// overlap is the box a and b share and its thinnest side, negative when they are apart.
func overlap(a, b scenecore4.Box) (scenecore4.Box, float64) {
	var o scenecore4.Box
	thin := math.Inf(1)
	for k := range 3 {
		o.Min[k], o.Max[k] = math.Max(a.Min[k], b.Min[k]), math.Min(a.Max[k], b.Max[k])
		thin = math.Min(thin, o.Max[k]-o.Min[k])
	}
	return o, thin
}

func roundBox(b scenecore4.Box) scenecore4.Box {
	return scenecore4.Box{Min: round3v(b.Min), Max: round3v(b.Max)}
}

// round3 rounds to 3 decimals, the precision of a send level and of a fade in milliseconds.
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

// diffuseAt1m is the energy of Sabine's diffuse field over the direct sound of an omnidirectional source 1 m away, 16π r² / A with r = 1 and the absorption area A = 0.161 V / T: the reverberant energy density 4W/(cA) over the direct W/(4πcr²).
func diffuseAt1m(r *Room) float64 {
	if r.Volume <= 0 || r.RT60[1] <= 0 {
		return 0
	}
	return 16 * math.Pi * r.RT60[1] / (sabineK * r.Volume)
}

// layoutReverb is the first reverb on bus name of a, and whether a defines the bus.
func layoutReverb(a *project.Audio, name string) (*project.Reverb, bool) {
	for _, b := range a.Buses {
		if b.Name != name {
			continue
		}
		for _, e := range b.Effects {
			if e.Reverb != nil {
				return e.Reverb, true
			}
		}
		return nil, true
	}
	return nil, false
}

// PlanZones lays out a sound zone per room of lv and one over the whole level outside them, with the diagnostics acoustics-zone-overlap, acoustics-send-bus-undefined and acoustics-rt60-range, their File left for the caller.
//
// Every zone plays on mediabuses.Effects, the bus NSGo Game plays a sound without a bus on: sceneformat's SoundScene3D.Update drives the sends from the zones' own buses (ZoneRouter.ApplySoftware with no source buses), and fades every zone bus to 0 outside all zones, which the outdoors zone prevents within the level. A room's box is its bounds grown over its doorways, so neighbouring zones overlap through each doorway and the listener never falls between them; its fade is the time to walk the doorway's depth. Its send goes to the reverb bus of its room class and makes that bus's reverb return, for a sound's dry level at the listener, the energy Sabine's diffuse field has over the direct sound at the send distance.
func PlanZones(lv *Level, o ZoneOptions) (*SoundZones, error) {
	if !(o.ListenerSpeed > 0) || math.IsInf(o.ListenerSpeed, 0) {
		return nil, fmt.Errorf("acoustics: the listener speed must be a finite number above 0, got %v", o.ListenerSpeed)
	}
	if !(o.SendDistance >= 0) || math.IsInf(o.SendDistance, 0) {
		return nil, fmt.Errorf("acoustics: the send distance must be a finite number of at least 0, got %v", o.SendDistance)
	}
	buses, err := mediabuses.PlanReverbs(BusRooms(lv), mediabuses.MixRate)
	if err != nil {
		return nil, fmt.Errorf("acoustics: %w", err)
	}
	zs := &SoundZones{Bus: mediabuses.Effects, ListenerSpeed: o.ListenerSpeed, Layout: o.LayoutFile, Reverbs: buses, Zones: []SoundZone{}, Margins: []scenecore4.Box{}}
	if zs.Reverbs == nil {
		zs.Reverbs = []mediabuses.ReverbBus{}
	}
	if len(lv.Rooms) == 0 {
		return zs, nil
	}
	add := func(sev, code, object, field, msg, fix string) {
		zs.Diagnostics = append(zs.Diagnostics, diag.Diagnostic{Severity: sev, Code: code, Stage: diag.StageInspect, Object: object, Field: field, Message: msg, Fix: fix})
	}

	// The energy each bus's reverb returns, from the layout when there is one.
	energy := map[string]float64{}
	for _, b := range buses {
		energy[b.Name] = mediabuses.ReverbEnergy(b.Fit.RoomSize, b.Fit.Damping, b.Fit.Wet, mediabuses.MixRate)
	}
	ids := make([]string, len(lv.Rooms))
	for i := range lv.Rooms {
		ids[i] = "acoustics_" + safeName(lv.Rooms[i].Name)
	}
	if o.Layout != nil {
		for _, b := range buses {
			rv, ok := layoutReverb(o.Layout, b.Name)
			if rv != nil {
				energy[b.Name] = mediabuses.ReverbEnergy(rv.RoomSize, rv.Damping, rv.Wet, mediabuses.MixRate)
				continue
			}
			what := fmt.Sprintf("%s does not define bus %q", o.LayoutFile, b.Name)
			if ok {
				what = fmt.Sprintf("bus %q of %s has no reverb", b.Name, o.LayoutFile)
			}
			for i, r := range lv.Rooms {
				if slices.Contains(b.Rooms, r.Name) {
					add(diag.Error, diag.CodeAcousticsSendBusUndefined, ids[i], "soundZone.sendBus", fmt.Sprintf("zone %q of room %q sends to bus %q, but %s, so NSGo Game's SoftwareMixer adds the send to the mix unprocessed: the room's sounds get louder instead of reverberant", ids[i], r.Name, b.Name, what), "write the layout with kiln audiopack -buses -acoustics on this level's report, without -acoustics-room, which fits one reverb bus to one room")
				}
			}
		}
	}

	// Sabine's diffuse field over the direct sound at 1 m, and the send distance.
	unit := make([]float64, len(lv.Rooms))
	r0 := o.SendDistance
	auto := math.Inf(1)
	for i := range lv.Rooms {
		r := &lv.Rooms[i]
		if b := mediabuses.ReverbBusOf(buses, r.Name); b != "" && energy[b] > 0 {
			unit[i] = diffuseAt1m(r)
			if unit[i] > 0 {
				auto = math.Min(auto, math.Sqrt(energy[b]/unit[i]))
			}
		}
	}
	if r0 == 0 && !math.IsInf(auto, 1) {
		// Rounded down so the most reverberant room's send stays at 1.
		r0 = math.Floor(auto*1e6) / 1e6
		if r0 == 0 {
			r0 = auto
		}
	}
	zs.SendDistance = r0

	// The smallest room wins where zones overlap, as a room inside a hall's box does.
	order := make([]int, len(lv.Rooms))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(lv.Rooms[b].Volume, lv.Rooms[a].Volume)
	})
	priority := make([]int, len(lv.Rooms))
	for rank, i := range order {
		priority[i] = rank + 1
	}

	raw := make([]scenecore4.Box, len(lv.Rooms))
	level := lv.Rooms[0].Bounds
	for i := range lv.Rooms {
		r := &lv.Rooms[i]
		raw[i] = r.Bounds
		box, margin := r.Bounds, 0.0
		for _, pi := range r.Portals {
			p := &lv.Portals[pi]
			box = union(box, portalBox(p))
			margin = math.Max(margin, p.Depth)
		}
		level = union(level, box)
		z := SoundZone{ID: ids[i], Room: r.Name, Bus: mediabuses.Effects, Margin: round6(margin), Fade: round3(margin / o.ListenerSpeed), Priority: priority[i]}
		for k := range 3 {
			z.Center[k], z.Size[k] = round6((box.Min[k]+box.Max[k])/2), round6(box.Max[k]-box.Min[k])
		}
		if b := mediabuses.ReverbBusOf(buses, r.Name); b != "" && unit[i] > 0 && energy[b] > 0 {
			d := unit[i] * r0 * r0
			s := math.Sqrt(d / energy[b])
			if s > 1 {
				s, z.SendClamped = 1, true
			}
			z.SendBus, z.ReverbSend, z.Diffuse = b, round3(s), round6(d)
		}
		if fit, err := mediabuses.FitReverb(r.Name, r.RT60, mediabuses.MixRate); err == nil {
			for _, c := range fit.Clamped {
				fix := "accept it: the zone's send already levels the reverb to the room's reverberant energy"
				if c.Param == "damping" {
					fix = "accept it, or add a lowPass after the reverb on bus " + mediabuses.ReverbBusOf(buses, r.Name)
				}
				add(diag.Warning, diag.CodeAcousticsRT60Range, z.ID, "soundZone.reverbSend", c.Message+", so its zone's reverb cannot sound like the room", fix)
			}
		}
		zs.Zones = append(zs.Zones, z)
	}
	if lv.Mesh != nil {
		for _, p := range lv.Mesh.Positions {
			level = union(level, scenecore4.Box{Min: p, Max: p})
		}
	}
	margin := 2 * lv.CellSize
	out := SoundZone{ID: OutdoorsZoneID, Bus: mediabuses.Effects, Margin: round6(margin), Fade: round3(margin / o.ListenerSpeed)}
	for k := range 3 {
		// A margin beyond the level's geometry keeps a listener on its outer surfaces inside.
		out.Center[k], out.Size[k] = round6((level.Min[k]+level.Max[k])/2), round6(level.Max[k]-level.Min[k]+2*margin)
	}
	zs.Zones = append([]SoundZone{out}, zs.Zones...)

	for i := range lv.Portals {
		zs.Margins = append(zs.Margins, roundBox(portalBox(&lv.Portals[i])))
	}

	// Overlaps thicker than a doorway's margin, beyond what the doorways explain, where the higher priority's send plays instead of the other room's.
	for i := range lv.Rooms {
		for j := i + 1; j < len(lv.Rooms); j++ {
			a, b := &zs.Zones[i+1], &zs.Zones[j+1]
			if a.SendBus == b.SendBus && a.ReverbSend == b.ReverbSend {
				continue
			}
			ob, thin := overlap(raw[i], raw[j])
			if !(thin > margin) {
				continue
			}
			win, lose := a, b
			if b.Priority > a.Priority {
				win, lose = b, a
			}
			sz := [3]float64{ob.Max[0] - ob.Min[0], ob.Max[1] - ob.Min[1], ob.Max[2] - ob.Min[2]}
			add(diag.Warning, diag.CodeAcousticsZoneOverlap, lose.ID, "soundZone.size", fmt.Sprintf("zones %q and %q overlap over %.1f x %.1f x %.1f m with different sends, %s at %g and %s at %g; where both hold the listener NSGo Game plays the higher priority %q's, so room %q's part there gets room %q's reverb", win.ID, lose.ID, sz[0], sz[1], sz[2], sendName(win), win.ReverbSend, sendName(lose), lose.ReverbSend, win.ID, lose.Room, win.Room), "close the room that is not a box off with a doorway so its parts become rooms of their own, or accept the other room's reverb in the overlap")
		}
	}
	diag.Sort(zs.Diagnostics)
	return zs, nil
}

func sendName(z *SoundZone) string {
	if z.SendBus == "" {
		return "no send"
	}
	return z.SendBus
}

// ApplyZones puts zs's zones into doc as the children of one object tagged ZoneGroup, each an NSGo Game soundZone box whose properties carry its room, replacing every object an earlier run tagged. It returns the holding object's id, empty when there are no zones.
func ApplyZones(doc *sceneformat.SceneDoc, zs *SoundZones) (string, error) {
	if doc == nil {
		return "", errors.New("acoustics: nil scene document")
	}
	var prune func(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc
	prune = func(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc {
		out := objs[:0]
		for _, o := range objs {
			if slices.Contains(o.Groups, ZoneGroup) {
				continue
			}
			o.Children = prune(o.Children)
			out = append(out, o)
		}
		return out
	}
	for li := range doc.Layers {
		doc.Layers[li].Objects = prune(doc.Layers[li].Objects)
	}
	if len(zs.Zones) == 0 {
		return "", nil
	}
	ids := map[string]bool{ZoneHolderID: true}
	for _, z := range zs.Zones {
		ids[z.ID] = true
	}
	var taken string
	for li := range doc.Layers {
		sceneformat.WalkObjects(doc.Layers[li].Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			if ids[o.ID] {
				taken = o.ID
				return false
			}
			return true
		})
		if taken != "" {
			return "", fmt.Errorf("acoustics: the scene already has an object %q that is not tagged %s", taken, ZoneGroup)
		}
	}
	holder := sceneformat.ObjectDoc{ID: ZoneHolderID, Groups: []string{ZoneGroup}}
	for _, z := range zs.Zones {
		props := map[string]any{"margin": z.Margin}
		if z.Room != "" {
			props["room"] = z.Room
		}
		holder.Children = append(holder.Children, sceneformat.ObjectDoc{
			ID:     z.ID,
			Groups: []string{ZoneGroup},
			X:      float32(z.Center[0]), Y: float32(z.Center[1]), PosZ: float32(z.Center[2]),
			SoundZone: &sceneformat.SoundZoneDoc{
				Bus: z.Bus, Fade: float32(z.Fade), ReverbSend: float32(z.ReverbSend), SendBus: z.SendBus, Priority: z.Priority,
				Size: [3]float32{float32(z.Size[0]), float32(z.Size[1]), float32(z.Size[2])},
			},
			Properties: props,
		})
	}
	for li := range doc.Layers {
		l := &doc.Layers[li]
		if l.EffectiveSpace() == sceneformat.SpaceScreen {
			continue
		}
		l.Objects = append(l.Objects, holder)
		return ZoneHolderID, nil
	}
	return "", errors.New("acoustics: the scene has no world-space layer")
}
