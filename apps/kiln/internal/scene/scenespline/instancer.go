package scenespline

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"path"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultInstancerCellSize is the default XZ spatial cell size in metres.
	DefaultInstancerCellSize = 16.0
	// DefaultInstancerCount is the default instance count for procedural scatter instancing.
	DefaultInstancerCount = 100
	// DefaultInstancerAreaW is the default procedural scatter width (X) in metres.
	DefaultInstancerAreaW = 20.0
	// DefaultInstancerAreaD is the default procedural scatter depth (Z) in metres.
	DefaultInstancerAreaD = 20.0
	// InstancerManifestVersion is the schema version of instances.json.
	InstancerManifestVersion = 1
)

// InstancerLayout selects the per-instance binary/JSON transform layout.
type InstancerLayout string

const (
	// InstancerLayoutTRS packs 10 float32s per instance: tx,ty,tz, qx,qy,qz,qw, sx,sy,sz (40 bytes).
	InstancerLayoutTRS InstancerLayout = "trs"
	// InstancerLayoutMat4 packs 16 float32s per instance: column-major 4x4 matrix (64 bytes).
	InstancerLayoutMat4 InstancerLayout = "mat4"
)

// ParseInstancerLayout parses a -layout flag value.
func ParseInstancerLayout(s string) (InstancerLayout, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", string(InstancerLayoutTRS):
		return InstancerLayoutTRS, nil
	case string(InstancerLayoutMat4):
		return InstancerLayoutMat4, nil
	default:
		return "", fmt.Errorf("want trs or mat4, got %q", s)
	}
}

// FloatsPerInstance returns the number of float32 values packed per instance for l.
func (l InstancerLayout) FloatsPerInstance() int {
	if l == InstancerLayoutMat4 {
		return 16
	}
	return 10
}

// StrideBytes returns the byte stride per instance for l.
func (l InstancerLayout) StrideBytes() int {
	return l.FloatsPerInstance() * 4
}

// InstancerOptions configures GPU instancing batching and manifest/buffer emission.
type InstancerOptions struct {
	// CellSize is the 2D (XZ) spatial cell edge length in metres (<= 0 disables spatial subdivision).
	CellSize float64
	// Layout selects trs (10 float32s) or mat4 (16 float32s column-major).
	Layout InstancerLayout
	// Binary packs transforms into instances.bin and omits inline instances from instances.json.
	Binary bool
	// BinaryFile is the relative binary filename recorded in instances.json (default "instances.bin").
	BinaryFile string
	// Source is recorded in instances.json as the input source identifier.
	Source string
}

// ProceduralInstancerOptions configures procedural scatter GPU instancing without a scene file.
type ProceduralInstancerOptions struct {
	InstancerOptions
	// PrototypeID optionally overrides the batch prototype identifier.
	PrototypeID string
	// PrototypeURI is the prototype asset path or identifier recorded in the manifest.
	PrototypeURI string
	// Prototype is the optional loaded prototype scene used for local bounds and EXT_mesh_gpu_instancing export.
	Prototype *sceneclothedit1.Scene
	// Count is the target number of placed instances (<= 0 defaults to DefaultInstancerCount).
	Count int
	// AreaW and AreaD are the X and Z dimensions in metres centered at the origin (<= 0 defaults to 20).
	AreaW float64
	AreaD float64
	// MinDist is the minimum XZ Poisson-disk spacing in metres (0 disables spacing).
	MinDist float64
	// ScaleMin and ScaleMax bound uniform random scale per instance (0,0 defaults to 1,1).
	ScaleMin float64
	ScaleMax float64
	// YawRandom applies uniform random Y-axis rotation in [0, 360) degrees per instance.
	YawRandom bool
	// Seed seeds the deterministic PCG PRNG.
	Seed int64
	// Cluster distributes points around N seeded spatial cluster centers inside the area (0 disables clustering).
	Cluster int
}

// InstanceTransform is one instance's world-space TRS (and optional column-major mat4).
type InstanceTransform struct {
	Object   string     `json:"object,omitempty"`
	Position [3]float64 `json:"position"`
	Rotation [4]float64 `json:"rotation"`
	Scale    [3]float64 `json:"scale"`
	Matrix   []float64  `json:"matrix,omitempty"`
	Cluster  *int       `json:"cluster,omitempty"`
}

// InstanceCell describes one contiguous spatial cell slice of a prototype batch.
type InstanceCell struct {
	ID             string          `json:"id"`
	Cell           []int           `json:"cell"`
	FirstInstance  int             `json:"firstInstance"`
	InstanceCount  int             `json:"instanceCount"`
	Bounds         *scenecore4.Box `json:"bounds"`
	BoundingSphere [4]float64      `json:"boundingSphere"`
}

// InstanceBatch describes one GPU-instanced draw batch for a single prototype.
type InstanceBatch struct {
	PrototypeID      string              `json:"prototypeId"`
	PrototypeURI     string              `json:"prototypeUri"`
	InstanceCount    int                 `json:"instanceCount"`
	PartsPerInstance int                 `json:"partsPerInstance"`
	BeforeDrawCalls  int                 `json:"beforeDrawCalls"`
	AfterDrawCalls   int                 `json:"afterDrawCalls"`
	LocalBounds      *scenecore4.Box     `json:"localBounds,omitempty"`
	Bounds           *scenecore4.Box     `json:"bounds"`
	BoundingSphere   [4]float64          `json:"boundingSphere"`
	BufferOffset     *int                `json:"bufferOffset,omitempty"`
	BufferLength     int                 `json:"bufferLength,omitempty"`
	BufferStride     int                 `json:"bufferStride,omitempty"`
	Cells            []InstanceCell      `json:"cells"`
	Instances        []InstanceTransform `json:"instances,omitempty"`
}

// InstancerBufferInfo describes the packed binary transform buffer (instances.bin).
type InstancerBufferInfo struct {
	File              string `json:"file"`
	Layout            string `json:"layout"`
	ByteLength        int    `json:"byteLength"`
	StrideBytes       int    `json:"strideBytes"`
	FloatsPerInstance int    `json:"floatsPerInstance"`
}

// InstancerManifest is the top-level JSON manifest written to instances.json.
type InstancerManifest struct {
	FormatVersion          int                  `json:"formatVersion"`
	Source                 string               `json:"source"`
	Layout                 string               `json:"layout"`
	CellSize               float64              `json:"cellSize"`
	TotalInstances         int                  `json:"totalInstances"`
	PrototypeCount         int                  `json:"prototypeCount"`
	BeforeDrawCalls        int                  `json:"beforeDrawCalls"`
	AfterDrawCalls         int                  `json:"afterDrawCalls"`
	DrawCallReductionRatio float64              `json:"drawCallReductionRatio"`
	Bounds                 *scenecore4.Box      `json:"bounds,omitempty"`
	BoundingSphere         [4]float64           `json:"boundingSphere"`
	Buffer                 *InstancerBufferInfo `json:"buffer,omitempty"`
	Batches                []InstanceBatch      `json:"batches"`
}

type instancerPrototype struct {
	id          string
	uri         string
	parts       []scenemodel.Part
	localAABB   math3d.AABB
	hasLocalBox bool
	instances   []InstanceTransform
}

// InstancerResult holds the computed manifest, optional binary buffer, and internal prototype geometry for GLB export.
type InstancerResult struct {
	Manifest   InstancerManifest
	Bin        []byte
	prototypes []*instancerPrototype
}

// BuildInstancerFromScene groups repeated mesh and model prototypes in sc into GPU instanced draw batches.
func BuildInstancerFromScene(sc *sceneclothedit1.Scene, opts InstancerOptions) (*InstancerResult, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("scene: nil built scene")
	}
	if err := normalizeInstancerOptions(&opts); err != nil {
		return nil, err
	}
	if opts.Source == "" {
		opts.Source = sc.Path
	}

	type protoGroup struct {
		id              string
		uri             string
		instanceOrder   []*scene3d.Node
		instanceDrawers map[*scene3d.Node][]*scenemodel.Drawable
		instanceNames   map[*scene3d.Node]string
	}
	groups := map[string]*protoGroup{}
	var groupKeys []string
	getGroup := func(key, id, uri string) *protoGroup {
		g, ok := groups[key]
		if !ok {
			g = &protoGroup{
				id:              id,
				uri:             uri,
				instanceDrawers: map[*scene3d.Node][]*scenemodel.Drawable{},
				instanceNames:   map[*scene3d.Node]string{},
			}
			groups[key] = g
			groupKeys = append(groupKeys, key)
		}
		return g
	}

	classify := newPrototypeClassifier(sc)
	for di, d := range sc.Built.Drawables {
		p, ok := classify.InternalDrawable(di, d)
		if !ok {
			continue
		}
		key, protoID, protoURI, instNode, objName := p.key, p.id, p.uri, p.node, p.name

		g := getGroup(key, protoID, protoURI)
		if _, seen := g.instanceDrawers[instNode]; !seen {
			g.instanceOrder = append(g.instanceOrder, instNode)
			g.instanceNames[instNode] = objName
		}
		g.instanceDrawers[instNode] = append(g.instanceDrawers[instNode], d)
	}

	if len(groups) == 0 {
		return nil, errors.New("scene: no visible geometry found for GPU instancing")
	}

	sort.Slice(groupKeys, func(i, j int) bool {
		gi, gj := groups[groupKeys[i]], groups[groupKeys[j]]
		if gi.id != gj.id {
			return gi.id < gj.id
		}
		return groupKeys[i] < groupKeys[j]
	})

	// Ensure prototype IDs are unique when two distinct geometry signatures share an object name.
	idCounts := map[string]int{}
	for _, k := range groupKeys {
		idCounts[groups[k].id]++
	}
	idSeen := map[string]int{}

	protos := make([]*instancerPrototype, 0, len(groupKeys))
	for _, k := range groupKeys {
		g := groups[k]
		pid := g.id
		if idCounts[pid] > 1 {
			idSeen[pid]++
			pid = fmt.Sprintf("%s_%d", pid, idSeen[pid])
		}

		// Extract local-space prototype parts from the first instance.
		firstNode := g.instanceOrder[0]
		localParts, localAABB, hasLocal := extractPrototypeLocalParts(firstNode, g.instanceDrawers[firstNode], classify.partNames)

		insts := make([]InstanceTransform, 0, len(g.instanceOrder))
		for _, node := range g.instanceOrder {
			wm := node.WorldMatrix()
			pos, rot, scl, ok := wm.Decompose()
			if !ok {
				pos = math3d.Vec3{X: wm[12], Y: wm[13], Z: wm[14]}
				rot = math3d.QuatIdentity()
				scl = math3d.Vec3{X: 1, Y: 1, Z: 1}
			}
			q := instancerCanonicalQuat([4]float64{float64(rot.X), float64(rot.Y), float64(rot.Z), float64(rot.W)})
			insts = append(insts, InstanceTransform{
				Object:   g.instanceNames[node],
				Position: [3]float64{scenescatter.Round6(float64(pos.X)), scenescatter.Round6(float64(pos.Y)), scenescatter.Round6(float64(pos.Z))},
				Rotation: [4]float64{scenescatter.Round6(q[0]), scenescatter.Round6(q[1]), scenescatter.Round6(q[2]), scenescatter.Round6(q[3])},
				Scale:    [3]float64{scenescatter.Round6(float64(scl.X)), scenescatter.Round6(float64(scl.Y)), scenescatter.Round6(float64(scl.Z))},
			})
		}

		protos = append(protos, &instancerPrototype{
			id:          pid,
			uri:         g.uri,
			parts:       localParts,
			localAABB:   localAABB,
			hasLocalBox: hasLocal,
			instances:   insts,
		})
	}

	return finalizeInstancer(protos, opts)
}

// drawablePrototype is the prototype a drawable draws a placement of: key groups it with the drawables of the other placements of the same model or primitive (for any other geometry, of the same geometry), id and uri name the prototype, node places it and name names that placement.
type drawablePrototype struct {
	key, id, uri string
	node         *scene3d.Node
	name         string
}

// prototypeClassifier sorts the drawables of one built scene into prototypes.
type prototypeClassifier struct {
	built     *scenemodel.Built
	docByID   map[string]*sceneformat.ObjectDoc
	partNames map[*scenemodel.Part]string
	texCache  map[*scenemodel.Texture][32]byte
}

func newPrototypeClassifier(sc *sceneclothedit1.Scene) *prototypeClassifier {
	c := &prototypeClassifier{built: sc.Built, docByID: map[string]*sceneformat.ObjectDoc{}, texCache: map[*scenemodel.Texture][32]byte{}}
	if sc.Doc != nil {
		scenefbx.WalkDoc(sc.Doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
			if o.ID != "" {
				c.docByID[o.ID] = o
			}
		})
	}
	c.partNames, _ = scenelod.ResolveGLTFMaterials(sc.Built)
	return c
}

// drawable classifies d, the di-th drawable, reporting false for a hidden drawable or one without geometry.
func (c *prototypeClassifier) InternalDrawable(di int, d *scenemodel.Drawable) (drawablePrototype, bool) {
	if d == nil || (d.Node != nil && !scenecore4.NodeChainVisible(d.Node)) {
		return drawablePrototype{}, false
	}
	if !drawableHasGeometry(d) {
		return drawablePrototype{}, false
	}

	var key, protoID, protoURI string
	var instNode *scene3d.Node
	var objName string

	if od, ok := c.docByID[d.Object]; ok && (od.Model != "" || od.Mesh != "") {
		if od.Model != "" {
			protoURI = path.Clean(strings.ReplaceAll(od.Model, "\\", "/"))
			if od.ModelNode != "" {
				protoURI += "#node=" + od.ModelNode
			} else if od.ModelMesh != "" {
				protoURI += "#mesh=" + od.ModelMesh
			}
			if od.Material != "" {
				protoURI += "@" + od.Material
			}
			protoID = protoURI
			key = "model:" + protoURI
		} else {
			protoURI = "primitive:" + od.Mesh
			if od.Material != "" {
				protoURI += "@" + od.Material
			}
			protoID = protoURI
			key = "prim:" + protoURI
		}

		if od.Array != nil {
			instNode = findArrayCopyNode(d.Node, od.ID)
			if instNode != nil {
				objName = instNode.Name
			}
		}
		if instNode == nil {
			if n, ok := c.built.Objects[od.ID]; ok && n != nil {
				instNode = n
			} else {
				instNode = d.Node
			}
			objName = od.ID
		}
	} else {
		sig := drawableGeometrySignature(d, c.partNames, c.texCache)
		key = "mesh:" + sig
		if d.Object != "" {
			protoID = d.Object
		} else {
			protoID = "mesh_" + sig[:8]
		}
		protoURI = "mesh:" + sig[:12]
		instNode = d.Node
		objName = d.Object
		if objName == "" && d.Node != nil {
			objName = d.Node.Name
		}
		if objName == "" {
			objName = fmt.Sprintf("drawable_%04d", di)
		}
	}

	if instNode == nil {
		instNode = scene3d.NewNode(objName)
	}
	return drawablePrototype{key: key, id: protoID, uri: protoURI, node: instNode, name: objName}, true
}

// BuildInstancerProcedural generates deterministic procedural scatter instances for a prototype
// and packs them into GPU instanced batches.
func BuildInstancerProcedural(opts ProceduralInstancerOptions) (*InstancerResult, error) {
	if err := normalizeInstancerOptions(&opts.InstancerOptions); err != nil {
		return nil, err
	}
	count := opts.Count
	if count == 0 {
		count = DefaultInstancerCount
	}
	if count < 0 {
		return nil, fmt.Errorf("scene: instance count must be positive, got %d", opts.Count)
	}
	areaW := opts.AreaW
	if areaW == 0 {
		areaW = DefaultInstancerAreaW
	}
	areaD := opts.AreaD
	if areaD == 0 {
		areaD = DefaultInstancerAreaD
	}
	if areaW <= 0 || math.IsNaN(areaW) || math.IsInf(areaW, 0) ||
		areaD <= 0 || math.IsNaN(areaD) || math.IsInf(areaD, 0) {
		return nil, fmt.Errorf("scene: area dimensions must be positive and finite, got %v,%v", opts.AreaW, opts.AreaD)
	}
	if opts.MinDist < 0 || math.IsNaN(opts.MinDist) || math.IsInf(opts.MinDist, 0) {
		return nil, fmt.Errorf("scene: min-dist must be finite and >= 0, got %v", opts.MinDist)
	}
	if opts.Cluster < 0 {
		return nil, fmt.Errorf("scene: cluster count must be >= 0, got %d", opts.Cluster)
	}

	scaleMin, scaleMax := opts.ScaleMin, opts.ScaleMax
	if scaleMin == 0 && scaleMax == 0 {
		scaleMin, scaleMax = 1, 1
	}
	if scaleMin <= 0 || math.IsNaN(scaleMin) || math.IsInf(scaleMin, 0) ||
		scaleMax <= 0 || math.IsNaN(scaleMax) || math.IsInf(scaleMax, 0) ||
		scaleMin > scaleMax {
		return nil, fmt.Errorf("scene: scale range must satisfy 0 < min <= max, got %v,%v", opts.ScaleMin, opts.ScaleMax)
	}

	if opts.Source == "" {
		opts.Source = "procedural"
	}
	protoURI := strings.TrimSpace(opts.PrototypeURI)
	if protoURI == "" {
		protoURI = "prototype"
	}
	protoID := strings.TrimSpace(opts.PrototypeID)
	if protoID == "" {
		protoID = protoURI
	}

	var localParts []scenemodel.Part
	localAABB := math3d.AABBEmpty()
	hasLocal := false
	if opts.Prototype != nil && opts.Prototype.Built != nil {
		localParts, localAABB, hasLocal = extractScenePrototypeParts(opts.Prototype.Built)
	}

	rng := rand.New(rand.NewPCG(uint64(opts.Seed), uint64(opts.Seed)^0x9e3779b97f4a7c15))

	halfW := areaW * 0.5
	halfD := areaD * 0.5

	type clusterCenter struct {
		x, z float64
	}
	var clusters []clusterCenter
	var clusterSigma float64
	if opts.Cluster > 0 {
		clusters = make([]clusterCenter, opts.Cluster)
		marginX := areaW * 0.1
		marginZ := areaD * 0.1
		spanX := areaW - 2*marginX
		spanZ := areaD - 2*marginZ
		if spanX <= 0 {
			spanX = areaW
			marginX = 0
		}
		if spanZ <= 0 {
			spanZ = areaD
			marginZ = 0
		}
		for i := range opts.Cluster {
			clusters[i] = clusterCenter{
				x: -halfW + marginX + rng.Float64()*spanX,
				z: -halfD + marginZ + rng.Float64()*spanZ,
			}
		}
		clusterSigma = min(areaW, areaD) / (2.5 * math.Sqrt(float64(opts.Cluster)))
		if clusterSigma < 0.25 {
			clusterSigma = 0.25
		}
	}

	usePoisson := opts.MinDist > 0
	minDistSq := opts.MinDist * opts.MinDist
	type gridKey2D struct{ ix, iz int64 }
	var grid map[gridKey2D][][2]float64
	if usePoisson {
		grid = make(map[gridKey2D][][2]float64, count)
	}

	maxAttempts := max(count*30, 1000)
	maxConsecutiveRejects := max(count*15, 2000)
	consecutiveRejects := 0

	insts := make([]InstanceTransform, 0, count)
	for attempt := 0; attempt < maxAttempts && len(insts) < count; attempt++ {
		var x, z float64
		var clusterPtr *int
		if len(clusters) > 0 {
			ci := rng.IntN(len(clusters))
			c := clusters[ci]
			gx, gz := boxMuller2D(rng)
			x = instancerClamp(c.x+gx*clusterSigma, -halfW, halfW)
			z = instancerClamp(c.z+gz*clusterSigma, -halfD, halfD)
			ciCopy := ci
			clusterPtr = &ciCopy
		} else {
			x = -halfW + rng.Float64()*areaW
			z = -halfD + rng.Float64()*areaD
		}

		if usePoisson {
			cell := gridKey2D{
				ix: int64(math.Floor(x / opts.MinDist)),
				iz: int64(math.Floor(z / opts.MinDist)),
			}
			conflict := false
			for dx := int64(-1); dx <= 1 && !conflict; dx++ {
				for dz := int64(-1); dz <= 1 && !conflict; dz++ {
					for _, prev := range grid[gridKey2D{cell.ix + dx, cell.iz + dz}] {
						ddx := x - prev[0]
						ddz := z - prev[1]
						if ddx*ddx+ddz*ddz < minDistSq {
							conflict = true
							break
						}
					}
				}
			}
			if conflict {
				consecutiveRejects++
				if consecutiveRejects >= maxConsecutiveRejects {
					break
				}
				continue
			}
			grid[cell] = append(grid[cell], [2]float64{x, z})
		}
		consecutiveRejects = 0

		q := [4]float64{0, 0, 0, 1}
		if opts.YawRandom {
			yaw := rng.Float64() * 2 * math.Pi
			q = instancerCanonicalQuat([4]float64{0, math.Sin(yaw * 0.5), 0, math.Cos(yaw * 0.5)})
		}

		s := scaleMin
		if scaleMax > scaleMin {
			s = scaleMin + rng.Float64()*(scaleMax-scaleMin)
		}
		rs := scenescatter.Round6(s)

		insts = append(insts, InstanceTransform{
			Object:   fmt.Sprintf("instance_%04d", len(insts)),
			Position: [3]float64{scenescatter.Round6(x), 0, scenescatter.Round6(z)},
			Rotation: [4]float64{scenescatter.Round6(q[0]), scenescatter.Round6(q[1]), scenescatter.Round6(q[2]), scenescatter.Round6(q[3])},
			Scale:    [3]float64{rs, rs, rs},
			Cluster:  clusterPtr,
		})
	}

	if len(insts) == 0 {
		return nil, errors.New("scene: procedural instancer placed zero instances")
	}

	proto := &instancerPrototype{
		id:          protoID,
		uri:         protoURI,
		parts:       localParts,
		localAABB:   localAABB,
		hasLocalBox: hasLocal,
		instances:   insts,
	}

	return finalizeInstancer([]*instancerPrototype{proto}, opts.InstancerOptions)
}

func normalizeInstancerOptions(opts *InstancerOptions) error {
	if math.IsNaN(opts.CellSize) || math.IsInf(opts.CellSize, 0) || opts.CellSize < 0 {
		return fmt.Errorf("scene: cell size must be finite and >= 0, got %v", opts.CellSize)
	}
	layout, err := ParseInstancerLayout(string(opts.Layout))
	if err != nil {
		return fmt.Errorf("scene: invalid instancer layout: %w", err)
	}
	opts.Layout = layout
	if opts.BinaryFile == "" {
		opts.BinaryFile = "instances.bin"
	}
	return nil
}

func finalizeInstancer(protos []*instancerPrototype, opts InstancerOptions) (*InstancerResult, error) {
	stride := opts.Layout.StrideBytes()
	floatsPer := opts.Layout.FloatsPerInstance()

	var bin []byte
	batches := make([]InstanceBatch, 0, len(protos))
	totalInstances := 0
	totalBefore := 0
	totalAfter := 0
	totalAABB := math3d.AABBEmpty()
	hasTotalAABB := false
	var allCorners [][3]float64

	for _, proto := range protos {
		if len(proto.instances) == 0 {
			continue
		}

		// Group instances into 2D XZ spatial cells (or one cell when CellSize == 0).
		type cellKey struct{ ix, iz int }
		cellBuckets := map[cellKey][]InstanceTransform{}
		for _, inst := range proto.instances {
			var ck cellKey
			if opts.CellSize > 0 {
				ck = cellKey{
					ix: int(math.Floor(inst.Position[0] / opts.CellSize)),
					iz: int(math.Floor(inst.Position[2] / opts.CellSize)),
				}
			}
			cellBuckets[ck] = append(cellBuckets[ck], inst)
		}

		sortedCells := make([]cellKey, 0, len(cellBuckets))
		for ck := range cellBuckets {
			sortedCells = append(sortedCells, ck)
		}
		sort.Slice(sortedCells, func(i, j int) bool {
			if sortedCells[i].ix != sortedCells[j].ix {
				return sortedCells[i].ix < sortedCells[j].ix
			}
			return sortedCells[i].iz < sortedCells[j].iz
		})

		ordered := make([]InstanceTransform, 0, len(proto.instances))
		cells := make([]InstanceCell, 0, len(sortedCells))
		batchAABB := math3d.AABBEmpty()
		var batchCorners [][3]float64

		for _, ck := range sortedCells {
			bucket := cellBuckets[ck]
			firstIdx := len(ordered)
			cellAABB := math3d.AABBEmpty()
			var cellCorners [][3]float64

			for _, inst := range bucket {
				if opts.Layout == InstancerLayoutMat4 && !opts.Binary {
					m := instanceMat4(inst)
					matSlice := make([]float64, 16)
					for k := range 16 {
						matSlice[k] = scenescatter.Round6(float64(m[k]))
					}
					inst.Matrix = matSlice
				}
				ordered = append(ordered, inst)

				corners := instanceWorldCorners(inst, proto.localAABB, proto.hasLocalBox)
				for _, c := range corners {
					pt := math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])}
					cellAABB = cellAABB.ExpandPoint(pt)
					batchAABB = batchAABB.ExpandPoint(pt)
					totalAABB = totalAABB.ExpandPoint(pt)
					hasTotalAABB = true
				}
				cellCorners = append(cellCorners, corners...)
				batchCorners = append(batchCorners, corners...)
				allCorners = append(allCorners, corners...)
			}

			cells = append(cells, InstanceCell{
				ID:             fmt.Sprintf("cell_%d_%d", ck.ix, ck.iz),
				Cell:           []int{ck.ix, ck.iz},
				FirstInstance:  firstIdx,
				InstanceCount:  len(bucket),
				Bounds:         scenescatter.InternalBox(cellAABB),
				BoundingSphere: computeBoundingSphere(cellCorners),
			})
		}

		// Store cell-contiguous order back onto prototype so GLB export matches instances.json / instances.bin.
		proto.instances = ordered

		partsPer := len(proto.parts)
		if partsPer == 0 {
			partsPer = 1
		}
		before := len(ordered) * partsPer
		after := partsPer

		batch := InstanceBatch{
			PrototypeID:      proto.id,
			PrototypeURI:     proto.uri,
			InstanceCount:    len(ordered),
			PartsPerInstance: partsPer,
			BeforeDrawCalls:  before,
			AfterDrawCalls:   after,
			Bounds:           scenescatter.InternalBox(batchAABB),
			BoundingSphere:   computeBoundingSphere(batchCorners),
			Cells:            cells,
		}
		if proto.hasLocalBox {
			batch.LocalBounds = scenescatter.InternalBox(proto.localAABB)
		}

		if opts.Binary {
			off := len(bin)
			batch.BufferOffset = &off
			batch.BufferLength = len(ordered) * stride
			batch.BufferStride = stride
			bin = appendPackedInstances(bin, ordered, opts.Layout)
		} else {
			batch.Instances = ordered
		}

		batches = append(batches, batch)
		totalInstances += len(ordered)
		totalBefore += before
		totalAfter += after
	}

	ratio := 1.0
	if totalAfter > 0 {
		ratio = scenescatter.Round4(float64(totalBefore) / float64(totalAfter))
	}

	manifest := InstancerManifest{
		FormatVersion:          InstancerManifestVersion,
		Source:                 opts.Source,
		Layout:                 string(opts.Layout),
		CellSize:               opts.CellSize,
		TotalInstances:         totalInstances,
		PrototypeCount:         len(batches),
		BeforeDrawCalls:        totalBefore,
		AfterDrawCalls:         totalAfter,
		DrawCallReductionRatio: ratio,
		BoundingSphere:         computeBoundingSphere(allCorners),
		Batches:                batches,
	}
	if hasTotalAABB {
		manifest.Bounds = scenescatter.InternalBox(totalAABB)
	}
	if opts.Binary {
		manifest.Buffer = &InstancerBufferInfo{
			File:              opts.BinaryFile,
			Layout:            string(opts.Layout),
			ByteLength:        len(bin),
			StrideBytes:       stride,
			FloatsPerInstance: floatsPer,
		}
	}

	return &InstancerResult{
		Manifest:   manifest,
		Bin:        bin,
		prototypes: protos,
	}, nil
}

// ExportInstancedGLB builds a self-contained binary glTF 2.0 (.glb) using the
// Khronos EXT_mesh_gpu_instancing extension with TRANSLATION, ROTATION, and SCALE accessors.
func ExportInstancedGLB(res *InstancerResult) ([]byte, error) {
	if res == nil || len(res.prototypes) == 0 {
		return nil, errors.New("scene: no instanced batches to export")
	}

	root := scene3d.NewNode("main")
	protoBuilt := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}

	var nextMeshID uint32 = 1
	var nextMatID uint32 = 1
	matIDs := map[scenemodel.Material]uint32{}

	nodeNames := make([]string, len(res.prototypes))
	for i, proto := range res.prototypes {
		if len(proto.parts) == 0 {
			return nil, fmt.Errorf("scene: prototype %q has no mesh geometry to export as EXT_mesh_gpu_instancing GLB", proto.id)
		}
		nodeName := fmt.Sprintf("instancer_%03d_%s", i, sanitizeInstancerNodeName(proto.id))
		nodeNames[i] = nodeName
		node := scene3d.NewNode(nodeName)
		if err := root.AddChild(node); err != nil {
			return nil, err
		}
		protoBuilt.Objects[nodeName] = node

		parts := make([]scenemodel.Part, len(proto.parts))
		for pi, p := range proto.parts {
			p.MeshID = nextMeshID
			nextMeshID++
			mid, ok := matIDs[p.Material]
			if !ok {
				mid = nextMatID
				nextMatID++
				matIDs[p.Material] = mid
			}
			p.MaterialID = mid
			parts[pi] = p
		}
		protoBuilt.Drawables = append(protoBuilt.Drawables, &scenemodel.Drawable{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		})
	}
	protoBuilt.Meshes = int(nextMeshID - 1)
	protoBuilt.Materials = int(nextMatID - 1)

	baseGLB, _, err := sceneexportglb.ExportGLB(protoBuilt, nil)
	if err != nil {
		return nil, fmt.Errorf("scene: export prototype GLB: %w", err)
	}

	return patchGLBWithGPUInstancing(baseGLB, res.prototypes, nodeNames)
}

func patchGLBWithGPUInstancing(glb []byte, protos []*instancerPrototype, nodeNames []string) ([]byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("scene: base GLB missing JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("scene: base GLB has truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("scene: base GLB has malformed BIN chunk")
		}
		bin = append([]byte(nil), rest[8:8+bLen]...)
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, fmt.Errorf("scene: decode base GLB JSON: %w", err)
	}

	var (
		buffers        []map[string]json.RawMessage
		bufferViews    []json.RawMessage
		accessors      []json.RawMessage
		gnodes         []map[string]json.RawMessage
		extensionsUsed []string
	)
	for key, dst := range map[string]any{
		"buffers":        &buffers,
		"bufferViews":    &bufferViews,
		"accessors":      &accessors,
		"nodes":          &gnodes,
		"extensionsUsed": &extensionsUsed,
	} {
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, fmt.Errorf("scene: decode GLB %s: %w", key, err)
			}
		}
	}
	if len(buffers) == 0 {
		buffers = []map[string]json.RawMessage{{}}
	}

	nodeByName := map[string]int{}
	for i, n := range gnodes {
		var name string
		if raw, ok := n["name"]; ok {
			_ = json.Unmarshal(raw, &name)
		}
		if name != "" {
			nodeByName[name] = i
		}
	}

	appendBufferView := func(data []byte) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		bin = append(bin, data...)
		bv, _ := json.Marshal(map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(data),
		})
		idx := len(bufferViews)
		bufferViews = append(bufferViews, bv)
		return idx
	}

	appendAccessor := func(bvIdx, count int, accType string, minVals, maxVals []float32) int {
		acc := map[string]any{
			"bufferView":    bvIdx,
			"componentType": 5126, // FLOAT
			"count":         count,
			"type":          accType,
		}
		if len(minVals) > 0 && len(maxVals) > 0 {
			acc["min"] = minVals
			acc["max"] = maxVals
		}
		raw, _ := json.Marshal(acc)
		idx := len(accessors)
		accessors = append(accessors, raw)
		return idx
	}

	for i, proto := range protos {
		nodeIdx, ok := nodeByName[nodeNames[i]]
		if !ok {
			return nil, fmt.Errorf("scene: prototype node %q not found in exported GLB", nodeNames[i])
		}
		n := len(proto.instances)
		tBuf := make([]byte, n*3*4)
		rBuf := make([]byte, n*4*4)
		sBuf := make([]byte, n*3*4)

		tMin := []float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}
		tMax := []float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
		sMin := []float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}
		sMax := []float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}

		for j, inst := range proto.instances {
			for k := range 3 {
				tv := float32(inst.Position[k])
				binary.LittleEndian.PutUint32(tBuf[(j*3+k)*4:], math.Float32bits(tv))
				if tv < tMin[k] {
					tMin[k] = tv
				}
				if tv > tMax[k] {
					tMax[k] = tv
				}

				sv := float32(inst.Scale[k])
				binary.LittleEndian.PutUint32(sBuf[(j*3+k)*4:], math.Float32bits(sv))
				if sv < sMin[k] {
					sMin[k] = sv
				}
				if sv > sMax[k] {
					sMax[k] = sv
				}
			}
			for k := range 4 {
				rv := float32(inst.Rotation[k])
				binary.LittleEndian.PutUint32(rBuf[(j*4+k)*4:], math.Float32bits(rv))
			}
		}

		tBV := appendBufferView(tBuf)
		rBV := appendBufferView(rBuf)
		sBV := appendBufferView(sBuf)

		tAcc := appendAccessor(tBV, n, "VEC3", tMin, tMax)
		rAcc := appendAccessor(rBV, n, "VEC4", nil, nil)
		sAcc := appendAccessor(sBV, n, "VEC3", sMin, sMax)

		var exts map[string]json.RawMessage
		if raw, has := gnodes[nodeIdx]["extensions"]; has {
			_ = json.Unmarshal(raw, &exts)
		}
		if exts == nil {
			exts = map[string]json.RawMessage{}
		}
		extBody, _ := json.Marshal(map[string]any{
			"attributes": map[string]int{
				"TRANSLATION": tAcc,
				"ROTATION":    rAcc,
				"SCALE":       sAcc,
			},
		})
		exts["EXT_mesh_gpu_instancing"] = extBody
		extsRaw, _ := json.Marshal(exts)
		gnodes[nodeIdx]["extensions"] = extsRaw
	}

	hasExt := false
	for _, e := range extensionsUsed {
		if e == "EXT_mesh_gpu_instancing" {
			hasExt = true
			break
		}
	}
	if !hasExt {
		extensionsUsed = append(extensionsUsed, "EXT_mesh_gpu_instancing")
	}

	blRaw, _ := json.Marshal(len(bin))
	buffers[0]["byteLength"] = blRaw

	for key, val := range map[string]any{
		"buffers":        buffers,
		"bufferViews":    bufferViews,
		"accessors":      accessors,
		"nodes":          gnodes,
		"extensionsUsed": extensionsUsed,
	} {
		raw, err := json.Marshal(val)
		if err != nil {
			return nil, fmt.Errorf("scene: encode GLB %s: %w", key, err)
		}
		doc[key] = raw
	}

	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode instanced GLB JSON: %w", err)
	}
	return scenecore1.PackGLB(jsonBytes, bin), nil
}

func appendPackedInstances(dst []byte, insts []InstanceTransform, layout InstancerLayout) []byte {
	stride := layout.StrideBytes()
	start := len(dst)
	dst = append(dst, make([]byte, len(insts)*stride)...)
	for i, inst := range insts {
		off := start + i*stride
		if layout == InstancerLayoutMat4 {
			m := instanceMat4(inst)
			for k := range 16 {
				binary.LittleEndian.PutUint32(dst[off+k*4:], math.Float32bits(m[k]))
			}
		} else {
			vals := [10]float32{
				float32(inst.Position[0]), float32(inst.Position[1]), float32(inst.Position[2]),
				float32(inst.Rotation[0]), float32(inst.Rotation[1]), float32(inst.Rotation[2]), float32(inst.Rotation[3]),
				float32(inst.Scale[0]), float32(inst.Scale[1]), float32(inst.Scale[2]),
			}
			for k, v := range vals {
				binary.LittleEndian.PutUint32(dst[off+k*4:], math.Float32bits(v))
			}
		}
	}
	return dst
}

func instanceMat4(inst InstanceTransform) math3d.Mat4 {
	return math3d.TRS(
		math3d.Vec3{X: float32(inst.Position[0]), Y: float32(inst.Position[1]), Z: float32(inst.Position[2])},
		math3d.Quat{X: float32(inst.Rotation[0]), Y: float32(inst.Rotation[1]), Z: float32(inst.Rotation[2]), W: float32(inst.Rotation[3])},
		math3d.Vec3{X: float32(inst.Scale[0]), Y: float32(inst.Scale[1]), Z: float32(inst.Scale[2])},
	)
}

func instanceWorldCorners(inst InstanceTransform, localAABB math3d.AABB, hasLocal bool) [][3]float64 {
	if !hasLocal {
		return [][3]float64{inst.Position}
	}
	m := instanceMat4(inst)
	xs := [2]float32{localAABB.Min.X, localAABB.Max.X}
	ys := [2]float32{localAABB.Min.Y, localAABB.Max.Y}
	zs := [2]float32{localAABB.Min.Z, localAABB.Max.Z}
	corners := make([][3]float64, 0, 8)
	for _, x := range xs {
		for _, y := range ys {
			for _, z := range zs {
				p := m.TransformPoint(math3d.Vec3{X: x, Y: y, Z: z})
				corners = append(corners, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
			}
		}
	}
	return corners
}

// computeBoundingSphere computes a tight, conservative culling sphere [cx, cy, cz, r]
// guaranteed to contain every point in pts.
func computeBoundingSphere(pts [][3]float64) [4]float64 {
	if len(pts) == 0 {
		return [4]float64{0, 0, 0, 0}
	}
	minX, minY, minZ := pts[0][0], pts[0][1], pts[0][2]
	maxX, maxY, maxZ := minX, minY, minZ
	for _, p := range pts[1:] {
		if p[0] < minX {
			minX = p[0]
		}
		if p[0] > maxX {
			maxX = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
		if p[2] < minZ {
			minZ = p[2]
		}
		if p[2] > maxZ {
			maxZ = p[2]
		}
	}
	// Candidate 1: AABB center with exact max point distance.
	c1 := [3]float64{(minX + maxX) * 0.5, (minY + maxY) * 0.5, (minZ + maxZ) * 0.5}
	r1 := maxDistFromCenter(pts, c1)

	// Candidate 2: Ritter's bounding sphere seeded from the most separated axis pair.
	bestPair := [2][3]float64{pts[0], pts[0]}
	var minIdx, maxIdx [3]int
	for i, p := range pts {
		for axis := range 3 {
			if p[axis] < pts[minIdx[axis]][axis] {
				minIdx[axis] = i
			}
			if p[axis] > pts[maxIdx[axis]][axis] {
				maxIdx[axis] = i
			}
		}
	}
	bestDistSq := -1.0
	for axis := range 3 {
		a, b := pts[minIdx[axis]], pts[maxIdx[axis]]
		d2 := distSq3(a, b)
		if d2 > bestDistSq {
			bestDistSq = d2
			bestPair = [2][3]float64{a, b}
		}
	}
	c2 := [3]float64{
		(bestPair[0][0] + bestPair[1][0]) * 0.5,
		(bestPair[0][1] + bestPair[1][1]) * 0.5,
		(bestPair[0][2] + bestPair[1][2]) * 0.5,
	}
	r2 := math.Sqrt(max(bestDistSq, 0)) * 0.5
	for _, p := range pts {
		d2 := distSq3(p, c2)
		if d2 > r2*r2 {
			d := math.Sqrt(d2)
			newR := (r2 + d) * 0.5
			if d > 1e-12 {
				shift := (newR - r2) / d
				c2[0] += (p[0] - c2[0]) * shift
				c2[1] += (p[1] - c2[1]) * shift
				c2[2] += (p[2] - c2[2]) * shift
			}
			r2 = newR
		}
	}
	// Exact containment pass for Ritter's sphere.
	r2 = maxDistFromCenter(pts, c2)

	c := c1
	if r2 < r1 {
		c = c2
	}
	// Round center, then recompute exact radius from rounded center with tiny ceiling margin
	// so the serialized sphere strictly contains every corner.
	rc := [3]float64{scenescatter.Round6(c[0]), scenescatter.Round6(c[1]), scenescatter.Round6(c[2])}
	rr := maxDistFromCenter(pts, rc)
	rr = math.Ceil(rr*1e6) / 1e6
	return [4]float64{rc[0], rc[1], rc[2], rr}
}

func maxDistFromCenter(pts [][3]float64, c [3]float64) float64 {
	maxSq := 0.0
	for _, p := range pts {
		if d2 := distSq3(p, c); d2 > maxSq {
			maxSq = d2
		}
	}
	return math.Sqrt(maxSq)
}

func distSq3(a, b [3]float64) float64 {
	dx := a[0] - b[0]
	dy := a[1] - b[1]
	dz := a[2] - b[2]
	return dx*dx + dy*dy + dz*dz
}

func instancerCanonicalQuat(q [4]float64) [4]float64 {
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if n < 1e-12 {
		return [4]float64{0, 0, 0, 1}
	}
	q[0] /= n
	q[1] /= n
	q[2] /= n
	q[3] /= n
	// Canonicalize double-cover sign so q and -q serialize identically.
	if q[3] < 0 || (q[3] == 0 && (q[2] < 0 || (q[2] == 0 && (q[1] < 0 || (q[1] == 0 && q[0] < 0))))) {
		q[0], q[1], q[2], q[3] = -q[0], -q[1], -q[2], -q[3]
	}
	return q
}

func drawableHasGeometry(d *scenemodel.Drawable) bool {
	for pi := range d.Parts {
		if len(d.Parts[pi].Mesh.Positions) > 0 && scenecore2.TriangleCount(d.Parts[pi].Mesh) > 0 {
			return true
		}
	}
	return false
}

func findArrayCopyNode(n *scene3d.Node, objID string) *scene3d.Node {
	prefix := objID + "_array_"
	for cur := n; cur != nil; cur = cur.Parent() {
		if strings.HasPrefix(cur.Name, prefix) {
			return cur
		}
	}
	return nil
}

func drawableGeometrySignature(d *scenemodel.Drawable, partNames map[*scenemodel.Part]string, texCache map[*scenemodel.Texture][32]byte) string {
	h := sha256.New()
	var buf [8]byte
	writeU32 := func(v uint32) {
		binary.LittleEndian.PutUint32(buf[:4], v)
		h.Write(buf[:4])
	}
	writeF32 := func(v float32) {
		if v == 0 {
			v = 0 // normalize -0
		}
		writeU32(math.Float32bits(v))
	}

	writeU32(uint32(len(d.Parts)))
	for pi := range d.Parts {
		p := &d.Parts[pi]
		m := p.Mesh
		writeU32(uint32(len(m.Positions)))
		for _, pos := range m.Positions {
			writeF32(pos.X)
			writeF32(pos.Y)
			writeF32(pos.Z)
		}
		writeU32(uint32(len(m.Indices)))
		for _, idx := range m.Indices {
			writeU32(idx)
		}
		writeU32(uint32(len(m.UVs)))
		for _, uv := range m.UVs {
			writeF32(uv.X)
			writeF32(uv.Y)
		}
		matName := scenescatter.ResolvedPartMaterialName(p, partNames)
		h.Write([]byte(matName))
		writeF32(p.Material.BaseColor.X)
		writeF32(p.Material.BaseColor.Y)
		writeF32(p.Material.BaseColor.Z)
		writeF32(p.Material.BaseColor.W)
		writeF32(p.Material.Metallic)
		writeF32(p.Material.Roughness)
		_ = texCache
	}
	return hex.EncodeToString(h.Sum(nil))
}

func extractPrototypeLocalParts(instNode *scene3d.Node, drawables []*scenemodel.Drawable, partNames map[*scenemodel.Part]string) ([]scenemodel.Part, math3d.AABB, bool) {
	invInst := math3d.Mat4Identity()
	if instNode != nil {
		if inv, ok := instNode.WorldMatrix().Inverse(); ok {
			invInst = inv
		}
	}
	var parts []scenemodel.Part
	aabb := math3d.AABBEmpty()
	hasBox := false
	for _, d := range drawables {
		rel := math3d.Mat4Identity()
		if d.Node != nil {
			rel = invInst.Mul(d.Node.WorldMatrix())
		}
		for pi := range d.Parts {
			p := d.Parts[pi]
			if len(p.Mesh.Positions) == 0 || scenecore2.TriangleCount(p.Mesh) == 0 {
				continue
			}
			baked := transformMeshByMatrix(p.Mesh, rel)
			for _, pos := range baked.Positions {
				aabb = aabb.ExpandPoint(pos)
				hasBox = true
			}
			p.Mesh = baked
			if nm := scenescatter.ResolvedPartMaterialName(&d.Parts[pi], partNames); nm != "" && p.Material.Name == "" {
				p.Material.Name = nm
			}
			parts = append(parts, p)
		}
	}
	return parts, aabb, hasBox
}

func extractScenePrototypeParts(b *scenemodel.Built) ([]scenemodel.Part, math3d.AABB, bool) {
	partNames, _ := scenelod.ResolveGLTFMaterials(b)
	var parts []scenemodel.Part
	aabb := math3d.AABBEmpty()
	hasBox := false
	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !scenecore4.NodeChainVisible(d.Node)) {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		for pi := range d.Parts {
			p := d.Parts[pi]
			if len(p.Mesh.Positions) == 0 || scenecore2.TriangleCount(p.Mesh) == 0 {
				continue
			}
			baked := transformMeshByMatrix(p.Mesh, wm)
			for _, pos := range baked.Positions {
				aabb = aabb.ExpandPoint(pos)
				hasBox = true
			}
			p.Mesh = baked
			if nm := scenescatter.ResolvedPartMaterialName(&d.Parts[pi], partNames); nm != "" && p.Material.Name == "" {
				p.Material.Name = nm
			}
			parts = append(parts, p)
		}
	}
	return parts, aabb, hasBox
}

func transformMeshByMatrix(m render3d.Mesh, mat math3d.Mat4) render3d.Mesh {
	out := m
	if mat == math3d.Mat4Identity() {
		return out
	}
	nPos := len(m.Positions)
	out.Positions = make([]math3d.Vec3, nPos)
	for i, p := range m.Positions {
		out.Positions[i] = mat.TransformPoint(p)
	}
	flip := scenecore1.Mat3Det(mat) < 0
	if len(m.Normals) == nPos {
		nm := scenecore1.NormalMatrix3(mat)
		out.Normals = make([]math3d.Vec3, nPos)
		for i, n := range m.Normals {
			tn := scenecore1.MulMat3Vec3(nm, n)
			if tn.LenSq() > 1e-12 {
				out.Normals[i] = tn.Norm()
			} else {
				out.Normals[i] = math3d.Vec3{Y: 1}
			}
		}
	}
	if len(m.Tangents) == nPos {
		out.Tangents = make([]math3d.Vec4, nPos)
		wSign := float32(1)
		if flip {
			wSign = -1
		}
		for i, t := range m.Tangents {
			tv := sceneperf.MulMat4Upper3(mat, math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
			if tv.LenSq() > 1e-12 {
				tv = tv.Norm()
			} else {
				tv = math3d.Vec3{X: 1}
			}
			out.Tangents[i] = math3d.Vec4{X: tv.X, Y: tv.Y, Z: tv.Z, W: t.W * wSign}
		}
	}
	if flip && len(m.Indices) >= 3 {
		out.Indices = append([]uint32(nil), m.Indices...)
		for i := 0; i+2 < len(out.Indices); i += 3 {
			out.Indices[i+1], out.Indices[i+2] = out.Indices[i+2], out.Indices[i+1]
		}
	}
	return out
}

func boxMuller2D(rng *rand.Rand) (float64, float64) {
	u1 := rng.Float64()
	if u1 < 1e-12 {
		u1 = 1e-12
	}
	u2 := rng.Float64()
	r := math.Sqrt(-2.0 * math.Log(u1))
	theta := 2.0 * math.Pi * u2
	return r * math.Cos(theta), r * math.Sin(theta)
}

func instancerClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func sanitizeInstancerNodeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "proto"
	}
	return out
}
