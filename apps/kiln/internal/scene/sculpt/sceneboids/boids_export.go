package sceneboids

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipsel"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// BoidsClipName is the name of the animation ExportBoidsGLB writes.
const BoidsClipName = "boids"

// BoidExportOptions configures ExportBoidsGLB.
type BoidExportOptions struct {
	// Name stems the scene's path.
	Name string
	// Agent is the model every boid instances.
	Agent *sceneclothedit1.Scene
	// AgentDoc, when it holds animations, supplies the clip each boid plays from its own phase.
	AgentDoc  *gltf.Document
	AgentClip string
	// World is written into the file when IncludeWorld is set.
	World        *sceneclothedit1.Scene
	IncludeWorld bool
	// Scale uniformly scales every boid (0 means 1).
	Scale float64
	// Seed picks each boid's phase in the agent clip.
	Seed int64
}

// BoidExportReport describes what ExportBoidsGLB wrote.
type BoidExportReport struct {
	Meshes    int `json:"meshes"`
	Materials int `json:"materials"`
	Channels  int `json:"channels"`
	// AgentClip is the agent's clip each boid plays, empty when the agent has none.
	AgentClip         string  `json:"agentClip,omitempty"`
	AgentClipDuration float64 `json:"agentClipDuration,omitempty"`
	// AgentChannels counts the agent clip's channels carried onto each boid; AgentChannelsSkipped those whose node is not in the instanced model, morph weights among them.
	AgentChannels        int `json:"agentChannels,omitempty"`
	AgentChannelsSkipped int `json:"agentChannelsSkipped,omitempty"`
}

// ExportBoidsGLB writes res as a binary glTF: one node per boid (boid_0000, ...) instancing the agent's meshes, and one animation, BoidsClipName, keying each node's translation and rotation every frame. When the agent has a clip, each boid also plays it, looped from a seeded random phase, on its own copy of the agent's nodes.
func ExportBoidsGLB(res *BoidResult, opts BoidExportOptions) ([]byte, BoidExportReport, error) {
	var rep BoidExportReport
	if res == nil || len(res.Pos) == 0 || len(res.Times) == 0 {
		return nil, rep, errors.New("scene: boids export needs a simulated flock")
	}
	if opts.Agent == nil || opts.Agent.Built == nil {
		return nil, rep, errors.New("scene: boids export needs a built agent")
	}
	scale := opts.Scale
	if scale == 0 {
		scale = 1
	}
	placed := make([]SettledProp, len(res.Pos))
	for i := range res.Pos {
		placed[i] = SettledProp{Pos: res.Pos[i][0], Quat: res.Rot[i][0], Scale: scale}
	}
	sc, err := buildInstanceScene(opts.Name, "boid", opts.World, []*sceneclothedit1.Scene{opts.Agent}, placed, opts.IncludeWorld)
	if err != nil {
		return nil, rep, err
	}
	glb, exp, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		return nil, rep, err
	}
	rep.Meshes, rep.Materials = exp.Meshes, exp.Materials

	doc, _, err := scenelod.GlbParts(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("scene: boids export: %w", err)
	}
	var nodes []struct {
		Name     string `json:"name"`
		Children []int  `json:"children"`
	}
	if err := json.Unmarshal(doc["nodes"], &nodes); err != nil {
		return nil, rep, fmt.Errorf("scene: boids export: nodes: %w", err)
	}
	byName, err := scenelod.GlbNodeNames(doc)
	if err != nil {
		return nil, rep, fmt.Errorf("scene: boids export: %w", err)
	}

	frames := len(res.Times)
	times := make([]float32, frames)
	for f, t := range res.Times {
		times[f] = float32(t)
	}
	boidNodes := make([]int, len(res.Pos))
	var channels []scenecore2.GLBNodeChannel
	for i := range res.Pos {
		idx, ok := byName[fmt.Sprintf("boid_%04d", i)]
		if !ok {
			return nil, rep, fmt.Errorf("scene: boids export: node boid_%04d is missing", i)
		}
		boidNodes[i] = idx
		tv := make([]float32, 0, 3*frames)
		rv := make([]float32, 0, 4*frames)
		for f := range frames {
			p, q := res.Pos[i][f], res.Rot[i][f]
			tv = append(tv, float32(p[0]), float32(p[1]), float32(p[2]))
			rv = append(rv, float32(q[0]), float32(q[1]), float32(q[2]), float32(q[3]))
		}
		channels = append(channels, scenecore2.GLBNodeChannel{Node: idx, Path: "translation", Values: tv}, scenecore2.GLBNodeChannel{Node: idx, Path: "rotation", Values: rv})
	}

	if clip := pickBoidAgentClip(opts.AgentDoc, opts.AgentClip); clip != nil {
		agentChannels, err := boidAgentChannels(clip, opts.AgentDoc, nodes, boidNodes, res.Times, opts.Seed, &rep)
		if err != nil {
			return nil, rep, err
		}
		channels = append(channels, agentChannels...)
	} else if opts.AgentClip != "" {
		return nil, rep, diag.Usagef("scene: agent has no clip %q", opts.AgentClip)
	}
	rep.Channels = len(channels)

	out, _, err := scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{{Name: BoidsClipName, Times: times, Channels: channels}})
	if err != nil {
		return nil, rep, fmt.Errorf("scene: boids export: %w", err)
	}
	return out, rep, nil
}

func pickBoidAgentClip(doc *gltf.Document, name string) *gltf.Animation {
	if doc == nil {
		return nil
	}
	if name == "" && len(doc.Animations) > 0 {
		return &doc.Animations[0]
	}
	names := make([]string, len(doc.Animations))
	for i, a := range doc.Animations {
		names[i] = a.Name
	}
	if i := animclipsel.Find(names, name); i >= 0 {
		return &doc.Animations[i]
	}
	return nil
}

// boidAgentChannels samples clip once per boid, from that boid's phase, onto the boid's copy of each animated agent node, found by the node's name path from its glTF root.
func boidAgentChannels(clip *gltf.Animation, doc *gltf.Document, nodes []struct {
	Name     string `json:"name"`
	Children []int  `json:"children"`
}, boidNodes []int, frameTimes []float64, seed int64, rep *BoidExportReport) ([]scenecore2.GLBNodeChannel, error) {
	duration := float64(clip.Duration)
	for _, ch := range clip.Channels {
		if n := len(ch.Times); n > 0 {
			duration = math.Max(duration, float64(ch.Times[n-1]))
		}
	}
	rep.AgentClip, rep.AgentClipDuration = clip.Name, scenescatter.Round6(duration)
	if duration <= 0 {
		return nil, fmt.Errorf("scene: agent clip %q has no duration", clip.Name)
	}

	// namePath lists the names from the glTF root down to node n, or nil when one is unnamed.
	namePath := func(n int) []string {
		var path []string
		for n >= 0 && n < len(doc.Nodes) {
			if doc.Nodes[n].Name == "" {
				return nil
			}
			path = append([]string{doc.Nodes[n].Name}, path...)
			n = doc.Nodes[n].Parent
		}
		return path
	}
	// find returns the node under root reached by path: its first name found depth first, then child by child.
	var find func(root int, path []string) int
	find = func(root int, path []string) int {
		for _, c := range nodes[root].Children {
			if c < 0 || c >= len(nodes) {
				continue
			}
			if nodes[c].Name == path[0] {
				at := c
				for _, name := range path[1:] {
					next := -1
					for _, cc := range nodes[at].Children {
						if cc >= 0 && cc < len(nodes) && nodes[cc].Name == name {
							next = cc
							break
						}
					}
					if at = next; at < 0 {
						break
					}
				}
				if at >= 0 {
					return at
				}
			}
			if hit := find(c, path); hit >= 0 {
				return hit
			}
		}
		return -1
	}

	rng := rand.New(rand.NewPCG(uint64(seed), 0x7068617365))
	phases := make([]float64, len(boidNodes))
	for i := range phases {
		phases[i] = rng.Float64() * duration
	}

	type target struct {
		ch   *gltf.AnimationChannel
		path []string
	}
	var targets []target
	for ci := range clip.Channels {
		ch := &clip.Channels[ci]
		if ch.Path == gltf.PathWeights || ch.TargetNode < 0 {
			rep.AgentChannelsSkipped++
			continue
		}
		p := namePath(ch.TargetNode)
		if p == nil || find(boidNodes[0], p) < 0 {
			rep.AgentChannelsSkipped++
			continue
		}
		targets = append(targets, target{ch: ch, path: p})
	}
	rep.AgentChannels = len(targets)

	var out []scenecore2.GLBNodeChannel
	for i, root := range boidNodes {
		for _, tg := range targets {
			node := find(root, tg.path)
			if node < 0 {
				return nil, fmt.Errorf("scene: boids export: boid %d has no node %v", i, tg.path)
			}
			stride := 3
			if tg.ch.Path == gltf.PathRotation {
				stride = 4
			}
			vals := make([]float32, 0, stride*len(frameTimes))
			for f, t := range frameTimes {
				s := tg.ch.Sample(float32(math.Mod(t+phases[i], duration)))
				switch tg.ch.Path {
				case gltf.PathTranslation:
					vals = append(vals, s.Translation.X, s.Translation.Y, s.Translation.Z)
				case gltf.PathScale:
					vals = append(vals, s.Scale.X, s.Scale.Y, s.Scale.Z)
				case gltf.PathRotation:
					q := s.Rotation.Norm()
					if f > 0 {
						if p := vals[len(vals)-4:]; p[0]*q.X+p[1]*q.Y+p[2]*q.Z+p[3]*q.W < 0 {
							q.X, q.Y, q.Z, q.W = -q.X, -q.Y, -q.Z, -q.W
						}
					}
					vals = append(vals, q.X, q.Y, q.Z, q.W)
				}
			}
			out = append(out, scenecore2.GLBNodeChannel{Node: node, Path: string(tg.ch.Path), Values: vals})
		}
	}
	return out, nil
}
