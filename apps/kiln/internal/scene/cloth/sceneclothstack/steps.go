// Package sceneclothstack holds the parameter blocks of the modifier stack steps that run a standalone command's engine: boolean, bevel, remesh, wireframe, catmull_clark and scatter. Each block takes its command's flags in camelCase with the same defaults; a nil pointer or zero value leaves the command's default. The engines live in packages that import the stack, so the stack command passes them in (see sceneclothproxy.StepEngine).
package sceneclothstack

// BooleanStep configures a boolean step, as kiln boolean <current> <cutter> does.
type BooleanStep struct {
	// Cutter is the cutter mesh or scene file, relative to the stack file.
	Cutter      string      `yaml:"cutter"`
	Op          string      `yaml:"op,omitempty"`
	Offset      *[3]float64 `yaml:"offset,omitempty"`
	Rot         *[3]float64 `yaml:"rot,omitempty"`
	Scale       *[3]float64 `yaml:"scale,omitempty"`
	CutMaterial string      `yaml:"cutMaterial,omitempty"`
	CutColor    string      `yaml:"cutColor,omitempty"`
	AutoUV      *bool       `yaml:"autoUV,omitempty"`
	UVScale     *float64    `yaml:"uvScale,omitempty"`
	// RecalcNormals and HardAngle are -recalc-normals and -hard-angle.
	RecalcNormals *bool    `yaml:"recalcNormals,omitempty"`
	HardAngle     *float64 `yaml:"hardAngle,omitempty"`
	Repair        *bool    `yaml:"repair,omitempty"`
}

// BevelStep configures a bevel step, as kiln bevel does.
type BevelStep struct {
	Width           *float64 `yaml:"width,omitempty"`
	Segments        int      `yaml:"segments,omitempty"`
	Angle           *float64 `yaml:"angle,omitempty"`
	ClampOverlap    *bool    `yaml:"clampOverlap,omitempty"`
	WeightedNormals *bool    `yaml:"weightedNormals,omitempty"`
	Solidify        float64  `yaml:"solidify,omitempty"`
	Offset          *float64 `yaml:"offset,omitempty"`
	FillRim         *bool    `yaml:"fillRim,omitempty"`
	Affect          string   `yaml:"affect,omitempty"`
}

// RemeshStep configures a remesh step, as kiln remesh does: Mode is voxel (the default), blocks, smooth or sharp, the voxel mode reading Resolution through UnwrapUV and the others OctreeDepth, OctreeScale and RemoveDisconnected.
type RemeshStep struct {
	Mode               string   `yaml:"mode,omitempty"`
	OctreeDepth        int      `yaml:"octreeDepth,omitempty"`
	OctreeScale        *float64 `yaml:"octreeScale,omitempty"`
	RemoveDisconnected float64  `yaml:"removeDisconnected,omitempty"`

	Resolution     int     `yaml:"resolution,omitempty"`
	VoxelSize      float64 `yaml:"voxelSize,omitempty"`
	Sharp          bool    `yaml:"sharp,omitempty"`
	Smooth         *int    `yaml:"smooth,omitempty"`
	TargetTris     int     `yaml:"targetTris,omitempty"`
	ProjectDetails bool    `yaml:"projectDetails,omitempty"`
	UnwrapUV       bool    `yaml:"unwrapUV,omitempty"`
}

// WireframeStep configures a wireframe step, as kiln wire does.
type WireframeStep struct {
	Thickness     float64  `yaml:"thickness,omitempty"`
	Sides         int      `yaml:"sides,omitempty"`
	SkipDiagonals *bool    `yaml:"skipDiagonals,omitempty"`
	MinAngle      float64  `yaml:"minAngle,omitempty"`
	Joints        *bool    `yaml:"joints,omitempty"`
	Replace       *bool    `yaml:"replace,omitempty"`
	Color         string   `yaml:"color,omitempty"`
	Metallic      *float64 `yaml:"metallic,omitempty"`
	Roughness     *float64 `yaml:"roughness,omitempty"`
	Emissive      float64  `yaml:"emissive,omitempty"`
}

// CatmullClarkStep configures a catmull_clark step, as kiln subdiv -scheme catmull does.
type CatmullClarkStep struct {
	Levels      int      `yaml:"levels,omitempty"`
	CreaseAngle *float64 `yaml:"creaseAngle,omitempty"`
	Smooth      int      `yaml:"smooth,omitempty"`
	Limit       *bool    `yaml:"limit,omitempty"`
}

// ScatterStep configures a scatter step, as kiln scatter <current> with its per-layer flags does; the scattered instances replace the mesh unless IncludeSurface keeps it.
type ScatterStep struct {
	// Instances are the instance mesh or scene files, relative to the stack file.
	Instances []string  `yaml:"instances"`
	Weights   []float64 `yaml:"weights,omitempty"`
	Count     int       `yaml:"count,omitempty"`
	Density   float64   `yaml:"density,omitempty"`
	MinDist   float64   `yaml:"minDist,omitempty"`
	Seed      *int64    `yaml:"seed,omitempty"`
	MaxSlope  *float64  `yaml:"maxSlope,omitempty"`
	MinHeight *float64  `yaml:"minHeight,omitempty"`
	MaxHeight *float64  `yaml:"maxHeight,omitempty"`
	// NormalAlign, ScaleRange, YawRandom, TiltMax and Sink shape each placed instance.
	NormalAlign float64     `yaml:"normalAlign,omitempty"`
	ScaleRange  *[2]float64 `yaml:"scaleRange,omitempty"`
	YawRandom   *bool       `yaml:"yawRandom,omitempty"`
	TiltMax     float64     `yaml:"tiltMax,omitempty"`
	Sink        float64     `yaml:"sink,omitempty"`
	// DensityTexture is relative to the stack file.
	DensityAttr      string   `yaml:"densityAttr,omitempty"`
	DensityTexture   string   `yaml:"densityTexture,omitempty"`
	DensityThreshold *float64 `yaml:"densityThreshold,omitempty"`
	IncludeSurface   bool     `yaml:"includeSurface,omitempty"`
}
