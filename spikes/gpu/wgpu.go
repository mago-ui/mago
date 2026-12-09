package main

// Minimal wgpu-native (webgpu.h of v29) bindings through purego: enough to
// open a surface, clear it and draw scissored rectangles with one pipeline.
// Struct layouts mirror webgpu.h on 64-bit targets.

import (
	"fmt"
	"log"
	"math"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	sTypeShaderSourceWGSL          = 0x02
	sTypeSurfaceSourceMetalLayer   = 0x04
	sTypeSurfaceSourceWindowsHWND  = 0x05
	sTypeSurfaceSourceWaylandSurf  = 0x07
	callbackModeAllowSpontaneous   = 0x03
	requestStatusSuccess           = 0x01
	textureUsageRenderAttachment   = 0x10
	presentModeFifo                = 0x01
	compositeAlphaOpaque           = 0x01
	loadOpClear                    = 0x02
	storeOpStore                   = 0x01
	topologyTriangleList           = 0x04
	frontFaceCCW                   = 0x01
	cullModeNone                   = 0x01
	colorWriteAll                  = 0x0F
	depthSliceUndefined            = math.MaxUint32
	featureLevelCore               = 0x02
	powerHighPerformance           = 0x02
	formatBGRA8Unorm               = 0x1B
	formatBGRA8UnormSrgb           = 0x1C
	formatRGBA8Unorm               = 0x16
	formatRGBA8UnormSrgb           = 0x17
	textureStatusSuccessOptimal    = 0x01
	textureStatusSuccessSuboptimal = 0x02
	textureStatusTimeout           = 0x03
	textureStatusOutdated          = 0x04
)

type stringView struct {
	data   *byte
	length uintptr
}

const strlen = ^uintptr(0) // WGPU_STRLEN

func sv(s string) stringView {
	if s == "" {
		return stringView{nil, strlen}
	}
	b := []byte(s)
	return stringView{&b[0], uintptr(len(b))}
}

func (s stringView) String() string {
	if s.data == nil {
		return ""
	}
	if s.length == strlen {
		return goString(s.data)
	}
	return string(unsafe.Slice(s.data, s.length))
}

type chainedStruct struct {
	next  uintptr
	sType uint32
	_     uint32
}

type surfaceSourceWayland struct {
	chain            chainedStruct
	display, surface uintptr
}

type surfaceSourceHWND struct {
	chain           chainedStruct
	hinstance, hwnd uintptr
}

type surfaceSourceMetalLayer struct {
	chain chainedStruct
	layer uintptr
}

type surfaceDescriptor struct {
	next  uintptr
	label stringView
}

type requestAdapterOptions struct {
	next                 uintptr
	featureLevel         uint32
	powerPreference      uint32
	forceFallbackAdapter uint32
	backendType          uint32
	compatibleSurface    uintptr
}

type callbackInfo struct {
	next     uintptr
	mode     uint32
	_        uint32
	callback uintptr
	ud1, ud2 uintptr
}

type adapterInfo struct {
	next                                         uintptr
	vendor, architecture, device, description    stringView
	backendType, adapterType, vendorID, deviceID uint32
	subgroupMin, subgroupMax                     uint32
}

type surfaceCapabilities struct {
	next             uintptr
	usages           uint64
	formatCount      uintptr
	formats          *uint32
	presentModeCount uintptr
	presentModes     *uint32
	alphaModeCount   uintptr
	alphaModes       *uint32
}

type surfaceConfiguration struct {
	next            uintptr
	device          uintptr
	format          uint32
	_               uint32
	usage           uint64
	width, height   uint32
	viewFormatCount uintptr
	viewFormats     uintptr
	alphaMode       uint32
	presentMode     uint32
}

type surfaceTexture struct {
	next    uintptr
	texture uintptr
	status  uint32
	_       uint32
}

type wgpuColor struct{ r, g, b, a float64 }

type colorAttachment struct {
	next          uintptr
	view          uintptr
	depthSlice    uint32
	_             uint32
	resolveTarget uintptr
	loadOp        uint32
	storeOp       uint32
	clear         wgpuColor
}

type renderPassDescriptor struct {
	next                 uintptr
	label                stringView
	colorAttachmentCount uintptr
	colorAttachments     *colorAttachment
	depthStencil         uintptr
	occlusionQuerySet    uintptr
	timestampWrites      uintptr
}

type shaderSourceWGSL struct {
	chain chainedStruct
	code  stringView
}

type shaderModuleDescriptor struct {
	next  uintptr
	label stringView
}

type vertexState struct {
	next          uintptr
	module        uintptr
	entryPoint    stringView
	constantCount uintptr
	constants     uintptr
	bufferCount   uintptr
	buffers       uintptr
}

type primitiveState struct {
	next                                                    uintptr
	topology, stripIndexFormat, frontFace, cullMode, unclip uint32
	_                                                       uint32
}

type multisampleState struct {
	next                         uintptr
	count, mask, alphaToCoverage uint32
	_                            uint32
}

type colorTargetState struct {
	next      uintptr
	format    uint32
	_         uint32
	blend     uintptr
	writeMask uint64
}

type fragmentState struct {
	next          uintptr
	module        uintptr
	entryPoint    stringView
	constantCount uintptr
	constants     uintptr
	targetCount   uintptr
	targets       *colorTargetState
}

type renderPipelineDescriptor struct {
	next         uintptr
	label        stringView
	layout       uintptr
	vertex       vertexState
	primitive    primitiveState
	depthStencil uintptr
	multisample  multisampleState
	fragment     *fragmentState
}

var (
	wgpuCreateInstance                  func(desc uintptr) uintptr
	wgpuInstanceCreateSurface           func(inst uintptr, desc *surfaceDescriptor) uintptr
	wgpuInstanceProcessEvents           func(inst uintptr)
	wgpuInstanceEnumerateAdapters       func(inst uintptr, opts uintptr, out *uintptr) uintptr
	wgpuAdapterGetInfo                  func(adapter uintptr, info *adapterInfo) uint32
	wgpuDeviceGetQueue                  func(device uintptr) uintptr
	wgpuSurfaceGetCapabilities          func(surface, adapter uintptr, caps *surfaceCapabilities) uint32
	wgpuSurfaceConfigure                func(surface uintptr, cfg *surfaceConfiguration)
	wgpuSurfaceGetCurrentTexture        func(surface uintptr, out *surfaceTexture)
	wgpuSurfacePresent                  func(surface uintptr) uint32
	wgpuTextureCreateView               func(tex uintptr, desc uintptr) uintptr
	wgpuTextureRelease                  func(tex uintptr)
	wgpuTextureViewRelease              func(view uintptr)
	wgpuDeviceCreateCommandEncoder      func(device uintptr, desc uintptr) uintptr
	wgpuCommandEncoderBeginRenderPass   func(enc uintptr, desc *renderPassDescriptor) uintptr
	wgpuCommandEncoderFinish            func(enc uintptr, desc uintptr) uintptr
	wgpuCommandEncoderRelease           func(enc uintptr)
	wgpuCommandBufferRelease            func(buf uintptr)
	wgpuRenderPassEncoderSetPipeline    func(pass, pipeline uintptr)
	wgpuRenderPassEncoderSetScissorRect func(pass uintptr, x, y, w, h uint32)
	wgpuRenderPassEncoderDraw           func(pass uintptr, vertexCount, instanceCount, firstVertex, firstInstance uint32)
	wgpuRenderPassEncoderEnd            func(pass uintptr)
	wgpuRenderPassEncoderRelease        func(pass uintptr)
	wgpuQueueSubmit                     func(queue uintptr, n uintptr, cmds *uintptr)
	wgpuDeviceCreateShaderModule        func(device uintptr, desc *shaderModuleDescriptor) uintptr
	wgpuDeviceCreateRenderPipeline      func(device uintptr, desc *renderPipelineDescriptor) uintptr
)

// Hot-path entry points are called with purego.SyscallN: RegisterLibFunc
// wrappers go through reflection and cost ~0.6 µs per call, SyscallN ~0.2 µs.
var fnSetScissorRect, fnDraw uintptr

func bindWGPU(lib uintptr) {
	fnSetScissorRect = symbol(lib, "wgpuRenderPassEncoderSetScissorRect")
	fnDraw = symbol(lib, "wgpuRenderPassEncoderDraw")
	r := func(fptr any, name string) { purego.RegisterLibFunc(fptr, lib, name) }
	r(&wgpuCreateInstance, "wgpuCreateInstance")
	r(&wgpuInstanceCreateSurface, "wgpuInstanceCreateSurface")
	r(&wgpuInstanceProcessEvents, "wgpuInstanceProcessEvents")
	r(&wgpuInstanceEnumerateAdapters, "wgpuInstanceEnumerateAdapters")
	bindRequests(r)
	r(&wgpuAdapterGetInfo, "wgpuAdapterGetInfo")
	r(&wgpuDeviceGetQueue, "wgpuDeviceGetQueue")
	r(&wgpuSurfaceGetCapabilities, "wgpuSurfaceGetCapabilities")
	r(&wgpuSurfaceConfigure, "wgpuSurfaceConfigure")
	r(&wgpuSurfaceGetCurrentTexture, "wgpuSurfaceGetCurrentTexture")
	r(&wgpuSurfacePresent, "wgpuSurfacePresent")
	r(&wgpuTextureCreateView, "wgpuTextureCreateView")
	r(&wgpuTextureRelease, "wgpuTextureRelease")
	r(&wgpuTextureViewRelease, "wgpuTextureViewRelease")
	r(&wgpuDeviceCreateCommandEncoder, "wgpuDeviceCreateCommandEncoder")
	r(&wgpuCommandEncoderBeginRenderPass, "wgpuCommandEncoderBeginRenderPass")
	r(&wgpuCommandEncoderFinish, "wgpuCommandEncoderFinish")
	r(&wgpuCommandEncoderRelease, "wgpuCommandEncoderRelease")
	r(&wgpuCommandBufferRelease, "wgpuCommandBufferRelease")
	r(&wgpuRenderPassEncoderSetPipeline, "wgpuRenderPassEncoderSetPipeline")
	r(&wgpuRenderPassEncoderSetScissorRect, "wgpuRenderPassEncoderSetScissorRect")
	r(&wgpuRenderPassEncoderDraw, "wgpuRenderPassEncoderDraw")
	r(&wgpuRenderPassEncoderEnd, "wgpuRenderPassEncoderEnd")
	r(&wgpuRenderPassEncoderRelease, "wgpuRenderPassEncoderRelease")
	r(&wgpuQueueSubmit, "wgpuQueueSubmit")
	r(&wgpuDeviceCreateShaderModule, "wgpuDeviceCreateShaderModule")
	r(&wgpuDeviceCreateRenderPipeline, "wgpuDeviceCreateRenderPipeline")
}

// gpu is an initialized device bound to one window surface.
type gpu struct {
	instance, surface, adapter, device, queue, pipeline uintptr
	format                                              uint32
	srgb                                                bool
	info                                                string
	width, height                                       int
	acquire, work, encode                               time.Duration // waiting for a swapchain image; encode+submit+present; encode only
	calls                                               int           // wgpu calls made while encoding
}

// Results of the adapter and device requests, set by the callbacks in
// wgpu_cb_*.go (their signatures depend on the C ABI).
var (
	gotAdapter, gotDevice uintptr
	requestErr            string
)

func onAdapter(status uint32, adapter uintptr, msg string) {
	if status == requestStatusSuccess {
		gotAdapter = adapter
	} else {
		requestErr = msg
	}
}

func onDevice(status uint32, device uintptr, msg string) {
	if status == requestStatusSuccess {
		gotDevice = device
	} else {
		requestErr = msg
	}
}

// WGPUBackendType values.
const (
	backendD3D12    = 4
	backendMetal    = 5
	backendVulkan   = 6
	backendOpenGL   = 7
	backendOpenGLES = 8
)

func newGPU(win window, want string) (*gpu, error) {
	width, height := win.pixelSize()
	g := &gpu{width: width, height: height}
	if g.instance = wgpuCreateInstance(0); g.instance == 0 {
		return nil, fmt.Errorf("wgpuCreateInstance failed")
	}
	// The OS-specific WGPUSurfaceSource* struct, owned by the window.
	desc := surfaceDescriptor{next: uintptr(win.surfaceSource()), label: sv("")}
	g.surface = wgpuInstanceCreateSurface(g.instance, &desc)
	runtime.KeepAlive(win)
	if g.surface == 0 {
		return nil, fmt.Errorf("wgpuInstanceCreateSurface failed")
	}

	// List every adapter (wgpu.h extension) so the log shows what was skipped.
	count := wgpuInstanceEnumerateAdapters(g.instance, 0, nil)
	all := make([]uintptr, max(count, 1))
	wgpuInstanceEnumerateAdapters(g.instance, 0, &all[0])
	for _, a := range all[:count] {
		desc := describeAdapter(a)
		log.Printf("adapter available: %s", desc)
		if want != "" && gotAdapter == 0 && strings.Contains(strings.ToLower(desc), strings.ToLower(want)) {
			gotAdapter = a
		}
	}
	backend := uint32(0)
	if want == "gl" { // ask wgpu for an OpenGL adapter that can present to this surface
		backend, want, gotAdapter = backendOpenGL, "", 0
	}
	if want != "" && gotAdapter == 0 {
		return nil, fmt.Errorf("no adapter matches %q", want)
	}
	// Mago's default on Windows is D3D12 (ADR 0003): it ships with every
	// Windows 10+, while wgpu's own choice was Vulkan whenever a Vulkan
	// driver is installed. -adapter vulkan (or any adapter name) overrides.
	if want == "" && backend == 0 && runtime.GOOS == "windows" {
		backend = backendD3D12
	}
	for gotAdapter == 0 {
		requestErr = ""
		opts := requestAdapterOptions{featureLevel: featureLevelCore, powerPreference: powerHighPerformance,
			backendType: backend, compatibleSurface: g.surface}
		requestAdapter(g.instance, &opts, callbackInfo{mode: callbackModeAllowSpontaneous, callback: adapterCB})
		for range 1000 {
			if gotAdapter != 0 || requestErr != "" {
				break
			}
			wgpuInstanceProcessEvents(g.instance)
		}
		if gotAdapter != 0 || backend != backendD3D12 {
			break
		}
		log.Printf("no D3D12 adapter (%s); letting wgpu choose", requestErr)
		backend = 0
	}
	if gotAdapter == 0 {
		return nil, fmt.Errorf("no adapter: %s", requestErr)
	}
	g.adapter = gotAdapter
	g.info = describeAdapter(g.adapter)

	requestDevice(g.adapter, callbackInfo{mode: callbackModeAllowSpontaneous, callback: deviceCB})
	for range 1000 {
		if gotDevice != 0 || requestErr != "" {
			break
		}
		wgpuInstanceProcessEvents(g.instance)
	}
	if gotDevice == 0 {
		return nil, fmt.Errorf("no device: %s", requestErr)
	}
	g.device = gotDevice
	g.queue = wgpuDeviceGetQueue(g.device)

	var caps surfaceCapabilities
	wgpuSurfaceGetCapabilities(g.surface, g.adapter, &caps)
	formats := unsafe.Slice(caps.formats, caps.formatCount)
	if len(formats) == 0 {
		return nil, fmt.Errorf("surface reports no formats")
	}
	g.format = formats[0]
	for _, f := range formats { // prefer a non-sRGB format: colors are given in sRGB already
		if f == formatBGRA8Unorm || f == formatRGBA8Unorm {
			g.format = f
			break
		}
	}
	g.srgb = g.format == formatBGRA8UnormSrgb || g.format == formatRGBA8UnormSrgb
	g.configure(width, height)
	if err := g.makePipeline(); err != nil {
		return nil, err
	}
	return g, nil
}

func describeAdapter(a uintptr) string {
	var info adapterInfo
	if wgpuAdapterGetInfo(a, &info) != 1 {
		return "?"
	}
	backends := map[uint32]string{backendMetal: "Metal", backendD3D12: "D3D12", backendVulkan: "Vulkan", backendOpenGL: "OpenGL", backendOpenGLES: "OpenGLES"}
	types := map[uint32]string{1: "discrete", 2: "integrated", 3: "CPU", 4: "unknown"}
	return fmt.Sprintf("%s (%s, %s, %s)", info.device, backends[info.backendType], types[info.adapterType], info.description)
}

func (g *gpu) configure(w, h int) {
	g.width, g.height = w, h
	cfg := surfaceConfiguration{device: g.device, format: g.format, usage: textureUsageRenderAttachment,
		width: uint32(w), height: uint32(h), alphaMode: compositeAlphaOpaque, presentMode: presentModeFifo}
	wgpuSurfaceConfigure(g.surface, &cfg)
}

// makePipeline builds one pipeline: a full-screen triangle in a solid color.
// Rectangles are drawn by restricting it with a scissor rect, so the spike
// needs no vertex or uniform buffers.
func (g *gpu) makePipeline() error {
	r, gr, b := g.color(0x6750A4)
	code := fmt.Sprintf(`
@vertex fn vs(@builtin(vertex_index) i: u32) -> @builtin(position) vec4f {
	var p = array<vec2f, 3>(vec2f(-1.0, -1.0), vec2f(3.0, -1.0), vec2f(-1.0, 3.0));
	return vec4f(p[i], 0.0, 1.0);
}
@fragment fn fs() -> @location(0) vec4f { return vec4f(%f, %f, %f, 1.0); }
`, r, gr, b)
	src := shaderSourceWGSL{chain: chainedStruct{sType: sTypeShaderSourceWGSL}, code: sv(code)}
	smd := shaderModuleDescriptor{next: uintptr(unsafe.Pointer(&src)), label: sv("")}
	module := wgpuDeviceCreateShaderModule(g.device, &smd)
	runtime.KeepAlive(&src)
	if module == 0 {
		return fmt.Errorf("shader module failed")
	}
	target := colorTargetState{format: g.format, writeMask: colorWriteAll}
	frag := fragmentState{module: module, entryPoint: sv("fs"), targetCount: 1, targets: &target}
	desc := renderPipelineDescriptor{
		label:       sv(""),
		vertex:      vertexState{module: module, entryPoint: sv("vs")},
		primitive:   primitiveState{topology: topologyTriangleList, frontFace: frontFaceCCW, cullMode: cullModeNone},
		multisample: multisampleState{count: 1, mask: math.MaxUint32},
		fragment:    &frag,
	}
	if g.pipeline = wgpuDeviceCreateRenderPipeline(g.device, &desc); g.pipeline == 0 {
		return fmt.Errorf("render pipeline failed")
	}
	return nil
}

// color converts 0xRRGGBB to the surface's color space.
func (g *gpu) color(rgb uint32) (r, gr, b float64) {
	c := func(v uint32) float64 {
		x := float64(v&0xFF) / 255
		if g.srgb {
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return x
	}
	return c(rgb >> 16), c(rgb >> 8), c(rgb)
}

type rect struct{ x, y, w, h int }

// frame clears to the background and draws rects. It reports whether the
// surface must be reconfigured.
func (g *gpu) frame(bg uint32, rects []rect) (reconfigure bool, err error) {
	var st surfaceTexture
	t0 := time.Now()
	wgpuSurfaceGetCurrentTexture(g.surface, &st)
	t1 := time.Now()
	g.acquire += t1.Sub(t0)
	defer func() { g.work += time.Since(t1) }()
	switch st.status {
	case textureStatusSuccessOptimal, textureStatusSuccessSuboptimal:
	case textureStatusTimeout:
		return false, nil
	case textureStatusOutdated:
		return true, nil
	default:
		return false, fmt.Errorf("get current texture: status %d", st.status)
	}
	encStart := time.Now()
	view := wgpuTextureCreateView(st.texture, 0)
	enc := wgpuDeviceCreateCommandEncoder(g.device, 0)
	r, gr, b := g.color(bg)
	att := colorAttachment{view: view, depthSlice: depthSliceUndefined, loadOp: loadOpClear, storeOp: storeOpStore,
		clear: wgpuColor{r, gr, b, 1}}
	pd := renderPassDescriptor{label: sv(""), colorAttachmentCount: 1, colorAttachments: &att}
	pass := wgpuCommandEncoderBeginRenderPass(enc, &pd)
	wgpuRenderPassEncoderSetPipeline(pass, g.pipeline)
	for _, rc := range rects {
		x0, y0 := max(rc.x, 0), max(rc.y, 0)
		x1, y1 := min(rc.x+rc.w, g.width), min(rc.y+rc.h, g.height)
		if x1 <= x0 || y1 <= y0 {
			continue
		}
		purego.SyscallN(fnSetScissorRect, pass, uintptr(x0), uintptr(y0), uintptr(x1-x0), uintptr(y1-y0))
		purego.SyscallN(fnDraw, pass, 3, 1, 0, 0)
	}
	wgpuRenderPassEncoderEnd(pass)
	cmd := wgpuCommandEncoderFinish(enc, 0)
	g.encode += time.Since(encStart)
	g.calls += 4 + 2*len(rects)
	wgpuQueueSubmit(g.queue, 1, &cmd)
	wgpuSurfacePresent(g.surface)
	wgpuCommandBufferRelease(cmd)
	wgpuRenderPassEncoderRelease(pass)
	wgpuCommandEncoderRelease(enc)
	wgpuTextureViewRelease(view)
	wgpuTextureRelease(st.texture)
	return st.status == textureStatusSuccessSuboptimal, nil
}
