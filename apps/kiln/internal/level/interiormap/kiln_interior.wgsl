// Kiln interior mapping for NSGo Game custom materials, written by kiln interiormap -engine nsgo: every window shows a furnished room behind it, a box interior_depth times as deep as it is wide, from the room atlas kiln interiormap -atlas baked.
// NSGo Game: <name>.interior.material.yaml names this file as its shader, binds the atlas as texture param interior_rooms and sets float params interior_cols and interior_rows (the atlas grid, rooms across and variants down), interior_depth (the bake's room depth over width) and interior_cell (a cell's width in pixels); <name>.scene.yaml draws <name>.windows.glb through it over <name>.shell.glb, the rest of the facade.
// Each window's TEXCOORD_0 is its own UVs, u to the right and v down seen from outside, with u moved 2 * cell along, where cell is the window's atlas cell, variant * interior_cols + room: NSGo Game feeds a custom shader only POSITION, NORMAL and TEXCOORD_0 (render3d/custom_material.go:1658 and mesh.go:227 of v0.7.0) and no tangents, so the cell rides in TEXCOORD_0 instead of TEXCOORD_1 and the window's axes come from its normal, as kiln interiormap levelled them.

struct PBRDrawUniform {
	model: mat4x4<f32>,
	normal_matrix: mat4x4<f32>,
	base_color: vec4<f32>,
	pbr_params: vec4<f32>,
	emissive: vec4<f32>,
	visibility: vec4<u32>,
}

@group(2) @binding(0) var<uniform> pbr_draw: PBRDrawUniform;

struct VertexIn {
	@location(0) pos: vec3<f32>,
	@location(1) normal: vec3<f32>,
	@location(2) uv: vec2<f32>,
}

struct VertexOut {
	@builtin(position) clip: vec4<f32>,
	@location(0) world_pos: vec3<f32>,
	@location(1) world_normal: vec3<f32>,
	@location(2) uv: vec2<f32>,
}

// kiln_interior_uv is kiln's interiormap.CellUV: the point of a room cell, from 0 to 1 with v down, that a window's pixel at window UV uv sees along dir, a view direction in window space (x along +u, y along +v, z into the room) of any length. It casts the ray into the box behind the window and projects the wall it hits the way the bake camera, 1 / (1 + 2 * depth) of a cell from the back wall, saw it.
fn kiln_interior_uv(uv: vec2<f32>, dir: vec3<f32>, depth: f32) -> vec2<f32> {
	let d = vec3<f32>(dir.x, dir.y, max(dir.z, 1e-4) / depth);
	var t = 1.0 / d.z;
	if (d.x > 0.0) {
		t = min(t, (1.0 - uv.x) / d.x);
	} else if (d.x < 0.0) {
		t = min(t, -uv.x / d.x);
	}
	if (d.y > 0.0) {
		t = min(t, (1.0 - uv.y) / d.y);
	} else if (d.y < 0.0) {
		t = min(t, -uv.y / d.y);
	}
	let h = vec3<f32>(uv + t * d.xy, t * d.z);
	let s = 1.0 / (1.0 + 2.0 * depth * h.z);
	return vec2<f32>(0.5) + (h.xy - vec2<f32>(0.5)) * s;
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	let world = pbr_draw.model * vec4<f32>(in.pos, 1.0);
	var out: VertexOut;
	out.clip = camera.view_proj * world;
	out.world_pos = world.xyz;
	out.world_normal = (pbr_draw.normal_matrix * vec4<f32>(in.normal, 0.0)).xyz;
	out.uv = in.uv;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	// The view ray from the eye, or along an orthographic camera's view.
	var ray = -camera.eye.xyz;
	if (camera.eye.w > 0.0) {
		ray = in.world_pos - camera.eye.xyz;
	}
	// Windows stand upright: their outward normal is levelled, +u runs along up x normal and +v down.
	var n = vec3<f32>(in.world_normal.x, 0.0, in.world_normal.z);
	n = select(vec3<f32>(0.0, 0.0, 1.0), normalize(n), dot(n, n) > 1e-12);
	let right = normalize(cross(vec3<f32>(0.0, 1.0, 0.0), n));
	let up = cross(n, right);
	let dir = vec3<f32>(dot(ray, right), -dot(ray, up), -dot(ray, n));

	let cell = floor(in.uv.x * 0.5);
	let uv = clamp(vec2<f32>(in.uv.x - 2.0 * cell, in.uv.y), vec2<f32>(0.0), vec2<f32>(1.0));
	// Half a texel in from the cell's edges, so linear filtering never reaches the neighbouring room.
	let inset = 0.5 / max(material.interior_cell, 1.0);
	let room = clamp(kiln_interior_uv(uv, dir, material.interior_depth), vec2<f32>(inset), vec2<f32>(1.0 - inset));
	let row = floor(cell / material.interior_cols);
	let col = cell - row * material.interior_cols;
	let atlas_uv = (vec2<f32>(col, row) + room) / vec2<f32>(material.interior_cols, material.interior_rows);
	let c = textureSampleLevel(interior_rooms, interior_rooms_sampler, atlas_uv, 0.0);
	// The rooms draw unlit, as baked: NSGo Game gives a custom shader no scene lights and no output encoding, and uploads params.texture without sRGB decoding (https://github.com/nsgo-dev/nsgo-game/issues/4242), so the atlas's sRGB texels pass straight through to the 8-bit target, and a scene with environment.glow would encode them twice.
	return vec4<f32>(c.rgb, 1.0);
}
