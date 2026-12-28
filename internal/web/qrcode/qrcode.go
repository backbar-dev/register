// Package qrcode encodes short asset URLs as printable QR symbols.
package qrcode

import (
	"errors"
	"image"
	"image/color"
)

// Use QR version 6-L in byte mode. Two Reed–Solomon blocks contain 68 data
// and 18 correction codewords each. The 41-module symbol takes 134 bytes.
const (
	side            = 41
	blockData       = 68
	blockCorrection = 18
	capacity        = 2*blockData - 2
)

func Image(text string) (image.Image, error) {
	if len(text) > capacity {
		return nil, errors.New("asset label URL is longer than 134 bytes")
	}

	var data [2 * blockData]byte
	position := 0
	put := func(value, width int) {
		for i := width - 1; i >= 0; i-- {
			data[position/8] |= byte(value>>i&1) << (7 - position%8)
			position++
		}
	}
	put(4, 4) // byte mode
	put(len(text), 8)
	for i := range len(text) {
		put(int(text[i]), 8)
	}
	put(0, 4) // terminator leaves this byte-mode stream byte-aligned
	for i := position / 8; i < len(data); i++ {
		if (i-position/8)%2 == 0 {
			data[i] = 0xEC
		} else {
			data[i] = 0x11
		}
	}
	first, second := data[:blockData], data[blockData:]
	correctionA, correctionB := remainder(first), remainder(second)
	stream := make([]byte, 0, len(data)+2*blockCorrection)
	for i := range first {
		stream = append(stream, first[i], second[i])
	}
	for i := range correctionA {
		stream = append(stream, correctionA[i], correctionB[i])
	}

	var symbol matrix
	symbol.patterns()
	symbol.fill(stream)

	// The required white quiet zone is four modules on all sides.
	const quiet, scale = 4, 5
	extent := (side + 2*quiet) * scale
	out := image.NewPaletted(image.Rect(0, 0, extent, extent), color.Palette{color.White, color.Black})
	for y := range side {
		for x := range side {
			if symbol.dark[y][x] {
				for dy := range scale {
					for dx := range scale {
						out.SetColorIndex((x+quiet)*scale+dx, (y+quiet)*scale+dy, 1)
					}
				}
			}
		}
	}
	return out, nil
}

type matrix struct {
	dark, reserved [side][side]bool
}

func (m *matrix) set(x, y int, dark bool) {
	if x >= 0 && x < side && y >= 0 && y < side {
		m.dark[y][x], m.reserved[y][x] = dark, true
	}
}

func (m *matrix) patterns() {
	for i := range side {
		m.set(i, 6, i%2 == 0)
		m.set(6, i, i%2 == 0)
	}
	for _, centre := range [][2]int{{3, 3}, {side - 4, 3}, {3, side - 4}} {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				distance := max(abs(dx), abs(dy))
				m.set(centre[0]+dx, centre[1]+dy, distance != 2 && distance != 4)
			}
		}
	}
	// Version 6 has one alignment pattern away from the three finders.
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			m.set(34+dx, 34+dy, max(abs(dx), abs(dy)) != 1)
		}
	}

	const format = 0x77C4 // level L, mask 0, with BCH bits and fixed XOR
	bit := func(i int) bool { return format>>i&1 != 0 }
	for i := 0; i <= 5; i++ {
		m.set(8, i, bit(i))
	}
	m.set(8, 7, bit(6))
	m.set(8, 8, bit(7))
	m.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		m.set(14-i, 8, bit(i))
	}
	for i := 0; i < 8; i++ {
		m.set(side-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		m.set(8, side-15+i, bit(i))
	}
	m.set(8, side-8, true)
}

func (m *matrix) fill(codewords []byte) {
	i := 0
	for right := side - 1; right >= 1; right -= 2 {
		if right == 6 {
			right--
		}
		for step := range side {
			y := step
			if (right+1)&2 == 0 {
				y = side - 1 - step
			}
			for x := right; x >= right-1; x-- {
				if m.reserved[y][x] {
					continue
				}
				dark := i < 8*len(codewords) && codewords[i/8]>>(7-i%8)&1 != 0
				m.dark[y][x] = dark != ((x+y)%2 == 0)
				i++
			}
		}
	}
}

func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

// QR applies Reed–Solomon over GF(256), with reduction polynomial 0x11D.
func multiply(a, b byte) byte {
	var result byte
	for range 8 {
		if b&1 != 0 {
			result ^= a
		}
		carry := a&0x80 != 0
		a <<= 1
		if carry {
			a ^= 0x1D
		}
		b >>= 1
	}
	return result
}

func remainder(block []byte) [blockCorrection]byte {
	var generator [blockCorrection]byte
	generator[len(generator)-1] = 1
	root := byte(1)
	for range len(generator) {
		for j := range generator {
			generator[j] = multiply(generator[j], root)
			if j+1 < len(generator) {
				generator[j] ^= generator[j+1]
			}
		}
		root = multiply(root, 2)
	}
	var result [blockCorrection]byte
	for _, codeword := range block {
		factor := codeword ^ result[0]
		copy(result[:], result[1:])
		result[len(result)-1] = 0
		for i, c := range generator {
			result[i] ^= multiply(c, factor)
		}
	}
	return result
}
