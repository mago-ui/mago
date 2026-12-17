package wayland

// The Wayland wire protocol, written from scratch: no libwayland-client, no
// cgo. Messages are 32-bit words over a Unix socket; file descriptors travel
// as SCM_RIGHTS ancillary data.

import (
	"encoding/binary"
	"fmt"
	"image"
	"net"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// debugWire logs every message (MAGO_WAYLAND_DEBUG=1).
var debugWire = os.Getenv("MAGO_WAYLAND_DEBUG") != ""

type message struct {
	obj  uint32
	op   uint16
	data []byte
}

// reader decodes event arguments.
type reader struct{ b []byte }

func (r *reader) uint() uint32 {
	if len(r.b) < 4 {
		return 0
	}
	v := binary.LittleEndian.Uint32(r.b)
	r.b = r.b[4:]
	return v
}

func (r *reader) int() int32 { return int32(r.uint()) }

// fixed reads a 24.8 fixed-point number.
func (r *reader) fixed() float64 { return float64(r.int()) / 256 }

func (r *reader) string() string {
	n := int(r.uint())
	if n == 0 || n > len(r.b) {
		return ""
	}
	s := string(r.b[:n-1]) // drop NUL
	r.b = r.b[min((n+3)&^3, len(r.b)):]
	return s
}

func (r *reader) array() []byte {
	n := int(r.uint())
	if n > len(r.b) {
		return nil
	}
	a := r.b[:n]
	r.b = r.b[min((n+3)&^3, len(r.b)):]
	return a
}

// fd is an argument sent as ancillary data, not inline.
type fd int

type handler func(op uint16, r *reader)

// conn is a connection to the compositor. Everything but readLoop runs on
// the driver's loop goroutine.
type conn struct {
	sock     *net.UnixConn
	nextID   uint32
	handlers map[uint32]handler
	versions map[uint32]uint32
	fds      chan int // received file descriptors, in order
}

func dial() (*conn, error) {
	name := os.Getenv("WAYLAND_DISPLAY")
	if name == "" {
		name = "wayland-0"
	}
	if !filepath.IsAbs(name) {
		dir := os.Getenv("XDG_RUNTIME_DIR")
		if dir == "" {
			return nil, fmt.Errorf("wayland: XDG_RUNTIME_DIR is not set")
		}
		name = filepath.Join(dir, name)
	}
	sock, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: name, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("wayland: connect: %w", err)
	}
	return &conn{sock: sock, nextID: 1, handlers: map[uint32]handler{}, versions: map[uint32]uint32{}, fds: make(chan int, 32)}, nil
}

// takeFD returns the next file descriptor the compositor sent, or -1.
// readLoop queues a chunk's descriptors before its messages, so the one
// belonging to the event being dispatched is already there.
func (c *conn) takeFD() int {
	select {
	case f := <-c.fds:
		return f
	default:
		return -1
	}
}

// newObject allocates a client object id.
func (c *conn) newObject(version uint32, h handler) uint32 {
	c.nextID++
	c.listen(c.nextID, version, h)
	return c.nextID
}

// listen registers a handler for an object, also one the compositor made.
func (c *conn) listen(id, version uint32, h handler) {
	if h != nil {
		c.handlers[id] = h
	}
	c.versions[id] = version
}

func (c *conn) send(obj uint32, op uint16, args ...any) error {
	var body []byte
	var fds []int
	for _, a := range args {
		switch v := a.(type) {
		case uint32:
			body = binary.LittleEndian.AppendUint32(body, v)
		case int32:
			body = binary.LittleEndian.AppendUint32(body, uint32(v))
		case int:
			body = binary.LittleEndian.AppendUint32(body, uint32(int32(v)))
		case string:
			body = binary.LittleEndian.AppendUint32(body, uint32(len(v)+1))
			body = append(body, v...)
			body = append(body, 0)
			for len(body)%4 != 0 {
				body = append(body, 0)
			}
		case fd:
			fds = append(fds, int(v))
		case nil: // a null string
			body = binary.LittleEndian.AppendUint32(body, 0)
		default:
			return fmt.Errorf("wayland: unsupported argument type %T", a)
		}
	}
	if debugWire {
		fmt.Fprintf(os.Stderr, "wl -> %d op %d %v\n", obj, op, args)
	}
	msg := binary.LittleEndian.AppendUint32(nil, obj)
	msg = binary.LittleEndian.AppendUint32(msg, uint32(8+len(body))<<16|uint32(op))
	msg = append(msg, body...)
	var oob []byte
	if len(fds) > 0 {
		oob = unix.UnixRights(fds...)
	}
	_, _, err := c.sock.WriteMsgUnix(msg, oob, nil)
	return err
}

func (c *conn) dispatch(m message) {
	if debugWire {
		fmt.Fprintf(os.Stderr, "wl <- %d op %d (%d bytes)\n", m.obj, m.op, len(m.data))
	}
	if h := c.handlers[m.obj]; h != nil {
		h(m.op, &reader{m.data})
	}
}

// readLoop parses incoming messages until the connection fails.
func (c *conn) readLoop(out chan<- message, errs chan<- error) {
	buf := make([]byte, 0, 64<<10)
	tmp := make([]byte, 32<<10)
	oob := make([]byte, unix.CmsgSpace(28*4))
	for {
		n, oobn, _, _, err := c.sock.ReadMsgUnix(tmp, oob)
		if err != nil {
			errs <- fmt.Errorf("wayland: read: %w", err)
			return
		}
		if oobn > 0 {
			if cmsgs, err := unix.ParseSocketControlMessage(oob[:oobn]); err == nil {
				for _, m := range cmsgs {
					if fds, err := unix.ParseUnixRights(&m); err == nil {
						for _, f := range fds {
							select {
							case c.fds <- f:
							default:
								_ = unix.Close(f)
							}
						}
					}
				}
			}
		}
		buf = append(buf, tmp[:n]...)
		for len(buf) >= 8 {
			size := int(binary.LittleEndian.Uint32(buf[4:]) >> 16)
			if size < 8 || len(buf) < size {
				break
			}
			out <- message{
				obj:  binary.LittleEndian.Uint32(buf),
				op:   uint16(binary.LittleEndian.Uint32(buf[4:])),
				data: append([]byte(nil), buf[8:size]...),
			}
			buf = buf[size:]
		}
		buf = append(buf[:0:0], buf...) // compact
	}
}

// Shared-memory buffers.

const shmFormatXRGB8888 = 1

type shmBuffer struct {
	id    uint32
	busy  bool              // held by the compositor until wl_buffer.release
	stale []image.Rectangle // regions changed since this buffer was last filled
}

// pool is one memfd with a swap chain of buffers of the same size, made
// for one configuration of the window.
type pool struct {
	id           uint32
	fd           int
	mem          []byte
	w, h, stride int
	bufs         []shmBuffer
	last         int // buffer holding the newest frame, -1 if none
	cfg          surfaceConfig
}

// surfaceConfig is what a buffer is attached with.
type surfaceConfig struct {
	logicalW, logicalH int
	intScale           int
	fractional         bool // set_buffer_scale(1) and a viewport
}

func (c *conn) newPool(shm uint32, w, h, n int, cfg surfaceConfig, release func(i int)) (*pool, error) {
	stride := w * 4
	size := stride * h * n
	f, err := unix.MemfdCreate("mago-shm", unix.MFD_CLOEXEC)
	if err != nil {
		return nil, err
	}
	if err := unix.Ftruncate(f, int64(size)); err != nil {
		_ = unix.Close(f)
		return nil, err
	}
	mem, err := unix.Mmap(f, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		_ = unix.Close(f)
		return nil, err
	}
	p := &pool{fd: f, mem: mem, w: w, h: h, stride: stride, bufs: make([]shmBuffer, n), last: -1, cfg: cfg}
	p.id = c.newObject(1, nil)
	if err := c.send(shm, 0, p.id, fd(f), size); err != nil { // wl_shm.create_pool
		p.unmap()
		return nil, err
	}
	for i := range p.bufs {
		b := &p.bufs[i]
		b.stale = []image.Rectangle{image.Rect(0, 0, w, h)}
		b.id = c.newObject(1, func(op uint16, _ *reader) {
			if op == 0 { // wl_buffer.release
				release(i)
			}
		})
		// wl_shm_pool.create_buffer(id, offset, width, height, stride, format)
		if err := c.send(p.id, 0, b.id, i*stride*h, w, h, stride, uint32(shmFormatXRGB8888)); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// buffer returns the memory of buffer i.
func (p *pool) buffer(i int) []byte {
	n := p.stride * p.h
	return p.mem[i*n : (i+1)*n]
}

// destroy destroys the buffers and the pool. The compositor keeps buffers
// it still shows until it is done with them.
func (c *conn) destroyPool(p *pool) {
	for _, b := range p.bufs {
		_ = c.send(b.id, 0) // wl_buffer.destroy
		delete(c.handlers, b.id)
	}
	_ = c.send(p.id, 1) // wl_shm_pool.destroy
	p.unmap()
}

func (p *pool) unmap() {
	_ = unix.Munmap(p.mem)
	_ = unix.Close(p.fd)
}
