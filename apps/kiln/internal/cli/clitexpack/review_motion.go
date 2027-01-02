package clitexpack

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// ReviewMotion is what kiln review says of the skeleton and the clips of a .glb.
type ReviewMotion struct {
	// Bones are the joints of the skins, and RigFault the first thing kiln rigcheck finds wrong with them, if any.
	Bones    int          `json:"bones,omitempty"`
	RigFault string       `json:"rigFault,omitempty"`
	Clips    []ReviewClip `json:"clips,omitempty"`
}

// ReviewClip is one clip of a model.
type ReviewClip struct {
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
	// Loops says that the clip ends in the pose it starts with, but for the way the whole has gone by then, Moves metres.
	Loops bool    `json:"loops"`
	Moves float64 `json:"moves,omitempty"`
	// StepsPerMinute is how often a foot is set down in a walk, run or other gait of a person that loops, 0 in another clip.
	StepsPerMinute float64 `json:"stepsPerMinute,omitempty"`
}

// hurriedWalk is at how many steps a minute a walk looks hurried.
const hurriedWalk = 140

// reviewMotion starts to measure the skeleton and the clips of the .glb at path and returns what waits for the result, nil for a model without either. id is the model's content, or empty for one that is measured every time. Another model that differs from it only in its looks takes up what was found.
func reviewMotion(path, id string) func() *ReviewMotion {
	if !strings.EqualFold(filepath.Ext(path), ".glb") {
		return func() *ReviewMotion { return nil }
	}
	var slot *clicore.BuildCache
	if id != "" {
		if raw, err := os.ReadFile(path); err == nil {
			slot = clicore.OpenContentCache("review motion", bodyHash(raw))
		}
	}
	kept, done := &ReviewMotion{}, make(chan struct{})
	if _, ok := slot.Kept(kept); ok {
		close(done)
	} else {
		go func() {
			defer close(done)
			// A file that cannot be measured is reported by the check.
			if m, err := measureMotion(path); err == nil {
				*kept = m
				slot.Keep(nil, m)
			}
		}()
	}
	return func() *ReviewMotion {
		<-done
		if kept.Bones == 0 && len(kept.Clips) == 0 {
			return nil
		}
		return kept
	}
}

// bodyHash names the .glb raw by its content but for its materials, textures and images, or by all of it where they cannot be told from the rest.
func bodyHash(raw []byte) string {
	whole := clicore.ContentHash(raw)
	doc, bin, err := mediatexpack.SplitGLB("", raw)
	if err != nil {
		return whole
	}
	var root map[string]json.RawMessage
	var images, buffers []struct {
		BufferView *int   `json:"bufferView"`
		URI        string `json:"uri"`
	}
	var views []struct {
		ByteOffset int             `json:"byteOffset"`
		ByteLength int             `json:"byteLength"`
		ByteStride int             `json:"byteStride"`
		Extensions json.RawMessage `json:"extensions"`
	}
	read := func(name string, into any) bool {
		return root[name] == nil || json.Unmarshal(root[name], into) == nil
	}
	if json.Unmarshal(doc, &root) != nil || !read("images", &images) || !read("buffers", &buffers) || !read("bufferViews", &views) || len(buffers) > 1 || len(buffers) == 1 && buffers[0].URI != "" {
		return whole
	}
	looks := map[int]bool{}
	for _, img := range images {
		if img.BufferView != nil {
			looks[*img.BufferView] = true
		}
	}
	for _, name := range []string{"materials", "textures", "images", "samplers", "buffers", "bufferViews"} {
		delete(root, name)
	}
	rest, err := json.Marshal(root)
	if err != nil {
		return whole
	}
	h := sha256.New()
	h.Write(rest)
	for i, v := range views {
		if v.Extensions != nil || v.ByteOffset < 0 || v.ByteLength < 0 || v.ByteOffset > len(bin)-v.ByteLength {
			return whole
		}
		if looks[i] {
			fmt.Fprintf(h, "|%d look", i)
			continue
		}
		fmt.Fprintf(h, "|%d %d %d|", i, v.ByteStride, v.ByteLength)
		h.Write(bin[v.ByteOffset : v.ByteOffset+v.ByteLength])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// footsteps are the steps that clip i of doc, called name, has as events, as every gait of kiln clip does, or else those its feet show.
func footsteps(doc *gltf.Document, i int, name string) []animcore.GaitEvent {
	if _, rep, err := animimport.EditClipEvents(doc, animimport.ClipEventsOptions{Clip: name, ReadOnly: true}); err == nil {
		marked := slices.DeleteFunc(rep.Events, func(e animcore.GaitEvent) bool { return !strings.HasPrefix(e.Name, "footstep") })
		if len(marked) > 0 {
			return marked
		}
	}
	// Feet that cannot be found set none down.
	seen, _, _, _ := animimport.DetectFootsteps(doc, i, 30, nil)
	steps := make([]animcore.GaitEvent, len(seen))
	for k, e := range seen {
		steps[k] = animcore.GaitEvent{Time: float64(e.Time), Name: e.Name}
	}
	return steps
}

// stepsOfLoop counts the steps of a clip that loops after length seconds. A foot that is down where the loop closes is found at both ends and steps once.
func stepsOfLoop(steps []animcore.GaitEvent, length float64) int {
	feet := map[string][]float64{}
	for _, s := range steps {
		feet[s.Name+s.Payload] = append(feet[s.Name+s.Payload], s.Time)
	}
	n := 0
	for _, at := range feet {
		n += len(at)
		if last := len(at) - 1; last > 0 && length-(at[last]-at[0]) < length/float64(2*len(at)) {
			n--
		}
	}
	return n
}

// isGait says whether a clip called name goes on foot, by its name: a jump or a lunge sets feet down too.
func isGait(name string) bool {
	name = strings.ToLower(name)
	return slices.ContainsFunc([]string{"walk", "run", "jog", "sprint", "march", "sneak", "strafe"}, func(w string) bool { return strings.Contains(name, w) })
}

func measureMotion(path string) (ReviewMotion, error) {
	var m ReviewMotion
	raw, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	doc, err := modelfile.Load(raw, nil)
	if err != nil {
		return m, err
	}
	if len(doc.Skins) > 0 {
		rig, err := animbvh.CheckRig(raw, animbvh.RigCheckOptions{MaxBones: animbvh.DefaultRigCheckMaxBones, Tolerance: animbvh.DefaultRigCheckTolerance, BaseDir: filepath.Dir(path)})
		if err != nil {
			return m, err
		}
		m.Bones = rig.Joints
		for _, severity := range []animbvh.RigCheckSeverity{animbvh.RigCheckError, animbvh.RigCheckWarn} {
			for _, is := range rig.Issues {
				if m.RigFault == "" && is.Severity == severity {
					m.RigFault = is.Message
				}
			}
		}
	}
	if len(doc.Animations) == 0 {
		return m, nil
	}
	stat, err := animcore.InspectAnimStatGLB(path, animcore.DefaultAnimStatOptions())
	if err != nil {
		return m, err
	}
	// The steps of an animal are counted another way.
	person := clispatial.RigBody(doc) == clispatial.BodyHumanoid
	for _, c := range stat.Clips {
		way := math.Sqrt(c.RootDelta[0]*c.RootDelta[0] + c.RootDelta[1]*c.RootDelta[1] + c.RootDelta[2]*c.RootDelta[2])
		clip := ReviewClip{Name: c.Name, Seconds: math.Round(c.DurationSec*100) / 100, Moves: math.Round(way*1000) / 1000}
		// A root that goes on does not come back to where it was.
		clip.Loops = c.LoopClosed || way > animcore.DefaultLoopPosTol && math.Abs(c.LoopPosError-way) <= animcore.DefaultLoopPosTol && c.LoopRotErrorDeg <= animcore.DefaultLoopRotTolDeg && c.LoopScaleError <= animcore.DefaultLoopPosTol
		if person && clip.Loops && c.DurationSec > 0 && isGait(c.Name) {
			if n := stepsOfLoop(footsteps(doc, c.Index, c.Name), c.DurationSec); n > 1 {
				clip.StepsPerMinute = math.Round(float64(n) / c.DurationSec * 60)
			}
		}
		m.Clips = append(m.Clips, clip)
	}
	return m, nil
}

// lines say it in a line for the skeleton and one for the clips, so that nobody has to look them up.
func (m *ReviewMotion) lines(file string) []string {
	if m == nil {
		return nil
	}
	var out []string
	if m.Bones > 0 {
		said := "sound by kiln rigcheck"
		if m.RigFault != "" {
			said = "kiln rigcheck " + clibakemaps.ShellQuote(file) + " finds a fault: " + m.RigFault
		}
		out = append(out, fmt.Sprintf("skeleton: %d bones, %s", m.Bones, said))
	}
	if len(m.Clips) == 0 {
		return out
	}
	said := make([]string, 0, len(m.Clips))
	hurried := ""
	for _, c := range m.Clips {
		s := fmt.Sprintf("%s %g s", c.Name, c.Seconds)
		if c.Loops {
			s += " loops"
		} else {
			s += " ends in another pose"
		}
		if c.StepsPerMinute > 0 {
			s += fmt.Sprintf(", %g steps a minute", c.StepsPerMinute)
		}
		if c.Moves > 0 {
			s += fmt.Sprintf(", moves %g m", c.Moves)
		}
		if strings.Contains(strings.ToLower(c.Name), "walk") && c.StepsPerMinute > hurriedWalk && hurried == "" {
			hurried = fmt.Sprintf("; %g steps a minute look hurried for a walk, which takes 110 to 140: kiln clip walk -cadence 115", c.StepsPerMinute)
		}
		said = append(said, s)
	}
	return append(out, "clips: "+strings.Join(said, "; ")+hurried)
}
