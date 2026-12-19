package gltfvalidate

// The typed model the schema pass fills and the link and data passes check. Every object keeps its JSON pointer; an index of -1 is an absent or invalid reference, and an element that was not an object is nil.

type document struct {
	version, minVersion string
	generator           string

	extUsed, extRequired []string

	buffers     []*buffer
	bufferViews []*bufferView
	accessors   []*accessor
	meshes      []*mesh
	nodes       []*node
	skins       []*skin
	animations  []*animation
	cameras     []*camera
	materials   []*material
	textures    []*texture
	images      []*image
	samplers    []*sampler
	scenes      []*scene
	scene       int
	scenePtr    string

	lights   []*light
	variants []string
}

type buffer struct {
	ptr        string
	uri        string
	hasURI     bool
	byteLength int64
	// data is the buffer's bytes once loaded; loaded is false when they are unavailable (an external file not read, or a meshopt fallback buffer).
	data     []byte
	loaded   bool
	fallback bool
	used     bool
}

type bufferView struct {
	ptr        string
	buffer     int
	byteOffset int64
	byteLength int64
	byteStride int
	target     int
	valid      bool
	// meshopt is set when EXT_meshopt_compression or KHR_meshopt_compression holds the data, which the validator does not decode.
	meshopt bool
	usage   string
	used    bool
	// users counts the vertex attribute accessors that read the view, for MESH_PRIMITIVE_ACCESSOR_WITHOUT_BYTESTRIDE.
	attrUsers map[int]bool
}

type sparse struct {
	ptr                  string
	count                int64
	idxView, valView     int
	idxOffset, valOffset int64
	idxComponent         int
}

type accessor struct {
	ptr           string
	bufferView    int
	byteOffset    int64
	componentType int
	normalized    bool
	count         int64
	typ           string
	min, max      []float64
	hasMin        bool
	hasMax        bool
	sparse        *sparse
	valid         bool
	usage         string
	used          bool
}

type attribute struct {
	name     string
	accessor int
	ptr      string
}

type variantMapping struct {
	ptr      string
	variants []int
	material int
}

type primitive struct {
	ptr        string
	attributes []attribute
	indices    int
	material   int
	mode       int
	targets    [][]attribute
	targetsPtr string
	draco      bool
	mappings   []variantMapping
}

func (p *primitive) attr(name string) int {
	for _, a := range p.attributes {
		if a.name == name {
			return a.accessor
		}
	}
	return -1
}

type mesh struct {
	ptr        string
	primitives []*primitive
	weights    []float64
	hasWeights bool
	numTargets int
	used       bool
}

type instancing struct {
	ptr        string
	attributes []attribute
}

type node struct {
	ptr      string
	camera   int
	mesh     int
	skin     int
	children []int
	matrix   []float64
	t, r, s  []float64
	hasTRS   bool
	weights  []float64
	light    int
	lodIDs   []int
	lodPtr   string
	inst     *instancing
	parent   int
	used     bool
	// joint is set when a skin lists the node, which is then never empty.
	joint bool
	// hasData is set when the node has extras or extensions, which an application may read, so it is not empty.
	hasData bool
}

type skin struct {
	ptr      string
	ibm      int
	skeleton int
	joints   []int
	used     bool
	// root is the root of the node tree the joints are in, or -1 when they have none in common.
	root int
}

type channel struct {
	ptr       string
	sampler   int
	node      int
	path      string
	pointer   string
	targetPtr string
}

type animSampler struct {
	ptr    string
	input  int
	output int
	interp string
	used   bool
}

type animation struct {
	ptr      string
	channels []*channel
	samplers []*animSampler
}

type camera struct {
	ptr   string
	used  bool
	typ   string
	valid bool
}

// texInfo is one texture binding of a material.
type texInfo struct {
	ptr      string
	name     string
	index    int
	texCoord int
	// transformTexCoord is KHR_texture_transform's texCoord, which overrides texCoord when set.
	transformTexCoord int
}

func (t *texInfo) uv() int {
	if t.transformTexCoord >= 0 {
		return t.transformTexCoord
	}
	return t.texCoord
}

type material struct {
	ptr              string
	used             bool
	textures         []*texInfo
	normal           *texInfo
	emissiveFactor   []float64
	emissiveStrength bool
	alphaMode        string
	alphaCutoffPtr   string
	doubleSided      bool
	ext              map[string]bool
	clearcoatNormal  *texInfo
	anisotropy       *texInfo
	hasAnisotropy    bool
	volumeThickness  float64
	volumePtr        string
	emissivePtr      string
	unlitPtr         string
}

// textureSource is an image a texture draws from: the core source or an extension's.
type textureSource struct {
	ptr     string
	image   int
	ext     string
	allowed []string
}

type texture struct {
	ptr     string
	used    bool
	sampler int
	sources []textureSource
}

type image struct {
	ptr        string
	used       bool
	uri        string
	hasURI     bool
	bufferView int
	mimeType   string
}

type sampler struct {
	ptr  string
	used bool
}

type scene struct {
	ptr   string
	nodes []int
}

type light struct {
	ptr  string
	used bool
}
