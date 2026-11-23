package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
	"unicode/utf16"
)

var le = binary.LittleEndian

func generate(t *testing.T) []byte {
	t.Helper()
	ico, err := os.ReadFile("../../" + icoPath)
	if err != nil {
		t.Fatal(err)
	}
	png, err := os.ReadFile("../../" + pngPath)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := build(ico, png)
	if err != nil {
		t.Fatal(err)
	}
	return obj
}

// The committed .syso is what the linker uses, so it has to match the generator and
// the logo files. Building is a few milliseconds, so the check runs on every go test.
func TestCommittedSysoIsUpToDate(t *testing.T) {
	want := generate(t)
	got, err := os.ReadFile("../garret/rsrc_windows_amd64.syso")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("cmd/garret/rsrc_windows_amd64.syso is out of date: run go run ./cmd/winres")
	}
}

func TestObjectLayout(t *testing.T) {
	obj := generate(t)
	if le.Uint16(obj[0:]) != 0x8664 || le.Uint16(obj[2:]) != 1 {
		t.Fatal("not an AMD64 object with one section")
	}
	symOff := int(le.Uint32(obj[8:]))
	if le.Uint32(obj[12:]) != 2 || le.Uint16(obj[16:]) != 0 {
		t.Fatal("expected a section symbol and its aux record, no optional header")
	}
	sh := obj[20:60]
	if string(bytes.TrimRight(sh[:8], "\x00")) != ".rsrc" {
		t.Fatalf("section name %q", sh[:8])
	}
	size, rawOff := int(le.Uint32(sh[16:])), int(le.Uint32(sh[20:]))
	relOff, nrel := int(le.Uint32(sh[24:])), int(le.Uint16(sh[32:]))
	sec := obj[rawOff : rawOff+size]
	if relOff != rawOff+size || symOff != relOff+10*nrel {
		t.Fatal("relocations and symbols are not where the headers say")
	}
	if string(obj[symOff:symOff+5]) != ".rsrc" || le.Uint32(obj[len(obj)-4:]) != 4 {
		t.Fatal("bad symbol table or string table")
	}

	// Walk type -> id -> language, collecting the data entry offsets.
	type leaf struct {
		typ, id, lang uint16
		data          []byte
		entry         int
	}
	var leaves []leaf
	entries := func(at int) (ids []uint16, targets []uint32) {
		if le.Uint16(sec[at+12:]) != 0 {
			t.Fatal("named resource entries are not expected")
		}
		n := int(le.Uint16(sec[at+14:]))
		for i := 0; i < n; i++ {
			ids = append(ids, uint16(le.Uint32(sec[at+16+8*i:])))
			targets = append(targets, le.Uint32(sec[at+20+8*i:]))
		}
		return
	}
	sub := func(v uint32) int {
		if v&0x80000000 == 0 {
			t.Fatal("expected a subdirectory")
		}
		return int(v &^ 0x80000000)
	}
	tids, ttargets := entries(0)
	for i, typ := range tids {
		nids, ntargets := entries(sub(ttargets[i]))
		for j, id := range nids {
			lids, ltargets := entries(sub(ntargets[j]))
			for k, lang := range lids {
				e := int(ltargets[k])
				rva, n := int(le.Uint32(sec[e:])), int(le.Uint32(sec[e+4:]))
				leaves = append(leaves, leaf{typ, id, lang, sec[rva : rva+n], e})
			}
		}
	}

	// One ADDR32NB relocation per data entry, against symbol 0.
	if nrel != len(leaves) {
		t.Fatalf("%d relocations for %d data entries", nrel, len(leaves))
	}
	reloc := map[int]bool{}
	for i := 0; i < nrel; i++ {
		r := obj[relOff+10*i:]
		if le.Uint32(r[4:]) != 0 || le.Uint16(r[8:]) != 3 {
			t.Fatal("relocation is not ADDR32NB against the section symbol")
		}
		reloc[int(le.Uint32(r))] = true
	}

	var icons, groups, versions [][]byte
	var iconIDs []uint16
	for _, l := range leaves {
		if l.lang != 0x0409 {
			t.Errorf("resource %d/%d has language %#x", l.typ, l.id, l.lang)
		}
		if !reloc[l.entry] {
			t.Errorf("resource %d/%d has no relocation", l.typ, l.id)
		}
		switch l.typ {
		case rtIcon:
			icons = append(icons, l.data)
			iconIDs = append(iconIDs, l.id)
		case rtGroupIcon:
			groups = append(groups, l.data)
			if l.id != 1 {
				t.Errorf("icon group id %d, want 1", l.id)
			}
		case rtVersion:
			versions = append(versions, l.data)
		default:
			t.Errorf("unexpected resource type %d", l.typ)
		}
	}
	if len(groups) != 1 || len(versions) != 1 {
		t.Fatalf("%d icon groups, %d version blocks", len(groups), len(versions))
	}

	// The group lists every icon: the 8 tray frames plus the 256 px PNG.
	g := groups[0]
	n := int(le.Uint16(g[4:]))
	if le.Uint16(g[2:]) != 1 || n != 9 || n != len(icons) {
		t.Fatalf("icon group has %d entries for %d icons", n, len(icons))
	}
	sizes := map[byte]bool{}
	for i := 0; i < n; i++ {
		e := g[6+14*i:]
		id := le.Uint16(e[12:])
		var data []byte
		for j, iid := range iconIDs {
			if iid == id {
				data = icons[j]
			}
		}
		if data == nil || int(le.Uint32(e[8:])) != len(data) {
			t.Fatalf("group entry %d does not match an icon", i)
		}
		sizes[e[0]] = true
		if e[0] == 0 && !bytes.HasPrefix(data, []byte("\x89PNG")) {
			t.Error("the 256 px frame is not PNG data")
		}
	}
	for _, s := range []byte{16, 20, 24, 28, 32, 36, 40, 48, 0} {
		if !sizes[s] {
			t.Errorf("no icon of size %d", s)
		}
	}

	// Version block.
	fixed, strs := parseVersion(t, versions[0])
	if le.Uint32(fixed[0:]) != 0xFEEF04BD || le.Uint32(fixed[8:]) != 1 || le.Uint32(fixed[12:]) != 0 ||
		le.Uint32(fixed[16:]) != 1 || le.Uint32(fixed[20:]) != 0 {
		t.Errorf("fixed file info %x does not say version 0.1.0.0", fixed)
	}
	want := map[string]string{
		"CompanyName":      "José Maria Martins",
		"FileDescription":  "Garret",
		"FileVersion":      "0.1.0.0",
		"InternalName":     "garret",
		"LegalCopyright":   "© 2026 José Maria Martins",
		"OriginalFilename": "garret.exe",
		"ProductName":      "Garret",
		"ProductVersion":   "0.1.0.0",
	}
	for k, v := range want {
		if strs[k] != v {
			t.Errorf("%s = %q, want %q", k, strs[k], v)
		}
	}
	if len(strs) != len(want) {
		t.Errorf("%d strings, want %d", len(strs), len(want))
	}
}

// parseVersion reads the VS_VERSIONINFO tree: the fixed info, and the strings of the
// 040904B0 table. It checks the length fields and the Translation entry on the way.
func parseVersion(t *testing.T, b []byte) (fixed []byte, strs map[string]string) {
	t.Helper()
	strs = map[string]string{}
	key := func(b []byte) (string, int) {
		var u []uint16
		i := 6
		for ; le.Uint16(b[i:]) != 0; i += 2 {
			u = append(u, le.Uint16(b[i:]))
		}
		return string(utf16.Decode(u)), (i + 2 + 3) &^ 3
	}
	if int(le.Uint16(b)) != len(b) {
		t.Fatalf("VS_VERSIONINFO length %d, data %d", le.Uint16(b), len(b))
	}
	k, off := key(b)
	if k != "VS_VERSION_INFO" || le.Uint16(b[2:]) != 52 {
		t.Fatalf("root %q", k)
	}
	fixed = b[off : off+52]
	off = (off + 52 + 3) &^ 3
	translation := false
	for off < len(b) {
		c := b[off:]
		cl := int(le.Uint16(c))
		ck, co := key(c)
		switch ck {
		case "StringFileInfo":
			tb := c[co:]
			tk, to := key(tb)
			if tk != "040904B0" {
				t.Fatalf("string table %q", tk)
			}
			for so := to; so < int(le.Uint16(tb)); {
				s := tb[so:]
				sk, sv := key(s)
				vl := int(le.Uint16(s[2:]))
				raw := s[sv : sv+2*vl]
				if le.Uint16(raw[len(raw)-2:]) != 0 {
					t.Errorf("%s is not zero terminated", sk)
				}
				u := make([]uint16, vl-1)
				for i := range u {
					u[i] = le.Uint16(raw[2*i:])
				}
				strs[sk] = string(utf16.Decode(u))
				so = (so + int(le.Uint16(s)) + 3) &^ 3
			}
		case "VarFileInfo":
			v := c[co:]
			vk, vo := key(v)
			translation = vk == "Translation" && le.Uint16(v[2:]) == 4 &&
				le.Uint16(v[vo:]) == 0x0409 && le.Uint16(v[vo+2:]) == 0x04B0
		default:
			t.Fatalf("unexpected child %q", ck)
		}
		off = (off + cl + 3) &^ 3
	}
	if !translation {
		t.Error("no 0409 04B0 Translation entry")
	}
	return fixed, strs
}
