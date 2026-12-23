package modelview

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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

type dynamicLineBuffer struct {
	buf      *gpu.Buffer
	capacity uint64
	count    uint32
	animRev  uint64
	valid    bool
	allocs   uint64
}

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

	wire   dynamicLineBuffer
	bounds dynamicLineBuffer
	skel   dynamicLineBuffer
	coll   dynamicLineBuffer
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

func (o *gpuLineOverlay) ensureLineBuffer(slot *dynamicLineBuffer, animRev uint64, label string, build func() []lineVertex) error {
	if slot.valid && slot.animRev == animRev {
		return nil
	}
	verts := build()
	slot.animRev = animRev
	slot.valid = true
	if len(verts) == 0 {
		slot.count = 0
		return nil
	}
	raw := encodeLineVertices(verts)
	need := uint64(len(raw))
	if slot.buf != nil && slot.capacity >= need {
		o.dev.WriteBuffer(slot.buf, 0, raw)
		slot.count = uint32(len(verts))
		return nil
	}
	if slot.buf != nil {
		_ = slot.buf.Close()
		slot.buf = nil
		slot.capacity = 0
		slot.count = 0
	}
	b, err := o.dev.CreateBuffer(nil, gpu.BufferDesc{
		Label: label,
		Size:  need,
		Usage: gpu.UsageVertex | gpu.UsageCopyDst,
		Data:  raw,
	})
	if err != nil {
		slot.valid = false
		return fmt.Errorf("modelview: %s buffer: %w", label, err)
	}
	slot.buf = b
	slot.capacity = need
	slot.count = uint32(len(verts))
	slot.allocs++
	return nil
}

func (o *gpuLineOverlay) ensureWireframe(built *scenemodel.Built, animRev uint64) error {
	if o == nil || built == nil {
		return nil
	}
	return o.ensureLineBuffer(&o.wire, animRev, "kiln.modelview.wireframe", func() []lineVertex {
		return buildWireframeVertices(built)
	})
}

func (o *gpuLineOverlay) ensureBounds(built *scenemodel.Built, animRev uint64) error {
	if o == nil || built == nil {
		return nil
	}
	return o.ensureLineBuffer(&o.bounds, animRev, "kiln.modelview.bounds", func() []lineVertex {
		return buildBoundsVertices(built)
	})
}

func (o *gpuLineOverlay) ensureSkeleton(built *scenemodel.Built, animRev uint64) error {
	if o == nil || built == nil {
		return nil
	}
	return o.ensureLineBuffer(&o.skel, animRev, "kiln.modelview.skeleton", func() []lineVertex {
		return buildSkeletonVertices(built)
	})
}

func (o *gpuLineOverlay) ensureColliders(built *scenemodel.Built, animRev uint64) error {
	if o == nil || built == nil {
		return nil
	}
	return o.ensureLineBuffer(&o.coll, animRev, "kiln.modelview.colliders", func() []lineVertex {
		return buildColliderVertices(built)
	})
}

func (o *gpuLineOverlay) drawBuffer(pass *gpu.RenderPass, buf *gpu.Buffer, count uint32) {
	if o == nil || pass == nil || o.pipe == nil || buf == nil || count == 0 {
		return
	}
	pass.SetPipeline(o.pipe)
	pass.SetBindGroup(0, o.camBG)
	pass.SetVertexBuffer(0, buf, 0)
	pass.Draw(count, 0)
}

func (o *gpuLineOverlay) drawGrid(pass *gpu.RenderPass) {
	o.drawBuffer(pass, o.gridBuf, o.gridCount)
}

func (o *gpuLineOverlay) drawWireframe(pass *gpu.RenderPass) {
	o.drawBuffer(pass, o.wire.buf, o.wire.count)
}

func (o *gpuLineOverlay) drawBounds(pass *gpu.RenderPass) {
	o.drawBuffer(pass, o.bounds.buf, o.bounds.count)
}

func (o *gpuLineOverlay) drawSkeleton(pass *gpu.RenderPass) {
	o.drawBuffer(pass, o.skel.buf, o.skel.count)
}

func (o *gpuLineOverlay) drawColliders(pass *gpu.RenderPass) {
	o.drawBuffer(pass, o.coll.buf, o.coll.count)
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
	closeSlot := func(s *dynamicLineBuffer) {
		if s.buf != nil {
			err = errors.Join(err, s.buf.Close())
			s.buf = nil
		}
		s.capacity, s.count, s.animRev, s.valid = 0, 0, 0, false
	}
	closeSlot(&o.wire)
	closeSlot(&o.bounds)
	closeSlot(&o.skel)
	closeSlot(&o.coll)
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
