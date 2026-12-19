package gltfvalidate

import (
	"fmt"
	"slices"
	"strings"
)

// Severity ranks an issue the way the Khronos glTF-Validator does: a lower number is more severe, and the numbers are what the JSON report carries.
type Severity int

// Severities, from the most severe.
const (
	SeverityError   Severity = 0
	SeverityWarning Severity = 1
	SeverityInfo    Severity = 2
	SeverityHint    Severity = 3
)

var severityNames = [...]string{"error", "warning", "info", "hint"}

func (s Severity) String() string {
	if s >= 0 && int(s) < len(severityNames) {
		return severityNames[s]
	}
	return fmt.Sprintf("severity(%d)", int(s))
}

// ParseSeverity reads a severity name: error, warning, info or hint.
func ParseSeverity(name string) (Severity, error) {
	for i, n := range severityNames {
		if strings.EqualFold(name, n) || (n == "info" && strings.EqualFold(name, "information")) {
			return Severity(i), nil
		}
	}
	return 0, fmt.Errorf("unknown severity %q: want error, warning, info or hint", name)
}

// codeDef is one issue code: its default severity and its message, whose verbs the reporter fills.
type codeDef struct {
	severity Severity
	format   string
}

// codes are every issue the validator reports. The codes and severities are the Khronos glTF-Validator's where it has an equivalent check; ACCESSOR_WEIGHTS_UNSORTED is Kiln's own.
var codes = map[string]codeDef{
	// I/O and the JSON schema
	"IO_ERROR":                 {SeverityError, "%s"},
	"ARRAY_LENGTH_NOT_IN_LIST": {SeverityError, "Invalid array length %d. Valid lengths are: (%s)."},
	"ARRAY_TYPE_MISMATCH":      {SeverityError, "Type mismatch. Array element %s is not a '%s'."},
	"DUPLICATE_ELEMENTS":       {SeverityError, "Duplicate element."},
	"EMPTY_ENTITY":             {SeverityError, "Entity cannot be empty."},
	"INVALID_INDEX":            {SeverityError, "Index must be a non-negative integer."},
	"INVALID_JSON":             {SeverityError, "Invalid JSON data. Parser output: %s"},
	"INVALID_URI":              {SeverityError, "Invalid URI '%s'. Parser output: %s"},
	"ONE_OF_MISMATCH":          {SeverityError, "Exactly one of (%s) properties must be defined."},
	"PATTERN_MISMATCH":         {SeverityError, "Value '%s' does not match regexp pattern '%s'."},
	"TYPE_MISMATCH":            {SeverityError, "Type mismatch. Property value %s is not a '%s'."},
	"UNDEFINED_PROPERTY":       {SeverityError, "Property '%s' must be defined."},
	"UNEXPECTED_PROPERTY":      {SeverityWarning, "Unexpected property."},
	"UNSATISFIED_DEPENDENCY":   {SeverityError, "Dependency failed. '%s' must be defined."},
	"VALUE_MULTIPLE_OF":        {SeverityError, "Value %s is not a multiple of %d."},
	"VALUE_NOT_IN_LIST":        {SeverityWarning, "Invalid value %s. Valid values are (%s)."},
	"VALUE_NOT_IN_RANGE":       {SeverityError, "Value %s is out of range."},

	// semantics of one object
	"ACCESSOR_MATRIX_ALIGNMENT":                                 {SeverityError, "Matrix accessors must be aligned to 4-byte boundaries."},
	"ACCESSOR_NORMALIZED_INVALID":                               {SeverityError, "Only (u)byte and (u)short accessors can be normalized."},
	"ACCESSOR_OFFSET_ALIGNMENT":                                 {SeverityError, "Offset %d is not a multiple of componentType length %d."},
	"ACCESSOR_SPARSE_COUNT_OUT_OF_RANGE":                        {SeverityError, "Sparse accessor overrides more elements (%d) than the base accessor contains (%d)."},
	"ANIMATION_CHANNEL_TARGET_NODE_SKIN":                        {SeverityWarning, "Animated TRS properties will not affect a skinned mesh."},
	"ASSET_MIN_VERSION_GREATER_THAN_VERSION":                    {SeverityError, "Asset minVersion '%s' is greater than version '%s'."},
	"BUFFER_DATA_URI_MIME_TYPE_INVALID":                         {SeverityError, "Data URI media type must be 'application/octet-stream' or 'application/gltf-buffer'. Found '%s' instead."},
	"BUFFER_VIEW_INVALID_BYTE_STRIDE":                           {SeverityError, "Only buffer views with raw vertex data can have byteStride."},
	"BUFFER_VIEW_TOO_BIG_BYTE_STRIDE":                           {SeverityError, "Buffer view's byteStride (%d) is greater than byteLength (%d)."},
	"CAMERA_XMAG_YMAG_NEGATIVE":                                 {SeverityWarning, "xmag and ymag should not be negative."},
	"CAMERA_XMAG_YMAG_ZERO":                                     {SeverityError, "xmag and ymag must not be zero."},
	"CAMERA_YFOV_GEQUAL_PI":                                     {SeverityWarning, "yfov should be less than Pi."},
	"CAMERA_ZFAR_LEQUAL_ZNEAR":                                  {SeverityError, "zfar must be greater than znear."},
	"EXTRA_PROPERTY":                                            {SeverityInfo, "This property should not be defined as it will not be used."},
	"INVALID_EXTENSION_NAME_FORMAT":                             {SeverityWarning, "Extension name has invalid format."},
	"KHR_ANIMATION_POINTER_ANIMATION_CHANNEL_TARGET_NODE":       {SeverityError, "This extension requires the animation channel target node to be undefined."},
	"KHR_ANIMATION_POINTER_ANIMATION_CHANNEL_TARGET_PATH":       {SeverityError, "This extension requires the animation channel target path to be 'pointer'. Found '%s' instead."},
	"KHR_LIGHTS_PUNCTUAL_LIGHT_SPOT_ANGLES":                     {SeverityError, "outerConeAngle (%s) is less than or equal to innerConeAngle (%s)."},
	"KHR_MATERIALS_ANISOTROPY_ANISOTROPY_TEXTURE_TEXCOORD":      {SeverityWarning, "Normal and anisotropy textures should use the same texture coords."},
	"KHR_MATERIALS_CLEARCOAT_CLEARCOAT_NORMAL_TEXTURE_TEXCOORD": {SeverityWarning, "Normal and clearcoat normal textures should use the same texture coords."},
	"KHR_MATERIALS_EMISSIVE_STRENGTH_ZERO_FACTOR":               {SeverityWarning, "Emissive strength has no effect when the emissive factor is zero or undefined."},
	"KHR_MATERIALS_VOLUME_DOUBLE_SIDED":                         {SeverityWarning, "The volume extension should not be used with double-sided materials."},
	"KHR_MATERIALS_VOLUME_NO_TRANSMISSION":                      {SeverityWarning, "The volume extension needs to be combined with an extension that allows light to transmit through the surface."},
	"MATERIAL_ALPHA_CUTOFF_INVALID_MODE":                        {SeverityWarning, "Alpha cutoff is supported only for 'MASK' alpha mode."},
	"MESH_INVALID_WEIGHTS_COUNT":                                {SeverityError, "The length of weights array (%d) does not match the number of morph targets (%d)."},
	"MESH_PRIMITIVES_UNEQUAL_TARGETS_COUNT":                     {SeverityError, "All primitives must have the same number of morph targets."},
	"MESH_PRIMITIVE_INDEXED_SEMANTIC_CONTINUITY":                {SeverityError, "Indices for indexed attribute semantic '%s' must start with 0 and be continuous. Total expected indices: %d, total provided indices: %d."},
	"MESH_PRIMITIVE_INVALID_ATTRIBUTE":                          {SeverityError, "Invalid attribute name."},
	"MESH_PRIMITIVE_JOINTS_WEIGHTS_MISMATCH":                    {SeverityError, "Number of JOINTS attribute semantics (%d) does not match the number of WEIGHTS (%d)."},
	"MESH_PRIMITIVE_NO_POSITION":                                {SeverityWarning, "No POSITION attribute found."},
	"MESH_PRIMITIVE_TANGENT_WITHOUT_NORMAL":                     {SeverityWarning, "TANGENT attribute without NORMAL found."},
	"MULTIPLE_EXTENSIONS":                                       {SeverityWarning, "This extension may be incompatible with other extensions for the object."},
	"NODE_EMPTY":                                                {SeverityInfo, "Empty node encountered."},
	"NODE_MATRIX_DEFAULT":                                       {SeverityInfo, "Do not specify default transform matrix."},
	"NODE_MATRIX_NON_TRS":                                       {SeverityError, "Matrix must be decomposable to TRS."},
	"NODE_MATRIX_TRS":                                           {SeverityError, "A node can have either a matrix or any combination of translation/rotation/scale (TRS) properties."},
	"NODE_SKINNED_MESH_LOCAL_TRANSFORMS":                        {SeverityWarning, "Local transforms will not affect a skinned mesh."},
	"NODE_SKINNED_MESH_NON_ROOT":                                {SeverityInfo, "Node with a skinned mesh is not root. Parent transforms will not affect a skinned mesh."},
	"NODE_SKINNED_MESH_PARENT_TRANSFORMS":                       {SeverityWarning, "Node with a skinned mesh has parent nodes with transforms. Parent transforms will not affect a skinned mesh."},
	"NODE_SKIN_NO_SCENE":                                        {SeverityError, "A node with a skinned mesh is used in a scene that does not contain joint nodes."},
	"NON_OBJECT_EXTRAS":                                         {SeverityInfo, "Prefer JSON Objects for extras."},
	"NON_RELATIVE_URI":                                          {SeverityWarning, "Non-relative URI found: '%s'."},
	"NON_REQUIRED_EXTENSION":                                    {SeverityError, "Extension '%s' cannot be optional."},
	"ROTATION_NON_UNIT":                                         {SeverityError, "Rotation quaternion must be normalized."},
	"SKIN_NO_COMMON_ROOT":                                       {SeverityError, "Joints do not have a common root."},
	"SKIN_SKELETON_INVALID":                                     {SeverityError, "Skeleton node is not a common root."},
	"UNKNOWN_ASSET_MAJOR_VERSION":                               {SeverityError, "Unknown glTF major asset version: %d."},
	"UNKNOWN_ASSET_MINOR_VERSION":                               {SeverityWarning, "Unknown glTF minor asset version: %d."},
	"UNUSED_EXTENSION_REQUIRED":                                 {SeverityError, "Unused extension '%s' cannot be required."},

	// links between objects
	"ACCESSOR_SMALL_BYTESTRIDE":                           {SeverityError, "Referenced bufferView's byteStride value %d is less than accessor element's length %d."},
	"ACCESSOR_TOO_LONG":                                   {SeverityError, "Accessor (offset: %d, length: %d) does not fit referenced bufferView [%d] length %d."},
	"ACCESSOR_TOTAL_OFFSET_ALIGNMENT":                     {SeverityError, "Accessor's total byteOffset %d isn't a multiple of componentType length %d."},
	"ACCESSOR_USAGE_OVERRIDE":                             {SeverityError, "Override of previously set accessor usage. Initial: '%s', new: '%s'."},
	"ANIMATION_CHANNEL_TARGET_NODE_MATRIX":                {SeverityError, "Animation channel cannot target TRS properties of a node with defined matrix."},
	"ANIMATION_CHANNEL_TARGET_NODE_WEIGHTS_NO_MORPHS":     {SeverityError, "Animation channel cannot target WEIGHTS when mesh does not have morph targets."},
	"ANIMATION_DUPLICATE_TARGETS":                         {SeverityError, "Animation channel has the same target as channel %d."},
	"ANIMATION_SAMPLER_ACCESSOR_WITH_BYTESTRIDE":          {SeverityError, "bufferView.byteStride must not be defined for buffer views used by animation sampler accessors."},
	"ANIMATION_SAMPLER_INPUT_ACCESSOR_INVALID_FORMAT":     {SeverityError, "Invalid Animation sampler input accessor format '%s'. Must be one of (%s)."},
	"ANIMATION_SAMPLER_INPUT_ACCESSOR_TOO_FEW_ELEMENTS":   {SeverityError, "Animation sampler output accessor with '%s' interpolation must have at least %d elements. Got %d."},
	"ANIMATION_SAMPLER_INPUT_ACCESSOR_WITHOUT_BOUNDS":     {SeverityError, "accessor.min and accessor.max must be defined for animation input accessor."},
	"ANIMATION_SAMPLER_OUTPUT_ACCESSOR_INVALID_COUNT":     {SeverityError, "Animation sampler output accessor of count %d expected. Found %d."},
	"ANIMATION_SAMPLER_OUTPUT_ACCESSOR_INVALID_FORMAT":    {SeverityError, "Invalid animation sampler output accessor format '%s' for path '%s'. Must be one of (%s)."},
	"BUFFER_MISSING_GLB_DATA":                             {SeverityError, "Buffer refers to an unresolved GLB binary chunk."},
	"BUFFER_VIEW_TARGET_MISSING":                          {SeverityHint, "bufferView.target should be set for vertex or index data."},
	"BUFFER_VIEW_TARGET_OVERRIDE":                         {SeverityError, "Override of previously set bufferView target or usage. Initial: '%s', new: '%s'."},
	"BUFFER_VIEW_TOO_LONG":                                {SeverityError, "BufferView does not fit buffer (%d) byteLength (%d)."},
	"IMAGE_BUFFER_VIEW_WITH_BYTESTRIDE":                   {SeverityError, "bufferView.byteStride must not be defined for buffer views containing image data."},
	"INCOMPLETE_EXTENSION_SUPPORT":                        {SeverityInfo, "Validation support for this extension is incomplete; the asset may have undetected issues."},
	"INVALID_IBM_ACCESSOR_COUNT":                          {SeverityError, "IBM accessor must have at least %d elements. Found %d."},
	"KHR_MATERIALS_VARIANTS_NON_UNIQUE_VARIANT":           {SeverityError, "This variant is used more than once for this mesh primitive."},
	"MESH_PRIMITIVE_ACCESSOR_UNALIGNED":                   {SeverityError, "Vertex attribute data must be aligned to 4-byte boundaries."},
	"MESH_PRIMITIVE_ACCESSOR_WITHOUT_BYTESTRIDE":          {SeverityError, "bufferView.byteStride must be defined when two or more accessors use the same buffer view."},
	"MESH_PRIMITIVE_ATTRIBUTES_ACCESSOR_INVALID_FORMAT":   {SeverityError, "Invalid accessor format '%s' for this attribute semantic. Must be one of (%s)."},
	"MESH_PRIMITIVE_ATTRIBUTES_ACCESSOR_UNSIGNED_INT":     {SeverityError, "Mesh attributes cannot use UNSIGNED_INT component type."},
	"MESH_PRIMITIVE_GENERATED_TANGENT_SPACE":              {SeverityWarning, "Material requires a tangent space but the mesh primitive does not provide it. Runtime-generated tangent space may be non-portable across implementations."},
	"MESH_PRIMITIVE_INCOMPATIBLE_MODE":                    {SeverityWarning, "Number of vertices or indices (%d) is not compatible with used drawing mode ('%s')."},
	"MESH_PRIMITIVE_INDICES_ACCESSOR_INVALID_FORMAT":      {SeverityError, "Invalid indices accessor format '%s'. Must be one of (%s)."},
	"MESH_PRIMITIVE_INDICES_ACCESSOR_WITH_BYTESTRIDE":     {SeverityError, "bufferView.byteStride must not be defined for indices accessor."},
	"MESH_PRIMITIVE_MORPH_TARGET_INVALID_ATTRIBUTE_COUNT": {SeverityError, "Base accessor has different count."},
	"MESH_PRIMITIVE_MORPH_TARGET_NO_BASE_ACCESSOR":        {SeverityError, "The mesh primitive does not define this attribute semantic."},
	"MESH_PRIMITIVE_NO_TANGENT_SPACE":                     {SeverityError, "Material requires a tangent space but the mesh primitive does not provide it and the material does not contain a normal map to generate it."},
	"MESH_PRIMITIVE_POSITION_ACCESSOR_WITHOUT_BOUNDS":     {SeverityError, "accessor.min and accessor.max must be defined for POSITION attribute accessor."},
	"MESH_PRIMITIVE_TOO_FEW_TEXCOORDS":                    {SeverityError, "Material is incompatible with mesh primitive: Texture binding '%s' needs 'TEXCOORD_%d' attribute."},
	"MESH_PRIMITIVE_UNEQUAL_ACCESSOR_COUNT":               {SeverityError, "All accessors of the same primitive must have the same count."},
	"NODE_LOOP":                                           {SeverityError, "Node is a part of a node loop."},
	"NODE_PARENT_OVERRIDE":                                {SeverityError, "Value overrides parent of node %d."},
	"NODE_SKINNED_MESH_WITHOUT_SKIN":                      {SeverityWarning, "Node uses skinned mesh, but has no skin defined."},
	"NODE_SKIN_WITH_NON_SKINNED_MESH":                     {SeverityError, "Node has skin defined, but mesh has no joints data."},
	"NODE_WEIGHTS_INVALID":                                {SeverityError, "The length of weights array (%d) does not match the number of morph targets (%d)."},
	"SCENE_NON_ROOT_NODE":                                 {SeverityError, "Node %d is not a root node."},
	"SKIN_IBM_ACCESSOR_WITH_BYTESTRIDE":                   {SeverityError, "bufferView.byteStride must not be defined for buffer views used by inverse bind matrices accessors."},
	"SKIN_IBM_INVALID_FORMAT":                             {SeverityError, "Invalid IBM accessor format '%s'. Must be one of (%s)."},
	"TEXTURE_INVALID_IMAGE_MIME_TYPE":                     {SeverityError, "Invalid MIME type '%s' for the texture source. Valid MIME types are (%s)."},
	"UNDECLARED_EXTENSION":                                {SeverityError, "Extension is not declared in extensionsUsed."},
	"UNEXPECTED_EXTENSION_OBJECT":                         {SeverityError, "Unexpected location for this extension."},
	"UNRESOLVED_REFERENCE":                                {SeverityError, "Unresolved reference: %d."},
	"UNSUPPORTED_EXTENSION":                               {SeverityInfo, "Cannot validate an extension as it is not supported by the validator: '%s'."},
	"UNUSED_MESH_TANGENT":                                 {SeverityInfo, "Tangents are not used because the material has no normal texture."},
	"UNUSED_MESH_WEIGHTS":                                 {SeverityInfo, "The static morph target weights are always overridden."},
	"UNUSED_OBJECT":                                       {SeverityInfo, "This object may be unused."},

	// the binary data
	"ACCESSOR_ANIMATION_INPUT_NEGATIVE":                           {SeverityError, "Animation input accessor element at index %d is negative: %s."},
	"ACCESSOR_ANIMATION_INPUT_NON_INCREASING":                     {SeverityError, "Animation input accessor element at index %d is less than or equal to previous: %s <= %s."},
	"ACCESSOR_ANIMATION_SAMPLER_OUTPUT_NON_NORMALIZED_QUATERNION": {SeverityError, "Animation sampler output accessor element at indices %d..%d is not of unit length: %s."},
	"ACCESSOR_ELEMENT_OUT_OF_MAX_BOUND":                           {SeverityError, "Accessor contains %d element(s) greater than declared maximum value %s."},
	"ACCESSOR_ELEMENT_OUT_OF_MIN_BOUND":                           {SeverityError, "Accessor contains %d element(s) less than declared minimum value %s."},
	"ACCESSOR_INDEX_OOB":                                          {SeverityError, "Indices accessor element at index %d has value %d that is greater than the maximum vertex index available (%d)."},
	"ACCESSOR_INDEX_PRIMITIVE_RESTART":                            {SeverityError, "Indices accessor contains primitive restart value (%d) at index %d."},
	"ACCESSOR_INDEX_TRIANGLE_DEGENERATE":                          {SeverityInfo, "Indices accessor contains %d degenerate triangles (out of %d)."},
	"ACCESSOR_INVALID_FLOAT":                                      {SeverityError, "Accessor element at index %d is %s."},
	"ACCESSOR_INVALID_IBM":                                        {SeverityError, "Matrix element at index %d (component index %d) contains invalid value: %s."},
	"ACCESSOR_INVALID_SIGN":                                       {SeverityError, "Vector3 with sign at accessor indices %d..%d has invalid w component: %s. Must be 1.0 or -1.0."},
	"ACCESSOR_JOINTS_INDEX_DUPLICATE":                             {SeverityError, "Joints accessor element at index %d (component index %d) has value %d that is already in use for the vertex."},
	"ACCESSOR_JOINTS_INDEX_OOB":                                   {SeverityError, "Joints accessor element at index %d (component index %d) has value %d that is greater than the maximum joint index (%d) set by skin %d."},
	"ACCESSOR_JOINTS_USED_ZERO_WEIGHT":                            {SeverityWarning, "Joints accessor element at index %d (component index %d) is used with zero weight but has non-zero value (%d)."},
	"ACCESSOR_MAX_MISMATCH":                                       {SeverityError, "Declared maximum value for this component (%s) does not match actual maximum (%s)."},
	"ACCESSOR_MIN_MISMATCH":                                       {SeverityError, "Declared minimum value for this component (%s) does not match actual minimum (%s)."},
	"ACCESSOR_NON_CLAMPED":                                        {SeverityError, "Accessor element at index %d is not clamped to 0..1 range: %s."},
	"ACCESSOR_SPARSE_INDEX_OOB":                                   {SeverityError, "Accessor sparse indices element at index %d is greater than or equal to the number of accessor elements: %d >= %d."},
	"ACCESSOR_SPARSE_INDICES_NON_INCREASING":                      {SeverityError, "Accessor sparse indices element at index %d is less than or equal to previous: %d <= %d."},
	"ACCESSOR_VECTOR3_NON_UNIT":                                   {SeverityError, "Vector3 at accessor indices %d..%d is not of unit length: %s."},
	"ACCESSOR_WEIGHTS_NEGATIVE":                                   {SeverityError, "Weights accessor element at index %d (component index %d) has negative value %s."},
	"ACCESSOR_WEIGHTS_NON_NORMALIZED":                             {SeverityError, "Weights accessor elements (at indices %d..%d) have non-normalized sum: %s."},
	"ACCESSOR_WEIGHTS_UNSORTED":                                   {SeverityHint, "Weights of vertex %d are not in descending order, so an engine keeping fewer influences drops a heavier one."},
	"BUFFER_BYTE_LENGTH_MISMATCH":                                 {SeverityError, "Actual data byte length (%d) is less than the declared buffer byte length (%d)."},
	"BUFFER_GLB_CHUNK_TOO_BIG":                                    {SeverityWarning, "GLB-stored BIN chunk contains %d extra padding byte(s)."},
	"DATA_URI_GLB":                                                {SeverityWarning, "Data URI is used in GLB container."},
	"IMAGE_DATA_INVALID":                                          {SeverityError, "Image data is invalid. %s"},
	"IMAGE_MIME_TYPE_INVALID":                                     {SeverityError, "Recognized image format '%s' does not match declared image format '%s'."},
	"IMAGE_NON_ENABLED_MIME_TYPE":                                 {SeverityError, "'%s' MIME type requires an extension."},
	"IMAGE_NPOT_DIMENSIONS":                                       {SeverityInfo, "Image has non-power-of-two dimensions: %dx%d."},
	"IMAGE_UNEXPECTED_EOS":                                        {SeverityError, "Unexpected end of image stream."},
	"IMAGE_UNRECOGNIZED_FORMAT":                                   {SeverityWarning, "Image format not recognized."},
	"URI_GLB":                                                     {SeverityInfo, "URI is used in GLB container."},

	// the GLB container
	"GLB_CHUNK_LENGTH_UNALIGNED":         {SeverityError, "Length of %s chunk is not aligned to 4-byte boundaries."},
	"GLB_CHUNK_TOO_BIG":                  {SeverityError, "Chunk (%s) length (%d) does not fit total GLB length."},
	"GLB_DUPLICATE_CHUNK":                {SeverityError, "Chunk of type %s has already been used."},
	"GLB_EMPTY_BIN_CHUNK":                {SeverityInfo, "Empty BIN chunk should be omitted."},
	"GLB_EMPTY_CHUNK":                    {SeverityError, "Chunk (%s) cannot have zero length."},
	"GLB_EXTRA_DATA":                     {SeverityWarning, "Extra data after the end of GLB stream."},
	"GLB_INVALID_MAGIC":                  {SeverityError, "Invalid GLB magic value (0x%08x)."},
	"GLB_INVALID_VERSION":                {SeverityError, "Invalid GLB version value %d."},
	"GLB_LENGTH_MISMATCH":                {SeverityError, "Declared length (%d) does not match GLB length (%d)."},
	"GLB_LENGTH_TOO_SMALL":               {SeverityError, "Declared GLB length (%d) is too small."},
	"GLB_UNEXPECTED_BIN_CHUNK":           {SeverityError, "BIN chunk must be the second chunk."},
	"GLB_UNEXPECTED_END_OF_CHUNK_DATA":   {SeverityError, "Unexpected end of chunk data."},
	"GLB_UNEXPECTED_END_OF_CHUNK_HEADER": {SeverityError, "Unexpected end of chunk header."},
	"GLB_UNEXPECTED_END_OF_HEADER":       {SeverityError, "Unexpected end of header."},
	"GLB_UNEXPECTED_FIRST_CHUNK":         {SeverityError, "First chunk must be of JSON type. Found %s instead."},
	"GLB_UNKNOWN_CHUNK_TYPE":             {SeverityWarning, "Unknown GLB chunk type: %s."},
}

// Codes returns every issue code the validator can report, sorted.
func Codes() []string {
	out := make([]string, 0, len(codes))
	for c := range codes {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}

// DefaultSeverity returns the severity a code is reported with, and whether the code exists.
func DefaultSeverity(code string) (Severity, bool) {
	d, ok := codes[code]
	return d.severity, ok
}

// Describe returns a code's message with "…" where the reporter fills in a value, and whether the code exists.
func Describe(code string) (string, bool) {
	d, ok := codes[code]
	if !ok {
		return "", false
	}
	var b strings.Builder
	for i := 0; i < len(d.format); i++ {
		c := d.format[i]
		if c != '%' {
			b.WriteByte(c)
			continue
		}
		if i+1 < len(d.format) && d.format[i+1] == '%' {
			b.WriteByte('%')
			i++
			continue
		}
		// skip the verb's flags, width and precision up to its letter
		for i+1 < len(d.format) && !isVerb(d.format[i+1]) {
			i++
		}
		i++
		b.WriteString("…")
	}
	return b.String(), true
}

func isVerb(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// Message is one issue, in the Khronos validator's shape: Pointer is a JSON pointer into the glTF JSON, and Offset is a byte offset into the GLB for container issues.
type Message struct {
	Code     string   `json:"code"`
	Message  string   `json:"message"`
	Severity Severity `json:"severity"`
	Pointer  string   `json:"pointer,omitempty"`
	Offset   *int64   `json:"offset,omitempty"`
}

// Issues are a report's counts and messages, in the order they were found.
type Issues struct {
	NumErrors   int       `json:"numErrors"`
	NumWarnings int       `json:"numWarnings"`
	NumInfos    int       `json:"numInfos"`
	NumHints    int       `json:"numHints"`
	Messages    []Message `json:"messages"`
	Truncated   bool      `json:"truncated"`
}

// Count returns how many messages have severity s.
func (is Issues) Count(s Severity) int {
	switch s {
	case SeverityError:
		return is.NumErrors
	case SeverityWarning:
		return is.NumWarnings
	case SeverityInfo:
		return is.NumInfos
	case SeverityHint:
		return is.NumHints
	}
	return 0
}

// HasCode reports whether any message has the code.
func (is Issues) HasCode(code string) bool {
	return slices.ContainsFunc(is.Messages, func(m Message) bool { return m.Code == code })
}

// Report is what validating one file found, in the shape of the Khronos glTF-Validator's report, without its timestamp so that equal inputs give equal reports.
type Report struct {
	URI              string `json:"uri"`
	MimeType         string `json:"mimeType"`
	ValidatorVersion string `json:"validatorVersion"`
	Issues           Issues `json:"issues"`
	Info             *Info  `json:"info,omitempty"`
}
