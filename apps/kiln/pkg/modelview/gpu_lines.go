package modelview

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

const lineOverlayWGSL = render3d.CameraWGSL + `
struct LineIn {
	@location(0) pos: vec3<f32>,
	@location(1) color: vec4<f32>,
};

struct LineOut {
	@builtin(position) clip: vec4<f32>,
	@location(0) color: vec4<f32>,
};

@vertex fn vs_main(v: LineIn) -> LineOut {
	var out: LineOut;
	var clip = camera.view_proj * vec4<f32>(v.pos, 1.0);
	clip.z = max(0.0, clip.z - 0.0002 * clip.w);
	out.clip = clip;
	out.color = v.color;
	return out;
}

@fragment fn fs_main(in: LineOut) -> @location(0) vec4<f32> {
	return in.color;
}
`

// gpuLineOverlay draws depth-tested 3D line lists (ground grid and wireframe edges)
// inside the main GPU render pass.
type gpuLineOverlay struct {
	dev     *gpu.Device
	pipe    *gpu.Pipeline
	layout  *gpu.BindGroupLayout
	camBuf  *gpu.Buffer
	camBG   *gpu.BindGroup
	camData []byte

	gridBuf   *gpu.Buffer
	gridCount uint32

	wireBuf     *gpu.Buffer
	wireCount   uint32
	wireAnimRev uint64
}

func newGPULineOverlay(dev *gpu.Device, bounds math3d.AABB, hasBounds bool, sampleCount int) (*gpuLineOverlay, error) {
	if dev == nil {
		return nil, errors.New("modelview: nil gpu device")
	}
	if sampleCount <= 0 {
		sampleCount = 1
	}
	mod, err := gpu.CompileWGSL(lineOverlayWGSL)
	if err != nil {
		return nil, fmt.Errorf("modelview: compile line shader: %w", err)
	}
	layout, err := dev.CreateBindGroupLayout(nil, []gpu.BindGroupLayoutEntry{{
		Binding:    0,
		Visibility: gpu.StageVertex,
		Type:       gpu.BindingUniform,
	}})
	if err != nil {
		return nil, fmt.Errorf("modelview: line bind group layout: %w", err)
	}

	camSize := uint64(render3d.CameraUniformSize)
	camBuf, err := dev.CreateBuffer(nil, gpu.BufferDesc{
		Label: "kiln.modelview.lines.camera",
		Size:  camSize,
		Usage: gpu.UsageUniform | gpu.UsageCopyDst,
	})
	if err != nil {
		return nil, fmt.Errorf("modelview: line camera buffer: %w", err)
	}
	camBG, err := dev.CreateBindGroup(nil, layout, []gpu.BindGroupEntry{{
		Binding: 0,
		Buffer:  camBuf,
	}})
	if err != nil {
		_ = camBuf.Close()
		return nil, fmt.Errorf("modelview: line camera bind group: %w", err)
	}

	colorFmt := dev.SurfaceFormat()
	if colorFmt == gpu.FormatUndefined {
		colorFmt = gpu.FormatRGBA8Unorm
	}
	pipe, err := dev.CreatePipeline(nil, gpu.PipelineDesc{
		Label:    "kiln.modelview.lines",
		Vertex:   gpu.ShaderStage{Module: mod, EntryPoint: "vs_main"},
		Fragment: gpu.ShaderStage{Module: mod, EntryPoint: "fs_main"},
		Layouts:  []*gpu.BindGroupLayout{layout},
		VertexBuffers: []gpu.VertexBufferLayout{{
			Stride:   lineVertexStride,
			StepMode: gpu.StepVertex,
			Attributes: []gpu.VertexAttribute{
				{Format: gpu.VertexFloat32x3, Offset: 0, Location: 0},
				{Format: gpu.VertexFloat32x4, Offset: 12, Location: 1},
			},
		}},
		Primitive: gpu.PrimitiveState{
			Topology: gpu.TopologyLineList,
		},
		DepthStencil: &gpu.DepthStencilState{
			Format:       liveDepthFormat,
			DepthWrite:   false,
			DepthCompare: gpu.CompareLessEqual,
		},
		SampleCount: sampleCount,
		Targets: []gpu.ColorTargetState{{
			Format: colorFmt,
			Blend:  gpu.BlendAlpha(),
		}},
	})
	if err != nil {
		_ = camBuf.Close()
		return nil, fmt.Errorf("modelview: line pipeline: %w", err)
	}

	o := &gpuLineOverlay{
		dev:     dev,
		pipe:    pipe,
		layout:  layout,
		camBuf:  camBuf,
		camBG:   camBG,
		camData: make([]byte, render3d.CameraUniformSize),
	}

	gridVerts := buildGridVertices(bounds, hasBounds)
	if len(gridVerts) > 0 {
		raw := encodeLineVertices(gridVerts)
		buf, berr := dev.CreateBuffer(nil, gpu.BufferDesc{
			Label: "kiln.modelview.grid",
			Size:  uint64(len(raw)),
			Usage: gpu.UsageVertex,
			Data:  raw,
		})
		if berr != nil {
			_ = o.Close()
			return nil, fmt.Errorf("modelview: grid buffer: %w", berr)
		}
		o.gridBuf = buf
		o.gridCount = uint32(len(gridVerts))
	}
	return o, nil
}

func (o *gpuLineOverlay) updateCamera(cam *scene3d.Camera) {
	if o == nil || cam == nil || o.camBuf == nil {
		return
	}
	u := render3d.NewCameraUniform(cam)
	u.Encode(o.camData)
	o.dev.WriteBuffer(o.camBuf, 0, o.camData)
}

func (o *gpuLineOverlay) ensureWireframe(built *scenemodel.Built, animRev uint64) error {
	if o == nil || built == nil {
		return nil
	}
	if o.wireBuf != nil && o.wireAnimRev == animRev {
		return nil
	}
	if o.wireBuf != nil {
		_ = o.wireBuf.Close()
		o.wireBuf = nil
		o.wireCount = 0
	}
	verts := buildWireframeVertices(built)
	o.wireAnimRev = animRev
	if len(verts) == 0 {
		return nil
	}
	raw := encodeLineVertices(verts)
	buf, err := o.dev.CreateBuffer(nil, gpu.BufferDesc{
		Label: "kiln.modelview.wireframe",
		Size:  uint64(len(raw)),
		Usage: gpu.UsageVertex,
		Data:  raw,
	})
	if err != nil {
		return fmt.Errorf("modelview: wireframe buffer: %w", err)
	}
	o.wireBuf = buf
	o.wireCount = uint32(len(verts))
	return nil
}

func (o *gpuLineOverlay) drawGrid(pass *gpu.RenderPass) {
	if o == nil || pass == nil || o.pipe == nil || o.gridBuf == nil || o.gridCount == 0 {
		return
	}
	pass.SetPipeline(o.pipe)
	pass.SetBindGroup(0, o.camBG)
	pass.SetVertexBuffer(0, o.gridBuf, 0)
	pass.Draw(o.gridCount, 0)
}

func (o *gpuLineOverlay) drawWireframe(pass *gpu.RenderPass) {
	if o == nil || pass == nil || o.pipe == nil || o.wireBuf == nil || o.wireCount == 0 {
		return
	}
	pass.SetPipeline(o.pipe)
	pass.SetBindGroup(0, o.camBG)
	pass.SetVertexBuffer(0, o.wireBuf, 0)
	pass.Draw(o.wireCount, 0)
}

func (o *gpuLineOverlay) Close() error {
	if o == nil {
		return nil
	}
	var err error
	if o.gridBuf != nil {
		err = errors.Join(err, o.gridBuf.Close())
		o.gridBuf, o.gridCount = nil, 0
	}
	if o.wireBuf != nil {
		err = errors.Join(err, o.wireBuf.Close())
		o.wireBuf, o.wireCount = nil, 0
	}
	if o.camBuf != nil {
		err = errors.Join(err, o.camBuf.Close())
		o.camBuf = nil
	}
	if o.pipe != nil {
		err = errors.Join(err, o.pipe.Close())
		o.pipe = nil
	}
	return err
}
