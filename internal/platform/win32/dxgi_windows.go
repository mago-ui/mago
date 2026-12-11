package win32

// Software frames reach the screen through a DXGI flip-model swap chain
// (Direct3D 11, WARP if there is no GPU), not GDI: on Windows 10 GDI lost
// 16% of frames during live resize (ADR 0004). The GPU only copies the
// frame: one UpdateSubresource and one Present per frame.
//
// COM is called through vtables with SyscallN; indices are from d3d11.h and
// dxgi1_2.h.

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	d3d11                 = windows.NewLazySystemDLL("d3d11.dll")
	procD3D11CreateDevice = d3d11.NewProc("D3D11CreateDevice")

	iidIDXGIDevice     = windows.GUID{Data1: 0x54ec77fa, Data2: 0x1377, Data3: 0x44e6, Data4: [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}
	iidIDXGIFactory2   = windows.GUID{Data1: 0x50c83a1c, Data2: 0xe072, Data3: 0x4c48, Data4: [8]byte{0x87, 0xb0, 0x36, 0x30, 0xfa, 0x36, 0xa6, 0xd0}}
	iidID3D11Texture2D = windows.GUID{Data1: 0x6f15aaf2, Data2: 0xd208, Data3: 0x4e89, Data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
)

const (
	d3dDriverTypeHardware = 1
	d3dDriverTypeWARP     = 5
	d3d11CreateBGRA       = 0x20
	d3d11SDKVersion       = 7

	dxgiFormatB8G8R8A8    = 87
	dxgiUsageRenderTarget = 0x20
	dxgiScalingNone       = 1
	dxgiSwapFlipSeq       = 3 // Windows 8+
	dxgiSwapFlipDiscard   = 4 // Windows 10+

	// vtable slots
	vtQueryInterface  = 0
	vtRelease         = 2
	vtGetParent       = 6  // IDXGIObject
	vtGetAdapter      = 7  // IDXGIDevice
	vtCreateSCForHwnd = 15 // IDXGIFactory2
	vtPresent         = 8  // IDXGISwapChain
	vtGetBuffer       = 9
	vtResizeBuffers   = 13
	vtUpdateSubres    = 48 // ID3D11DeviceContext
)

type swapChainDesc1 struct {
	width, height, format uint32
	stereo                int32
	sampleCount, quality  uint32
	bufferUsage           uint32
	bufferCount           uint32
	scaling               uint32
	swapEffect            uint32
	alphaMode             uint32
	flags                 uint32
}

// comCall calls method slot of the COM object obj. Like LazyProc.Call,
// pointers passed as uintptr are moved to the heap so they stay valid.
//
//go:uintptrescapes
func comCall(obj uintptr, slot int, args ...uintptr) uintptr {
	// obj points to COM memory whose first word is the vtable pointer.
	vtblPtr := **(**uintptr)(unsafe.Pointer(&obj))
	fn := (*(**[128]uintptr)(unsafe.Pointer(&vtblPtr)))[slot]
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

func comRelease(obj uintptr) {
	if obj != 0 {
		comCall(obj, vtRelease)
	}
}

func failed(hr uintptr) bool { return int32(hr) < 0 }

type dxgiPresenter struct {
	device, context, swapChain uintptr
	w, h                       int
	driver                     string
}

func newDXGIPresenter(hwnd uintptr, w, h int) (*dxgiPresenter, error) {
	if err := procD3D11CreateDevice.Find(); err != nil {
		return nil, err
	}
	p := &dxgiPresenter{w: w, h: h}
	for _, dt := range []uintptr{d3dDriverTypeHardware, d3dDriverTypeWARP} {
		var level uint32
		hr, _, _ := procD3D11CreateDevice.Call(0, dt, 0, d3d11CreateBGRA, 0, 0, d3d11SDKVersion,
			uintptr(unsafe.Pointer(&p.device)), uintptr(unsafe.Pointer(&level)), uintptr(unsafe.Pointer(&p.context)))
		if !failed(hr) {
			p.driver = map[uintptr]string{d3dDriverTypeHardware: "hardware", d3dDriverTypeWARP: "WARP"}[dt]
			p.driver += fmt.Sprintf(", feature level 0x%X", level)
			break
		}
		p.device, p.context = 0, 0
	}
	if p.device == 0 {
		return nil, fmt.Errorf("D3D11CreateDevice failed (hardware and WARP)")
	}
	// The swap chain must come from the factory that made the device.
	var dxgiDev, adapter, factory uintptr
	defer func() { comRelease(dxgiDev); comRelease(adapter); comRelease(factory) }()
	if hr := comCall(p.device, vtQueryInterface, uintptr(unsafe.Pointer(&iidIDXGIDevice)), uintptr(unsafe.Pointer(&dxgiDev))); failed(hr) {
		p.close()
		return nil, fmt.Errorf("QueryInterface(IDXGIDevice): 0x%08X", uint32(hr))
	}
	if hr := comCall(dxgiDev, vtGetAdapter, uintptr(unsafe.Pointer(&adapter))); failed(hr) {
		p.close()
		return nil, fmt.Errorf("IDXGIDevice.GetAdapter: 0x%08X", uint32(hr))
	}
	if hr := comCall(adapter, vtGetParent, uintptr(unsafe.Pointer(&iidIDXGIFactory2)), uintptr(unsafe.Pointer(&factory))); failed(hr) {
		p.close()
		return nil, fmt.Errorf("GetParent(IDXGIFactory2): 0x%08X", uint32(hr))
	}
	var lastHR uintptr
	for _, effect := range []uint32{dxgiSwapFlipDiscard, dxgiSwapFlipSeq} {
		desc := swapChainDesc1{width: uint32(w), height: uint32(h), format: dxgiFormatB8G8R8A8, sampleCount: 1,
			bufferUsage: dxgiUsageRenderTarget, bufferCount: 2, scaling: dxgiScalingNone, swapEffect: effect}
		lastHR = comCall(factory, vtCreateSCForHwnd, p.device, hwnd, uintptr(unsafe.Pointer(&desc)), 0, 0,
			uintptr(unsafe.Pointer(&p.swapChain)))
		if !failed(lastHR) {
			p.driver += map[uint32]string{dxgiSwapFlipDiscard: ", flip discard", dxgiSwapFlipSeq: ", flip sequential"}[effect]
			return p, nil
		}
		p.swapChain = 0
	}
	p.close()
	return nil, fmt.Errorf("CreateSwapChainForHwnd: 0x%08X", uint32(lastHR))
}

// resize resizes the swap chain buffers. Call it on the window thread:
// DXGI may send the window messages.
func (p *dxgiPresenter) resize(w, h int) error {
	if w == p.w && h == p.h {
		return nil
	}
	if hr := comCall(p.swapChain, vtResizeBuffers, 0, uintptr(w), uintptr(h), 0, 0); failed(hr) {
		return fmt.Errorf("ResizeBuffers %dx%d: 0x%08X", w, h, uint32(hr))
	}
	p.w, p.h = w, h
	return nil
}

// present uploads a BGRX frame of the swap chain's size (rows of stride
// bytes) and presents it on the next vsync.
func (p *dxgiPresenter) present(frame []byte, stride int) error {
	var tex uintptr
	if hr := comCall(p.swapChain, vtGetBuffer, 0, uintptr(unsafe.Pointer(&iidID3D11Texture2D)), uintptr(unsafe.Pointer(&tex))); failed(hr) {
		return fmt.Errorf("GetBuffer: 0x%08X", uint32(hr))
	}
	comCall(p.context, vtUpdateSubres, tex, 0, 0, uintptr(unsafe.Pointer(&frame[0])), uintptr(stride), 0)
	comRelease(tex) // ResizeBuffers needs every buffer reference gone
	if hr := comCall(p.swapChain, vtPresent, 1, 0); failed(hr) {
		return fmt.Errorf("Present: 0x%08X", uint32(hr))
	}
	return nil
}

func (p *dxgiPresenter) close() {
	comRelease(p.swapChain)
	comRelease(p.context)
	comRelease(p.device)
	p.swapChain, p.context, p.device = 0, 0, 0
}
