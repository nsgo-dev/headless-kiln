package author

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
)

// EngineNamingEngines are the import naming conventions EngineNamesGLB writes.
var EngineNamingEngines = []string{"unreal", "godot"}

// EngineNamesOptions selects the convention EngineNamesGLB renames a GLB's nodes to.
type EngineNamesOptions struct {
	// Engine is unreal (UCX_/UBX_/USP_/UCP_ collision meshes named after their render mesh, SOCKET_ sockets) or godot (the -colonly, -convcolonly, -boxcolonly, -spherecolonly and -capsulecolonly suffixes Godot and NSGo Game read).
	Engine string
	// Asset, for unreal, is the render mesh name every collision mesh is named after instead of its own base name, since Unreal pairs UCX_<name>_NN with the static mesh named <name> when it combines a file's meshes into one.
	Asset string
}

// EngineRename is one node EngineNamesGLB renamed or added.
type EngineRename struct {
	Node int    `json:"node"`
	From string `json:"from"`
	To   string `json:"to"`
	// Role is collider, render (a drawn collider's mesh, which keeps drawing under its base name) or socket.
	Role string `json:"role"`
}

// EngineNameLoss is a collider whose meaning the target convention cannot carry in full.
type EngineNameLoss struct {
	Node    string `json:"node"`
	Message string `json:"message"`
}

// EngineNamesReport is what EngineNamesGLB changed.
type EngineNamesReport struct {
	Engine    string         `json:"engine"`
	Colliders int            `json:"colliders"`
	Sockets   int            `json:"sockets"`
	Renamed   []EngineRename `json:"renamed,omitempty"`
	// Added are the collision-only copies of drawn colliders, From naming the node whose mesh they share.
	Added  []EngineRename   `json:"added,omitempty"`
	Losses []EngineNameLoss `json:"losses,omitempty"`
}

// unrealColliderPrefixes maps NSGo Game's collider kinds to Unreal's collision-mesh prefixes; Unreal has none for a triangle mesh, so trimesh colliders become convex UCX_ hulls.
var unrealColliderPrefixes = map[gltf.ColliderKind]string{
	gltf.ColliderConvex:  "UCX",
	gltf.ColliderTriMesh: "UCX",
	gltf.ColliderBox:     "UBX",
	gltf.ColliderSphere:  "USP",
	gltf.ColliderCapsule: "UCP",
}

var godotColliderSuffixes = map[string]string{
	"UCX": "-convcolonly",
	"UBX": "-boxcolonly",
	"USP": "-spherecolonly",
	"UCP": "-capsulecolonly",
}

var unrealColliderName = regexp.MustCompile(`^(?i)(UCX|UBX|USP|UCP)_(.+?)(?:_(\d+))?$`)

// EngineNamesGLB renames the collision meshes and sockets of the binary glTF glb to opts.Engine's import convention and returns the new file. Nodes already in the target convention, and nodes that are neither colliders nor sockets, keep their names; transforms, meshes, extras and animations are untouched, since a clip targets a node by index.
//
// For unreal, a collider X-convcolonly (or one extras.collider declares) becomes UCX_X_00, numbered per render name in node order, box, sphere and capsule colliders UBX_, USP_ and UCP_; a drawn collider such as X-convcol keeps drawing as X and gains a collision-only UCX_X_NN sibling sharing its mesh; and an empty leaf node that is not a joint becomes SOCKET_<name>. For godot, UCX_X_NN, UBX_, USP_ and UCP_ meshes become X-convcolonly, -boxcolonly, -spherecolonly and -capsulecolonly, the copies past a render name's first numbered .001, .002 as Blender numbers duplicates and NSGo Game reads them; Godot has no socket convention, so sockets keep their names.
func EngineNamesGLB(glb []byte, opts EngineNamesOptions) ([]byte, EngineNamesReport, error) {
	engine := strings.ToLower(strings.TrimSpace(opts.Engine))
	rep := EngineNamesReport{Engine: engine}
	if !slices.Contains(EngineNamingEngines, engine) {
		return nil, rep, fmt.Errorf("engine %q is not one of %s", opts.Engine, strings.Join(EngineNamingEngines, ", "))
	}
	if engine == "godot" && opts.Asset != "" {
		return nil, rep, fmt.Errorf("an asset name applies to unreal only")
	}
	g, err := decodeGLBSocketDoc(glb)
	if err != nil {
		return nil, rep, err
	}
	n := len(g.nodes)
	raws := make([]map[string]json.RawMessage, n)
	for i, raw := range g.rawNodes {
		if err := json.Unmarshal(raw, &raws[i]); err != nil {
			return nil, rep, fmt.Errorf("parse GLB node %d: %w", i, err)
		}
	}
	rename := func(i int, to, role string) {
		rep.Renamed = append(rep.Renamed, EngineRename{Node: i, From: g.nodes[i].Name, To: to, Role: role})
		g.nodes[i].Name = to
		raws[i]["name"], _ = json.Marshal(to)
	}
	if engine == "godot" {
		seen := map[string]int{}
		for i := range n {
			m := unrealColliderName.FindStringSubmatch(g.nodes[i].Name)
			if m == nil || g.nodes[i].Mesh == nil {
				continue
			}
			rep.Colliders++
			to := m[2] + godotColliderSuffixes[strings.ToUpper(m[1])]
			if k := seen[m[2]]; k > 0 {
				to += fmt.Sprintf(".%03d", k)
			}
			seen[m[2]]++
			rename(i, to, "collider")
		}
	} else {
		numbers := map[string]int{}
		next := func(base string) string {
			k := numbers[base]
			numbers[base]++
			return fmt.Sprintf("_%02d", k)
		}
		// Collision meshes already named for Unreal hold their numbers, so the renamed ones count on from them.
		for i := range n {
			if m := unrealColliderName.FindStringSubmatch(g.nodes[i].Name); m != nil && g.nodes[i].Mesh != nil {
				rep.Colliders++
				k, _ := strconv.Atoi(m[3])
				numbers[m[2]] = max(numbers[m[2]], k+1)
			}
		}
		for i := range n {
			nd := g.nodes[i]
			if nd.Mesh == nil || unrealColliderName.MatchString(nd.Name) {
				continue
			}
			gn := gltf.Node{Name: nd.Name, Mesh: *nd.Mesh}
			if raw, ok := raws[i]["extras"]; ok {
				gn.Extras = raw
			}
			info, ok, perr := gltf.ParseNodeCollider(gn)
			if perr != nil || !ok {
				continue
			}
			rep.Colliders++
			base := info.BaseName
			if base == "" {
				base = nd.Name
			}
			render := base
			if opts.Asset != "" {
				render = opts.Asset
			}
			to := unrealColliderPrefixes[info.Kind] + "_" + render + next(render)
			if info.Kind == gltf.ColliderTriMesh {
				rep.Losses = append(rep.Losses, EngineNameLoss{Node: nd.Name, Message: fmt.Sprintf("%s is a triangle-mesh collider, which Unreal's naming has no prefix for: as %s it imports as the convex hull of its triangles, so split a concave one into hulls first (kiln collision -mode decompose)", nd.Name, to)})
			}
			if info.IsTrigger {
				rep.Losses = append(rep.Losses, EngineNameLoss{Node: nd.Name, Message: fmt.Sprintf("%s is a trigger, which Unreal's collision naming cannot mark: %s imports as a solid collider, so set its collision profile to a trigger in Unreal", nd.Name, to)})
			}
			if !info.Draw {
				rename(i, to, "collider")
				continue
			}
			// A drawn collider keeps drawing under its base name, and a collision-only copy of its mesh beside it carries the collision.
			if base != nd.Name {
				rename(i, base, "render")
			}
			copyNode := map[string]json.RawMessage{}
			for _, key := range []string{"mesh", "matrix", "translation", "rotation", "scale"} {
				if v, ok := raws[i][key]; ok {
					copyNode[key] = v
				}
			}
			copyNode["name"], _ = json.Marshal(to)
			idx := len(g.nodes)
			raws = append(raws, copyNode)
			g.nodes = append(g.nodes, glbNodeView{Name: to, Mesh: nd.Mesh})
			g.parents = append(g.parents, -1)
			g.rawNodes = append(g.rawNodes, nil)
			if err := g.attachSibling(idx, i, raws); err != nil {
				return nil, rep, err
			}
			rep.Added = append(rep.Added, EngineRename{Node: idx, From: base, To: to, Role: "collider"})
		}
		for i := range n {
			if !g.isSocketNode(i) {
				continue
			}
			if ext, ok := raws[i]["extensions"]; ok && strings.Contains(string(ext), "KHR_lights_punctual") {
				continue
			}
			rep.Sockets++
			if !isSocketPrefix(g.nodes[i].Name) && g.nodes[i].Name != "" {
				rename(i, "SOCKET_"+g.nodes[i].Name, "socket")
			}
		}
	}
	for i := range g.nodes {
		raw, err := json.Marshal(raws[i])
		if err != nil {
			return nil, rep, err
		}
		g.rawNodes[i] = raw
	}
	out, err := g.encode()
	if err != nil {
		return nil, rep, err
	}
	return out, rep, nil
}

// attachSibling places node idx under the parent of node of, or among the scene's roots when of is one, updating raws, the decoded nodes' JSON objects.
func (g *glbSocketDoc) attachSibling(idx, of int, raws []map[string]json.RawMessage) error {
	p := g.parents[of]
	g.parents[idx] = p
	if p < 0 {
		g.sceneNodes = append(g.sceneNodes, idx)
		return nil
	}
	g.nodes[p].Children = append(g.nodes[p].Children, idx)
	cb, err := json.Marshal(g.nodes[p].Children)
	if err != nil {
		return err
	}
	raws[p]["children"] = cb
	return nil
}
