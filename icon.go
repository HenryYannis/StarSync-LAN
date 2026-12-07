package main

import (
	"encoding/binary"
	"math"
	"os"
)

// ensureIconFile generates a crisp 32x32 32-bit ARGB Windows .ico file
// (uncompressed DIB format for universal Win7/Win10/Win11 LoadImageW support).
func ensureIconFile(path string) error {
	const size = 32
	const xorSize = size * size * 4
	const andSize = size * 4 // 32 rows * 4 bytes (32 bits) per row
	const headerSize = 40
	const imageSize = headerSize + xorSize + andSize

	buf := make([]byte, 6+16+imageSize)

	// ICONDIR
	binary.LittleEndian.PutUint16(buf[0:2], 0) // reserved
	binary.LittleEndian.PutUint16(buf[2:4], 1) // type: 1 = ICO
	binary.LittleEndian.PutUint16(buf[4:6], 1) // count: 1 image

	// ICONDIRENTRY
	buf[6] = size
	buf[7] = size
	buf[8] = 0
	buf[9] = 0
	binary.LittleEndian.PutUint16(buf[10:12], 1)          // planes
	binary.LittleEndian.PutUint16(buf[12:14], 32)         // bitCount
	binary.LittleEndian.PutUint32(buf[14:18], imageSize)  // bytesInRes
	binary.LittleEndian.PutUint32(buf[18:22], 22)         // imageOffset

	// BITMAPINFOHEADER
	off := 22
	binary.LittleEndian.PutUint32(buf[off:off+4], headerSize)
	binary.LittleEndian.PutUint32(buf[off+4:off+8], uint32(size))
	binary.LittleEndian.PutUint32(buf[off+8:off+12], uint32(size*2)) // XOR + AND
	binary.LittleEndian.PutUint16(buf[off+12:off+14], 1)
	binary.LittleEndian.PutUint16(buf[off+14:off+16], 32)
	binary.LittleEndian.PutUint32(buf[off+16:off+20], 0) // BI_RGB
	binary.LittleEndian.PutUint32(buf[off+20:off+24], xorSize)

	// Draw a vibrant blue circle with a white 4-point star in BGRA (bottom-up)
	pixOff := off + headerSize
	cx, cy := 15.5, 15.5
	for row := 0; row < size; row++ {
		y := float64(size - 1 - row)
		for col := 0; col < size; col++ {
			x := float64(col)
			dx := x - cx
			dy := y - cy
			dist := math.Sqrt(dx*dx + dy*dy)

			idx := pixOff + (row*size+col)*4
			if dist > 15.0 {
				continue // transparent
			}

			// Anti-aliased circle edge
			alpha := 1.0
			if dist > 14.0 {
				alpha = 15.0 - dist
			}

			// Star shape: |dx|^0.65 + |dy|^0.65 < threshold
			starDist := math.Pow(math.Abs(dx), 0.65) + math.Pow(math.Abs(dy), 0.65)
			if starDist < 4.8 && dist < 11.5 {
				// White star
				buf[idx+0] = 255
				buf[idx+1] = 255
				buf[idx+2] = 255
				buf[idx+3] = uint8(255 * alpha)
			} else {
				// Blue background (#1E88E5 -> B:229, G:136, R:30)
				buf[idx+0] = 229
				buf[idx+1] = 136
				buf[idx+2] = 30
				buf[idx+3] = uint8(255 * alpha)
			}
		}
	}

	return os.WriteFile(path, buf, 0644)
}
