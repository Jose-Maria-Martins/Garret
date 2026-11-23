// Command winres writes cmd/garret/rsrc_windows_amd64.syso, a COFF object with the
// Windows resources of garret.exe: the icon (from internal/tray/garret.ico plus
// assets/logo/garret-256.png) and the version block (publisher, product name).
//
// Run from the repo root after a logo or version change:
//
//	go run ./cmd/winres
//
// The Go linker links a .syso file in the main package on its own, and the file name
// suffix limits it to windows/amd64. The generated file is committed, so building
// garret does not need this program.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"sort"
	"unicode/utf16"
)

const (
	icoPath = "internal/tray/garret.ico"
	pngPath = "assets/logo/garret-256.png"
	outPath = "cmd/garret/rsrc_windows_amd64.syso"

	version      = "0.1.0.0"
	company      = "José Maria Martins"
	copyright    = "© 2026 José Maria Martins"
	langCodepage = "040904B0"
)

const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	langUS      = 0x0409
)

func main() {
	ico, err := os.ReadFile(icoPath)
	if err != nil {
		fatal(err)
	}
	png, err := os.ReadFile(pngPath)
	if err != nil {
		fatal(err)
	}
	obj, err := build(ico, png)
	if err != nil {
		fatal(err)
	}
	if err := os.WriteFile(outPath, obj, 0o644); err != nil {
		fatal(err)
	}
	fmt.Println("wrote", outPath)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "winres:", err)
	os.Exit(1)
}

// resource is one leaf of the resource tree: type, name (an id) and its data.
type resource struct {
	typ, id uint16
	data    []byte
}

// build returns the COFF object for the icon frames of ico plus one 256 px PNG frame.
func build(ico, png []byte) ([]byte, error) {
	icons, group, err := iconResources(ico, png)
	if err != nil {
		return nil, err
	}
	res := append([]resource{}, icons...)
	res = append(res, resource{rtGroupIcon, 1, group}, resource{rtVersion, 1, versionInfo()})
	return coff(res), nil
}

type frame struct {
	w, h, colors byte
	planes, bpp  uint16
	data         []byte
}

// iconResources splits the .ico into RT_ICON data and builds the RT_GROUP_ICON that lists them.
func iconResources(ico, png []byte) ([]resource, []byte, error) {
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[2:]) != 1 {
		return nil, nil, fmt.Errorf("%s is not an .ico", icoPath)
	}
	n := int(binary.LittleEndian.Uint16(ico[4:]))
	var frames []frame
	for i := 0; i < n; i++ {
		e := ico[6+16*i:]
		if len(e) < 16 {
			return nil, nil, fmt.Errorf("%s is truncated", icoPath)
		}
		size := binary.LittleEndian.Uint32(e[8:])
		off := binary.LittleEndian.Uint32(e[12:])
		if uint64(off)+uint64(size) > uint64(len(ico)) {
			return nil, nil, fmt.Errorf("%s: frame %d is out of range", icoPath, i)
		}
		frames = append(frames, frame{e[0], e[1], e[2], binary.LittleEndian.Uint16(e[4:]),
			binary.LittleEndian.Uint16(e[6:]), ico[off : off+size]})
	}
	if len(png) < 24 || !bytes.HasPrefix(png, []byte("\x89PNG\r\n\x1a\n")) ||
		binary.BigEndian.Uint32(png[16:]) != 256 || binary.BigEndian.Uint32(png[20:]) != 256 {
		return nil, nil, fmt.Errorf("%s is not a 256x256 PNG", pngPath)
	}
	// Width and height 0 mean 256. Vista and later read the PNG data as it is.
	frames = append(frames, frame{0, 0, 0, 1, 32, png})

	var icons []resource
	group := new(bytes.Buffer)
	binary.Write(group, binary.LittleEndian, [3]uint16{0, 1, uint16(len(frames))})
	for i, f := range frames {
		id := uint16(i + 1)
		icons = append(icons, resource{rtIcon, id, f.data})
		group.Write([]byte{f.w, f.h, f.colors, 0})
		binary.Write(group, binary.LittleEndian, [2]uint16{f.planes, f.bpp})
		binary.Write(group, binary.LittleEndian, uint32(len(f.data)))
		binary.Write(group, binary.LittleEndian, id)
	}
	return icons, group.Bytes(), nil
}

// versionInfo builds a VS_VERSIONINFO block.
func versionInfo() []byte {
	var v [4]uint16 // 0.1.0.0
	fmt.Sscanf(version, "%d.%d.%d.%d", &v[0], &v[1], &v[2], &v[3])
	ms := uint32(v[0])<<16 | uint32(v[1])
	ls := uint32(v[2])<<16 | uint32(v[3])
	fixed := new(bytes.Buffer)
	binary.Write(fixed, binary.LittleEndian, []uint32{
		0xFEEF04BD, 0x00010000, // signature, structure version
		ms, ls, ms, ls, // file and product version
		0x3F, 0, // flags mask, flags
		0x00040004, // VOS_NT_WINDOWS32
		1, 0, 0, 0, // VFT_APP, no subtype, no date
	})

	strs := [][2]string{
		{"CompanyName", company},
		{"FileDescription", "Garret"},
		{"FileVersion", version},
		{"InternalName", "garret"},
		{"LegalCopyright", copyright},
		{"OriginalFilename", "garret.exe"},
		{"ProductName", "Garret"},
		{"ProductVersion", version},
	}
	var kids [][]byte
	for _, s := range strs {
		val := utf16Z(s[1])
		kids = append(kids, node(s[0], 1, uint16(len(val)/2), val, nil))
	}
	table := node(langCodepage, 1, 0, nil, kids)
	sfi := node("StringFileInfo", 1, 0, nil, [][]byte{table})
	tr := node("Translation", 0, 4, []byte{0x09, 0x04, 0xB0, 0x04}, nil)
	vfi := node("VarFileInfo", 1, 0, nil, [][]byte{tr})
	return node("VS_VERSION_INFO", 0, uint16(fixed.Len()), fixed.Bytes(), [][]byte{sfi, vfi})
}

// node is one VS_VERSIONINFO, StringFileInfo, StringTable, String or Var structure.
// valLen is wValueLength: bytes for binary values, UTF-16 units for text.
func node(key string, typ, valLen uint16, val []byte, kids [][]byte) []byte {
	b := make([]byte, 6)
	b = append(b, utf16Z(key)...)
	b = pad4(b)
	b = append(b, val...)
	for _, k := range kids {
		b = append(pad4(b), k...)
	}
	binary.LittleEndian.PutUint16(b[0:], uint16(len(b)))
	binary.LittleEndian.PutUint16(b[2:], valLen)
	binary.LittleEndian.PutUint16(b[4:], typ)
	return b
}

func utf16Z(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s + "\x00")) {
		b = append(b, byte(u), byte(u>>8))
	}
	return b
}

func pad4(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// coff lays the resources out as a resource directory (type, id, language), data
// entries and data, and wraps it in a COFF object for AMD64 with one .rsrc section and
// one ADDR32NB relocation per data entry.
func coff(res []resource) []byte {
	// Types ascending, ids ascending inside a type.
	sort.Slice(res, func(i, j int) bool {
		if res[i].typ != res[j].typ {
			return res[i].typ < res[j].typ
		}
		return res[i].id < res[j].id
	})
	var types []uint16
	count := map[uint16]int{}
	for _, r := range res {
		if count[r.typ] == 0 {
			types = append(types, r.typ)
		}
		count[r.typ]++
	}

	// Offsets: root, one id directory per type, one language directory per resource,
	// then the data entries, then the data.
	off := 16 + 8*len(types)
	typeDir := map[uint16]int{}
	for _, t := range types {
		typeDir[t] = off
		off += 16 + 8*count[t]
	}
	langDir := make([]int, len(res))
	for i := range res {
		langDir[i] = off
		off += 16 + 8
	}
	entryOff := off // data entries, 16 bytes each
	off += 16 * len(res)
	dataOff := make([]int, len(res))
	for i, r := range res {
		off = (off + 3) &^ 3
		dataOff[i] = off
		off += len(r.data)
	}
	size := (off + 3) &^ 3

	sec := make([]byte, size)
	le := binary.LittleEndian
	dir := func(at, n int) { le.PutUint16(sec[at+14:], uint16(n)) } // id entries; no named entries
	ent := func(at int, id uint16, target int, isDir bool) {
		le.PutUint32(sec[at:], uint32(id))
		v := uint32(target)
		if isDir {
			v |= 0x80000000
		}
		le.PutUint32(sec[at+4:], v)
	}
	dir(0, len(types))
	for i, t := range types {
		ent(16+8*i, t, typeDir[t], true)
		dir(typeDir[t], count[t])
	}
	seen := map[uint16]int{}
	var relocs []int
	for i, r := range res {
		ent(typeDir[r.typ]+16+8*seen[r.typ], r.id, langDir[i], true)
		seen[r.typ]++
		dir(langDir[i], 1)
		e := entryOff + 16*i
		ent(langDir[i]+16, langUS, e, false)
		le.PutUint32(sec[e:], uint32(dataOff[i])) // section offset; the relocation adds the section RVA
		le.PutUint32(sec[e+4:], uint32(len(r.data)))
		relocs = append(relocs, e)
		copy(sec[dataOff[i]:], r.data)
	}

	const headers = 20 + 40
	relOff := headers + size
	symOff := relOff + 10*len(relocs)
	out := new(bytes.Buffer)
	w := func(v any) { binary.Write(out, le, v) }
	w(uint16(0x8664))
	w(uint16(1))
	w(uint32(0))
	w(uint32(symOff))
	w(uint32(2)) // section symbol plus its aux record
	w(uint16(0))
	w(uint16(0))
	out.WriteString(".rsrc\x00\x00\x00")
	w(uint32(0))
	w(uint32(0))
	w(uint32(size))
	w(uint32(headers))
	w(uint32(relOff))
	w(uint32(0))
	w(uint16(len(relocs)))
	w(uint16(0))
	w(uint32(0x40300040)) // initialised data, 4 byte aligned, readable
	out.Write(sec)
	for _, r := range relocs {
		w(uint32(r))
		w(uint32(0)) // symbol 0, the .rsrc section
		w(uint16(3)) // IMAGE_REL_AMD64_ADDR32NB
	}
	out.WriteString(".rsrc\x00\x00\x00")
	w(uint32(0))
	w(int16(1))
	w(uint16(0))
	w(uint8(3)) // static
	w(uint8(1)) // one aux record
	w(uint32(size))
	w(uint16(len(relocs)))
	w(uint16(0))
	w(uint32(0)) // checksum
	w(uint16(1)) // section number
	w(uint8(0))
	w([3]uint8{})
	w(uint32(4)) // empty string table
	return out.Bytes()
}
