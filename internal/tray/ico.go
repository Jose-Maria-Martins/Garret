package tray

import (
	"encoding/binary"
	"errors"
)

// iconImage is one picture inside an .ico file.
type iconImage struct {
	Size int    // width in pixels (the pictures are square)
	Data []byte // the picture as stored in the file, ready for CreateIconFromResourceEx
}

// parseICO reads the directory of an .ico file.
func parseICO(b []byte) ([]iconImage, error) {
	if len(b) < 6 || binary.LittleEndian.Uint16(b[0:2]) != 0 || binary.LittleEndian.Uint16(b[2:4]) != 1 {
		return nil, errors.New("not an .ico file")
	}
	n := int(binary.LittleEndian.Uint16(b[4:6]))
	if n == 0 || len(b) < 6+16*n {
		return nil, errors.New("bad .ico directory")
	}
	var out []iconImage
	for i := 0; i < n; i++ {
		e := b[6+16*i : 6+16*(i+1)]
		size := int(binary.LittleEndian.Uint32(e[8:12]))
		off := int(binary.LittleEndian.Uint32(e[12:16]))
		if size <= 0 || off < 0 || off > len(b) || size > len(b)-off {
			return nil, errors.New("bad .ico entry")
		}
		w := int(e[0])
		if w == 0 {
			w = 256
		}
		out = append(out, iconImage{Size: w, Data: b[off : off+size]})
	}
	return out, nil
}

// pickIcon returns the picture closest to want pixels: the exact size if there is
// one, else the next larger, else the largest.
func pickIcon(imgs []iconImage, want int) (iconImage, bool) {
	var best iconImage
	found := false
	for _, im := range imgs {
		switch {
		case !found:
		case better(im.Size, best.Size, want):
		default:
			continue
		}
		best, found = im, true
	}
	return best, found
}

// better reports whether size a is a better fit for want than size b.
func better(a, b, want int) bool {
	switch {
	case b == want:
		return false
	case a == want:
		return true
	case a > want && b > want:
		return a < b
	case a > want:
		return true
	case b > want:
		return false
	}
	return a > b // both smaller: the larger one
}
