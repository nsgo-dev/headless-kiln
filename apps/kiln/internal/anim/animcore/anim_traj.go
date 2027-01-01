package animcore

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
)

const (
	// DefaultAnimTrajFPS is the default sampling rate in frames per second for ExtractAnimTrajectoryGLB.
	DefaultAnimTrajFPS = 30.0
	// MinAnimTrajFPS is the minimum supported sampling rate in frames per second.
	MinAnimTrajFPS = 1.0
	// MaxAnimTrajFPS is the maximum supported sampling rate in frames per second.
	MaxAnimTrajFPS = 240.0
	// DefaultAnimTrajContactHeight is the default Y threshold in meters for ground-contact detection.
	DefaultAnimTrajContactHeight = 0.08
	// DefaultAnimTrajContactSpeed is the default max linear speed in m/s for ground-contact detection.
	DefaultAnimTrajContactSpeed = 0.35
)

// AnimTrajOptions configures ExtractAnimTrajectoryGLB.
type AnimTrajOptions struct {
	// Clip selects the animation clip by name or 0-based index; empty selects the only clip, and fails on a GLB of several.
	Clip string
	// FPS is the sample rate in frames per second (1..240, default 30.0).
	FPS float64
	// Nodes optionally restricts tracking to the nodes matching these joint globs (MatchJoint); empty tracks all animated or skin joint nodes.
	Nodes []string
	// ContactHeight is the height in meters at or below which a tracked node is eligible for ground contact (default 0.08): above the ground, or for a foot joint above where it stands, its rest height or its lowest in the clip when that is lower.
	ContactHeight float64
	// ContactSpeed is the maximum linear speed in m/s for ground-contact detection (default 0.35).
	ContactSpeed float64
}

// AnimTrajSample holds the world-space position, linear velocity, speed, and contact state of one node at one sampled frame.
type AnimTrajSample struct {
	Frame     int        `json:"frame"`
	Time      float64    `json:"time"`
	Pos       [3]float64 `json:"pos"`
	Vel       [3]float64 `json:"vel"`
	Speed     float64    `json:"speed"`
	InContact bool       `json:"inContact"`
}

// AnimTrajContactEvent records a contiguous ground-contact window for a tracked node.
type AnimTrajContactEvent struct {
	Node       string  `json:"node"`
	StartFrame int     `json:"startFrame"`
	EndFrame   int     `json:"endFrame"`
	StartTime  float64 `json:"startTime"`
	EndTime    float64 `json:"endTime"`
	MinY       float64 `json:"minY"`
}

// AnimTrajTrack summarizes the full world-space trajectory of one tracked node across the clip.
type AnimTrajTrack struct {
	NodeIndex     int     `json:"nodeIndex"`
	NodeName      string  `json:"nodeName"`
	TotalDistance float64 `json:"totalDistance"`
	PeakSpeed     float64 `json:"peakSpeed"`
	MinY          float64 `json:"minY"`
	MaxY          float64 `json:"maxY"`
	// ContactBelow is the world height at or below which the node could be in contact, for a foot joint, which stands above the ground.
	ContactBelow float64          `json:"contactBelow,omitempty"`
	Samples      []AnimTrajSample `json:"samples"`
}

// AnimTrajReport summarizes the extracted bone trajectories and contact events for an animated GLB clip.
type AnimTrajReport struct {
	Input         string                 `json:"input"`
	Output        string                 `json:"output,omitempty"`
	Clip          string                 `json:"clip"`
	Duration      float64                `json:"duration"`
	FPS           float64                `json:"fps"`
	FrameCount    int                    `json:"frameCount"`
	TrackCount    int                    `json:"trackCount"`
	Tracks        []AnimTrajTrack        `json:"tracks"`
	ContactEvents []AnimTrajContactEvent `json:"contactEvents"`
}

type atrjNodeRest struct {
	translation math3d.Vec3
	rotation    math3d.Quat
	scale       math3d.Vec3
	weights     []float32
}

// ExtractAnimTrajectoryGLB evaluates an animated binary glTF (.glb) clip at opts.FPS across its full
// duration, computes world-space joint positions, linear velocities, distances, peak speeds, and
// detects low-height / low-speed ground-contact windows.
func ExtractAnimTrajectoryGLB(inPath string, opts AnimTrajOptions) (AnimTrajReport, error) {
	var rep AnimTrajReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animtraj: input path must not be empty")
	}

	fps := opts.FPS
	if fps == 0 {
		fps = DefaultAnimTrajFPS
	}
	if math.IsNaN(fps) || math.IsInf(fps, 0) || fps < MinAnimTrajFPS || fps > MaxAnimTrajFPS {
		return rep, fmt.Errorf("animtraj: fps must be between %g and %g, got %v", MinAnimTrajFPS, MaxAnimTrajFPS, opts.FPS)
	}

	contactHeight := opts.ContactHeight
	if contactHeight == 0 {
		contactHeight = DefaultAnimTrajContactHeight
	}
	if math.IsNaN(contactHeight) || math.IsInf(contactHeight, 0) || contactHeight < 0 {
		return rep, fmt.Errorf("animtraj: contact height must be finite and >= 0, got %v", opts.ContactHeight)
	}

	contactSpeed := opts.ContactSpeed
	if contactSpeed == 0 {
		contactSpeed = DefaultAnimTrajContactSpeed
	}
	if math.IsNaN(contactSpeed) || math.IsInf(contactSpeed, 0) || contactSpeed < 0 {
		return rep, fmt.Errorf("animtraj: contact speed must be finite and >= 0, got %v", opts.ContactSpeed)
	}

	raw, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animtraj: read input: %w", err)
	}

	doc, err := modelfile.Load(raw, nil)
	if err != nil {
		return rep, fmt.Errorf("animtraj: load glb: %w", err)
	}

	if len(doc.Animations) == 0 {
		return rep, errors.New("animtraj: input GLB contains no animations")
	}

	animIdx, err := OneClip(doc, opts.Clip)
	if err != nil {
		return rep, fmt.Errorf("animtraj: %w", err)
	}

	clip := &doc.Animations[animIdx]
	duration := float64(clip.Duration)
	if duration < 0 || math.IsNaN(duration) || math.IsInf(duration, 0) {
		duration = 0
	}

	nodeIndices, err := AtrjResolveTrackedNodes(doc, clip, opts.Nodes)
	if err != nil {
		return rep, err
	}

	times := AtrjSampleTimes(duration, fps)
	frameCount := len(times)

	rest := AtrjSnapshotRest(doc)

	// Evaluate world-space positions for every tracked node at every sampled frame.
	rawPos := make([][][3]float64, len(nodeIndices))
	for ti := range nodeIndices {
		rawPos[ti] = make([][3]float64, frameCount)
	}

	for fi, t := range times {
		AtrjRestoreRest(doc, rest)
		clip.Apply(doc, float32(t))
		if err := doc.ComputeWorldMatrices(); err != nil {
			return rep, fmt.Errorf("animtraj: compute world matrices at t=%.6fs: %w", t, err)
		}
		for ti, nodeIdx := range nodeIndices {
			m := doc.Nodes[nodeIdx].WorldMatrix
			rawPos[ti][fi] = [3]float64{float64(m[12]), float64(m[13]), float64(m[14])}
		}
	}

	AtrjRestoreRest(doc, rest)
	if err := doc.ComputeWorldMatrices(); err != nil {
		return rep, fmt.Errorf("animtraj: compute world matrices at rest: %w", err)
	}
	feet := atrjFootNodes(doc)

	tracks := make([]AnimTrajTrack, 0, len(nodeIndices))
	contacts := make([]AnimTrajContactEvent, 0)

	for ti, nodeIdx := range nodeIndices {
		nodeName := AtrjNodeName(doc, nodeIdx)
		positions := rawPos[ti]
		samples := make([]AnimTrajSample, frameCount)

		var (
			totalDist float64
			peakSpeed float64
			minY      float64
			maxY      float64
		)

		below, contactBelow := contactHeight, 0.0
		if feet[nodeIdx] {
			stand := float64(doc.Nodes[nodeIdx].WorldMatrix[13])
			for _, p := range positions {
				stand = min(stand, p[1])
			}
			below += max(0, stand)
			contactBelow = atrjRound6(below)
		}

		for fi := range frameCount {
			p := positions[fi]
			if fi == 0 {
				minY, maxY = p[1], p[1]
			} else {
				if p[1] < minY {
					minY = p[1]
				}
				if p[1] > maxY {
					maxY = p[1]
				}
				dx := p[0] - positions[fi-1][0]
				dy := p[1] - positions[fi-1][1]
				dz := p[2] - positions[fi-1][2]
				totalDist += math.Sqrt(dx*dx + dy*dy + dz*dz)
			}

			vel := atrjFiniteDiffVelocity(positions, times, fi)
			speed := math.Sqrt(vel[0]*vel[0] + vel[1]*vel[1] + vel[2]*vel[2])
			if speed > peakSpeed {
				peakSpeed = speed
			}
			inContact := p[1] <= below && speed <= contactSpeed

			samples[fi] = AnimTrajSample{
				Frame: fi,
				Time:  atrjRound6(times[fi]),
				Pos: [3]float64{
					atrjRound6(p[0]),
					atrjRound6(p[1]),
					atrjRound6(p[2]),
				},
				Vel: [3]float64{
					atrjRound6(vel[0]),
					atrjRound6(vel[1]),
					atrjRound6(vel[2]),
				},
				Speed:     atrjRound6(speed),
				InContact: inContact,
			}
		}

		trackContacts := atrjExtractContacts(nodeName, positions, times, samples)
		contacts = append(contacts, trackContacts...)

		tracks = append(tracks, AnimTrajTrack{
			NodeIndex:     nodeIdx,
			NodeName:      nodeName,
			TotalDistance: atrjRound6(totalDist),
			PeakSpeed:     atrjRound6(peakSpeed),
			MinY:          atrjRound6(minY),
			MaxY:          atrjRound6(maxY),
			ContactBelow:  contactBelow,
			Samples:       samples,
		})
	}

	slices.SortFunc(contacts, func(a, b AnimTrajContactEvent) int {
		if a.StartFrame != b.StartFrame {
			return a.StartFrame - b.StartFrame
		}
		if a.EndFrame != b.EndFrame {
			return a.EndFrame - b.EndFrame
		}
		return strings.Compare(a.Node, b.Node)
	})

	rep = AnimTrajReport{
		Input:         inPath,
		Clip:          clip.Name,
		Duration:      atrjRound6(duration),
		FPS:           atrjRound6(fps),
		FrameCount:    frameCount,
		TrackCount:    len(tracks),
		Tracks:        tracks,
		ContactEvents: contacts,
	}
	return rep, nil
}

// atrjFootNodes is the set of doc's foot joints, whose ankles stand above the ground a planted foot rests on: those of its humanoid roles, and any skin joint named for a foot, as a quadruped's are.
func atrjFootNodes(doc *gltf.Document) map[int]bool {
	feet := map[int]bool{}
	names := map[string]bool{}
	if m, err := DetectRigBoneMap(doc); err == nil {
		for _, slot := range []string{"foot_l", "foot_r"} {
			names[m.Bones[slot]] = m.Bones[slot] != ""
		}
	}
	for _, s := range doc.Skins {
		for _, j := range s.Joints {
			if j >= 0 && j < len(doc.Nodes) && (names[doc.Nodes[j].Name] || strings.Contains(strings.ToLower(doc.Nodes[j].Name), "foot")) {
				feet[j] = true
			}
		}
	}
	return feet
}

// WriteAnimTrajectoryJSON writes r as a deterministic, pretty-printed JSON file atomically.
func WriteAnimTrajectoryJSON(path string, r AnimTrajReport) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("animtraj: output path must not be empty")
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(r); err != nil {
		return fmt.Errorf("animtraj: encode json: %w", err)
	}
	if err := atrjWriteFileAtomic(path, buf.Bytes()); err != nil {
		return fmt.Errorf("animtraj: write json %q: %w", path, err)
	}
	return nil
}

// WriteAnimTrajectoryCSV writes r as a flat CSV table
// (frame,time,node,x,y,z,vx,vy,vz,speed,in_contact) atomically.
func WriteAnimTrajectoryCSV(path string, r AnimTrajReport) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("animtraj: output path must not be empty")
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	header := []string{"frame", "time", "node", "x", "y", "z", "vx", "vy", "vz", "speed", "in_contact"}
	if err := w.Write(header); err != nil {
		return fmt.Errorf("animtraj: write csv header: %w", err)
	}
	for _, tr := range r.Tracks {
		for _, s := range tr.Samples {
			row := []string{
				strconv.Itoa(s.Frame),
				strconv.FormatFloat(s.Time, 'f', 6, 64),
				tr.NodeName,
				strconv.FormatFloat(s.Pos[0], 'f', 6, 64),
				strconv.FormatFloat(s.Pos[1], 'f', 6, 64),
				strconv.FormatFloat(s.Pos[2], 'f', 6, 64),
				strconv.FormatFloat(s.Vel[0], 'f', 6, 64),
				strconv.FormatFloat(s.Vel[1], 'f', 6, 64),
				strconv.FormatFloat(s.Vel[2], 'f', 6, 64),
				strconv.FormatFloat(s.Speed, 'f', 6, 64),
				strconv.FormatBool(s.InContact),
			}
			if err := w.Write(row); err != nil {
				return fmt.Errorf("animtraj: write csv row: %w", err)
			}
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return fmt.Errorf("animtraj: flush csv: %w", err)
	}
	if err := atrjWriteFileAtomic(path, buf.Bytes()); err != nil {
		return fmt.Errorf("animtraj: write csv %q: %w", path, err)
	}
	return nil
}

func AtrjResolveTrackedNodes(doc *gltf.Document, clip *gltf.Animation, requested []string) ([]int, error) {
	// Parse and normalize requested node filters (allowing comma-separated entries).
	var wanted []string
	for _, entry := range requested {
		for _, part := range strings.Split(entry, ",") {
			if name := strings.TrimSpace(part); name != "" {
				wanted = append(wanted, name)
			}
		}
	}

	if len(wanted) > 0 {
		seen := make(map[int]bool, len(wanted))
		out := make([]int, 0, len(wanted))
		for _, name := range wanted {
			matched := false
			for i := range doc.Nodes {
				if MatchJoint(name, doc.Nodes[i].Name) || MatchJoint(name, AtrjNodeName(doc, i)) {
					if !seen[i] {
						seen[i] = true
						out = append(out, i)
					}
					matched = true
				}
			}
			if !matched {
				return nil, fmt.Errorf("animtraj: no node matches %q", name)
			}
		}
		return out, nil
	}

	// Default: all nodes animated by the selected clip or referenced as skin joints.
	set := make(map[int]bool)
	for _, ch := range clip.Channels {
		if ch.TargetNode >= 0 && ch.TargetNode < len(doc.Nodes) {
			set[ch.TargetNode] = true
		}
	}
	for _, skin := range doc.Skins {
		for _, j := range skin.Joints {
			if j >= 0 && j < len(doc.Nodes) {
				set[j] = true
			}
		}
	}
	if len(set) == 0 {
		return nil, errors.New("animtraj: no animated or skin joint nodes found")
	}

	out := make([]int, 0, len(set))
	for idx := range set {
		out = append(out, idx)
	}
	slices.Sort(out)
	return out, nil
}

func AtrjSampleTimes(duration, fps float64) []float64 {
	if duration <= 0 {
		return []float64{0}
	}
	exact := duration * fps
	eps := math.Max(1e-5, exact*1e-6)
	steps := int(math.Ceil(exact - eps))
	if steps < 1 {
		steps = 1
	}
	times := make([]float64, steps+1)
	for i := 0; i < steps; i++ {
		t := float64(i) / fps
		if t > duration {
			t = duration
		}
		times[i] = t
	}
	times[steps] = duration
	return times
}

func AtrjSnapshotRest(doc *gltf.Document) []atrjNodeRest {
	rest := make([]atrjNodeRest, len(doc.Nodes))
	for i := range doc.Nodes {
		n := &doc.Nodes[i]
		rest[i] = atrjNodeRest{
			translation: n.Translation,
			rotation:    n.Rotation,
			scale:       n.Scale,
			weights:     slices.Clone(n.Weights),
		}
	}
	return rest
}

func AtrjRestoreRest(doc *gltf.Document, rest []atrjNodeRest) {
	for i := range rest {
		n := &doc.Nodes[i]
		n.Translation = rest[i].translation
		n.Rotation = rest[i].rotation
		n.Scale = rest[i].scale
		if len(rest[i].weights) > 0 {
			n.Weights = slices.Clone(rest[i].weights)
		} else {
			n.Weights = nil
		}
	}
}

func atrjFiniteDiffVelocity(positions [][3]float64, times []float64, i int) [3]float64 {
	n := len(positions)
	if n <= 1 {
		return [3]float64{}
	}
	var lo, hi int
	switch {
	case i == 0:
		lo, hi = 0, 1
	case i == n-1:
		lo, hi = n-2, n-1
	default:
		lo, hi = i-1, i+1
	}
	dt := times[hi] - times[lo]
	if dt <= 1e-12 {
		return [3]float64{}
	}
	inv := 1.0 / dt
	return [3]float64{
		(positions[hi][0] - positions[lo][0]) * inv,
		(positions[hi][1] - positions[lo][1]) * inv,
		(positions[hi][2] - positions[lo][2]) * inv,
	}
}

func atrjExtractContacts(nodeName string, positions [][3]float64, times []float64, samples []AnimTrajSample) []AnimTrajContactEvent {
	var events []AnimTrajContactEvent
	inRun := false
	startIdx := 0
	minY := 0.0

	for i, s := range samples {
		if s.InContact {
			y := positions[i][1]
			if !inRun {
				inRun = true
				startIdx = i
				minY = y
			} else if y < minY {
				minY = y
			}
		} else if inRun {
			events = append(events, AnimTrajContactEvent{
				Node:       nodeName,
				StartFrame: startIdx,
				EndFrame:   i - 1,
				StartTime:  atrjRound6(times[startIdx]),
				EndTime:    atrjRound6(times[i-1]),
				MinY:       atrjRound6(minY),
			})
			inRun = false
		}
	}
	if inRun {
		last := len(samples) - 1
		events = append(events, AnimTrajContactEvent{
			Node:       nodeName,
			StartFrame: startIdx,
			EndFrame:   last,
			StartTime:  atrjRound6(times[startIdx]),
			EndTime:    atrjRound6(times[last]),
			MinY:       atrjRound6(minY),
		})
	}
	return events
}

func AtrjNodeName(doc *gltf.Document, idx int) string {
	if idx < 0 || idx >= len(doc.Nodes) {
		return fmt.Sprintf("node#%d", idx)
	}
	if name := strings.TrimSpace(doc.Nodes[idx].Name); name != "" {
		return name
	}
	return fmt.Sprintf("node#%d", idx)
}

func atrjRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if math.Abs(r) < 1e-12 {
		return 0
	}
	return r
}

func atrjWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animtraj-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
