package gltfvalidate

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)

// parseRoot checks the root object and fills the model. Properties are read in a fixed order, extensionsUsed first so every object's extensions can be checked against it.
func (c *checker) parseRoot(v *value) {
	root := c.object(v, "")
	if root == nil {
		return
	}
	d := c.doc
	c.parseAsset(root.child("asset", true))
	d.extUsed = c.extensionList(root, "extensionsUsed")
	for _, e := range d.extUsed {
		c.extUsed[e] = true
	}
	d.extRequired = c.extensionList(root, "extensionsRequired")
	for i, e := range d.extRequired {
		if !c.extUsed[e] {
			c.add("UNUSED_EXTENSION_REQUIRED", "/extensionsRequired/"+strconv.Itoa(i), e)
		}
	}

	for _, o := range root.objects("buffers", false, 1) {
		d.buffers = append(d.buffers, c.parseBuffer(o))
	}
	for _, o := range root.objects("bufferViews", false, 1) {
		d.bufferViews = append(d.bufferViews, c.parseBufferView(o))
	}
	for _, o := range root.objects("accessors", false, 1) {
		d.accessors = append(d.accessors, c.parseAccessor(o))
	}
	for _, o := range root.objects("images", false, 1) {
		d.images = append(d.images, c.parseImage(o))
	}
	for _, o := range root.objects("samplers", false, 1) {
		d.samplers = append(d.samplers, c.parseSampler(o))
	}
	for _, o := range root.objects("textures", false, 1) {
		d.textures = append(d.textures, c.parseTexture(o))
	}
	for _, o := range root.objects("materials", false, 1) {
		d.materials = append(d.materials, c.parseMaterial(o))
	}
	for _, o := range root.objects("meshes", false, 1) {
		d.meshes = append(d.meshes, c.parseMesh(o))
	}
	for _, o := range root.objects("cameras", false, 1) {
		d.cameras = append(d.cameras, c.parseCamera(o))
	}
	for _, o := range root.objects("skins", false, 1) {
		d.skins = append(d.skins, c.parseSkin(o))
	}
	for _, o := range root.objects("nodes", false, 1) {
		d.nodes = append(d.nodes, c.parseNode(o))
	}
	for _, o := range root.objects("scenes", false, 1) {
		d.scenes = append(d.scenes, c.parseScene(o))
	}
	d.scene = root.index("scene", false)
	d.scenePtr = "/scene"
	if d.scene >= 0 && len(d.scenes) == 0 {
		c.add("UNSATISFIED_DEPENDENCY", "/scene", "scenes")
		d.scene = -1
	}
	for _, o := range root.objects("animations", false, 1) {
		d.animations = append(d.animations, c.parseAnimation(o))
	}
	root.finish("root", d)

	for i, e := range d.extUsed {
		ptr := "/extensionsUsed/" + strconv.Itoa(i)
		switch {
		case incompleteExtensions[e]:
			c.add("INCOMPLETE_EXTENSION_SUPPORT", ptr)
		case extensionHandlers[e] == nil && !flagExtensions[e]:
			c.add("UNSUPPORTED_EXTENSION", ptr, e)
		}
		if mustBeRequired[e] && !slices.Contains(d.extRequired, e) {
			c.add("NON_REQUIRED_EXTENSION", ptr, e)
		}
	}
}

func (c *checker) parseAsset(o *obj) {
	if o == nil {
		return
	}
	d := c.doc
	o.str("copyright", false)
	d.generator, _ = o.str("generator", false)
	version, vok := o.str("version", true)
	if vok && !versionPattern.MatchString(version) {
		c.add("PATTERN_MISMATCH", o.p("version"), version, versionPattern.String())
		vok = false
	}
	if vok {
		d.version = version
		major, minor := splitVersion(version)
		if major != 2 {
			c.add("UNKNOWN_ASSET_MAJOR_VERSION", o.p("version"), major)
		} else if minor > 0 {
			c.add("UNKNOWN_ASSET_MINOR_VERSION", o.p("version"), minor)
		}
	}
	if minVersion, ok := o.str("minVersion", false); ok {
		if !versionPattern.MatchString(minVersion) {
			c.add("PATTERN_MISMATCH", o.p("minVersion"), minVersion, versionPattern.String())
		} else if vok {
			d.minVersion = minVersion
			ma, mi := splitVersion(minVersion)
			va, vi := splitVersion(version)
			if ma > va || (ma == va && mi > vi) {
				c.add("ASSET_MIN_VERSION_GREATER_THAN_VERSION", o.p("minVersion"), minVersion, version)
			}
		}
	}
	o.finish("asset", nil)
}

func splitVersion(v string) (int, int) {
	a, b, _ := strings.Cut(v, ".")
	major, _ := strconv.Atoi(a)
	minor, _ := strconv.Atoi(b)
	return major, minor
}

// extensionList reads extensionsUsed or extensionsRequired: unique strings.
func (c *checker) extensionList(root *obj, key string) []string {
	arr := root.array(key, false, 1)
	var out []string
	seen := map[string]bool{}
	for i, e := range arr {
		ptr := root.p(key) + "/" + strconv.Itoa(i)
		if e.kind != kindString {
			c.add("ARRAY_TYPE_MISMATCH", ptr, e.String(), "string")
			continue
		}
		if seen[e.str] {
			c.add("DUPLICATE_ELEMENTS", ptr)
			continue
		}
		seen[e.str] = true
		if !extensionName.MatchString(e.str) {
			c.add("INVALID_EXTENSION_NAME_FORMAT", ptr)
		}
		out = append(out, e.str)
	}
	return out
}

func (c *checker) parseScene(o *obj) *scene {
	if o == nil {
		return nil
	}
	s := &scene{ptr: o.ptr}
	s.nodes, _ = o.indices("nodes", false, true)
	o.finish("scene", s)
	return s
}

func (c *checker) parseSampler(o *obj) *sampler {
	if o == nil {
		return nil
	}
	s := &sampler{ptr: o.ptr}
	o.intEnum("magFilter", false, 9728, 9729)
	o.intEnum("minFilter", false, 9728, 9729, 9984, 9985, 9986, 9987)
	o.intEnum("wrapS", false, 33071, 33648, 10497)
	o.intEnum("wrapT", false, 33071, 33648, 10497)
	o.finish("sampler", s)
	return s
}
