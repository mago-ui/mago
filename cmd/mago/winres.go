package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"sort"
)

// The Windows resources of a program — its icon and its manifest — go
// into the executable as a COFF object (.syso) that go build links when
// it lies in the package's folder: one .rsrc section with the resource
// tree, relocations that make its data offsets addresses, and the
// section's symbol.

// Resource types and the ids used.
const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtManifest  = 24
	langNeutral = 0
)

// windowsManifest makes the program DPI aware per monitor, UTF-8 in the
// ANSI functions, long-path aware, and gives it the common controls of
// version 6.
const windowsManifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="%s" version="%s" processorArchitecture="*"/>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
    </application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
      <activeCodePage xmlns="http://schemas.microsoft.com/SMI/2019/WindowsSettings">UTF-8</activeCodePage>
      <longPathAware xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">true</longPathAware>
    </windowsSettings>
  </application>
  <dependency>
    <dependentAssembly>
      <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0"
        processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
    </dependentAssembly>
  </dependency>
</assembly>
`

// manifestVersion turns a version into the manifest's four numbers.
func manifestVersion(v string) string {
	var n [4]int
	_, _ = fmt.Sscanf(v, "%d.%d.%d.%d", &n[0], &n[1], &n[2], &n[3])
	return fmt.Sprintf("%d.%d.%d.%d", n[0], n[1], n[2], n[3])
}

// iconImages are the images of a Windows icon: 256 as PNG, the smaller
// ones as 32-bit DIBs.
var iconSizes = []int{16, 24, 32, 48, 64, 256}

// dib encodes an icon image as a DIB: a BITMAPINFOHEADER of twice the
// height, BGRA rows bottom-up, then an AND mask of zeros.
func dib(img *image.NRGBA) []byte {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	var b bytes.Buffer
	hdr := []any{uint32(40), int32(w), int32(2 * h), uint16(1), uint16(32), uint32(0), uint32(0), int32(0), int32(0), uint32(0), uint32(0)}
	for _, v := range hdr {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	for y := h - 1; y >= 0; y-- {
		for x := range w {
			p := img.Pix[y*img.Stride+4*x:]
			b.Write([]byte{p[2], p[1], p[0], p[3]})
		}
	}
	maskRow := (w + 31) / 32 * 4
	b.Write(make([]byte, maskRow*h))
	return b.Bytes()
}

// resource is one leaf of the tree.
type resource struct {
	typ, id uint32
	data    []byte
}

// winResources makes the resources of an icon and a manifest.
func winResources(icon image.Image, name, version string) ([]resource, error) {
	var res []resource
	var group bytes.Buffer
	_ = binary.Write(&group, binary.LittleEndian, [3]uint16{0, 1, uint16(len(iconSizes))}) // GRPICONDIR
	for i, s := range iconSizes {
		img := scaled(icon, s)
		var data []byte
		if s >= 256 {
			var p bytes.Buffer
			if err := png.Encode(&p, img); err != nil {
				return nil, err
			}
			data = p.Bytes()
		} else {
			data = dib(img)
		}
		id := uint16(i + 1)
		res = append(res, resource{rtIcon, uint32(id), data})
		dim := byte(s)
		if s >= 256 {
			dim = 0
		}
		group.Write([]byte{dim, dim, 0, 0})                              // width, height, colors, reserved
		_ = binary.Write(&group, binary.LittleEndian, [2]uint16{1, 32})  // planes, bits
		_ = binary.Write(&group, binary.LittleEndian, uint32(len(data))) // size
		_ = binary.Write(&group, binary.LittleEndian, id)                // the RT_ICON id
	}
	res = append(res, resource{rtGroupIcon, 1, group.Bytes()})
	res = append(res, resource{rtManifest, 1, []byte(fmt.Sprintf(windowsManifest, name, manifestVersion(version)))})
	return res, nil
}

// The COFF machines of the architectures, and their relocation for an
// address relative to the image base.
var coffMachines = map[string]struct{ machine, reloc uint16 }{
	"amd64": {0x8664, 3}, // IMAGE_REL_AMD64_ADDR32NB
	"386":   {0x14c, 7},  // IMAGE_REL_I386_DIR32NB
	"arm64": {0xaa64, 2}, // IMAGE_REL_ARM64_ADDR32NB
}

// syso writes resources as a COFF object for arch.
func syso(res []resource, arch string) ([]byte, error) {
	m, ok := coffMachines[arch]
	if !ok {
		return nil, fmt.Errorf("no Windows resources for %s", arch)
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].typ != res[j].typ {
			return res[i].typ < res[j].typ
		}
		return res[i].id < res[j].id
	})
	// The tree: a directory of types, of ids per type, of one language
	// per id, then the data entries, then the data.
	var types []uint32
	byType := map[uint32][]resource{}
	for _, r := range res {
		if _, ok := byType[r.typ]; !ok {
			types = append(types, r.typ)
		}
		byType[r.typ] = append(byType[r.typ], r)
	}
	const dirSize, entrySize, dataEntrySize = 16, 8, 16
	size := dirSize + entrySize*len(types)
	for _, t := range types {
		size += dirSize + entrySize*len(byType[t])
	}
	langDirs := size
	size += len(res) * (dirSize + entrySize)
	dataEntries := size
	size += len(res) * dataEntrySize
	data := make([]byte, size)
	le := binary.LittleEndian
	dir := func(at, n int) { le.PutUint16(data[at+14:], uint16(n)) } // id entries
	entry := func(at int, id, off uint32, sub bool) {
		le.PutUint32(data[at:], id)
		if sub {
			off |= 1 << 31
		}
		le.PutUint32(data[at+4:], off)
	}
	var relocs []uint32 // offsets of the data entries' OffsetToData
	dir(0, len(types))
	idDir := dirSize + entrySize*len(types)
	leaf := 0
	for i, t := range types {
		entry(dirSize+entrySize*i, t, uint32(idDir), true)
		rs := byType[t]
		dir(idDir, len(rs))
		for j, r := range rs {
			lang := langDirs + leaf*(dirSize+entrySize)
			entry(idDir+dirSize+entrySize*j, r.id, uint32(lang), true)
			dir(lang, 1)
			de := dataEntries + leaf*dataEntrySize
			entry(lang+dirSize, langNeutral, uint32(de), false)
			for len(data)%8 != 0 {
				data = append(data, 0)
			}
			le.PutUint32(data[de:], uint32(len(data))) // OffsetToData: the relocation adds the section's address
			le.PutUint32(data[de+4:], uint32(len(r.data)))
			relocs = append(relocs, uint32(de))
			data = append(data, r.data...)
			leaf++
		}
		idDir += dirSize + entrySize*len(rs)
	}
	for len(data)%4 != 0 {
		data = append(data, 0)
	}

	const fileHeader, sectionHeader, relocSize = 20, 40, 10
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, le, v) }
	raw := fileHeader + sectionHeader
	relocAt := raw + len(data)
	symAt := relocAt + relocSize*len(relocs)
	w(m.machine)
	w(uint16(1))     // sections
	w(uint32(0))     // time stamp
	w(uint32(symAt)) // symbol table
	w(uint32(1))     // symbols
	w(uint16(0))     // optional header
	w(uint16(0))     // characteristics
	b.WriteString(".rsrc\x00\x00\x00")
	w(uint32(0))           // virtual size
	w(uint32(0))           // virtual address
	w(uint32(len(data)))   // raw size
	w(uint32(raw))         // raw data
	w(uint32(relocAt))     // relocations
	w(uint32(0))           // line numbers
	w(uint16(len(relocs))) // relocations
	w(uint16(0))           // line numbers
	w(uint32(0x40000040))  // initialized data, readable
	b.Write(data)
	for _, r := range relocs {
		w(r)
		w(uint32(0)) // the section's symbol
		w(m.reloc)
	}
	b.WriteString(".rsrc\x00\x00\x00")
	w(uint32(0)) // value
	w(int16(1))  // section
	w(uint16(0)) // type
	w(uint8(3))  // IMAGE_SYM_CLASS_STATIC
	w(uint8(0))  // aux symbols
	w(uint32(4)) // empty string table
	return b.Bytes(), nil
}
