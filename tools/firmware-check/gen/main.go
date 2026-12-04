// Command gen writes PXC2 test files and their expected pixels for the firmware decoder check.
//
// For every case it writes NAME.pxc2 and NAME.raw. The raw file holds what the firmware writes to
// its local cache: two u16 dimensions, then the packed rows.
package main

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"

	"github.com/benweidig/tilepress/internal/pxc"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: gen OUTDIR")
		os.Exit(2)
	}
	out := os.Args[1]
	if err := os.MkdirAll(out, 0o755); err != nil {
		fail(err)
	}
	rng := rand.New(rand.NewPCG(7, 11))
	pattern := func(w, h int, level func(x, y int) uint8) pxc.Pixels {
		p := pxc.Pixels{Width: w, Height: h, Levels: make([]uint8, w*h)}
		for y := range h {
			for x := range w {
				p.Levels[y*w+x] = level(x, y)
			}
		}
		return p
	}
	cases := []struct {
		name   string
		pixels pxc.Pixels
		codec  pxc.Codec
	}{
		{"noise-deflate", pattern(456, 720, func(int, int) uint8 { return uint8(rng.IntN(4)) }), pxc.Deflate},
		{"diagonal-deflate", pattern(400, 300, func(x, y int) uint8 { return uint8((x + y) % 4) }), pxc.Deflate},
		{"gradient-smallest", pattern(456, 720, func(x, y int) uint8 { return uint8(x * 4 / 456) }), pxc.Smallest},
		{"flat-packbits", pattern(470, 780, func(int, int) uint8 { return pxc.White }), pxc.PackBits},
		{"odd-deflate", pattern(5, 7, func(x, y int) uint8 { return uint8(x*y) % 4 }), pxc.Deflate},
		{"max-smallest", pattern(1024, 512, func(x, y int) uint8 { return uint8((x/3 ^ y/5) % 4) }), pxc.Smallest},
	}
	for _, c := range cases {
		data, err := pxc.Encode(c.pixels, c.codec)
		if err != nil {
			fail(err)
		}
		raw := make([]byte, 4, 4+c.pixels.RawBytes())
		binary.LittleEndian.PutUint16(raw, uint16(c.pixels.Width))
		binary.LittleEndian.PutUint16(raw[2:], uint16(c.pixels.Height))
		raw = append(raw, c.pixels.Packed()...)
		write(filepath.Join(out, c.name+".pxc2"), data)
		write(filepath.Join(out, c.name+".raw"), raw)
		if c.name == "noise-deflate" {
			// A flipped bit inside the first block must make the firmware reject the file.
			bad := append([]byte(nil), data...)
			bad[50] ^= 1
			write(filepath.Join(out, "bad-bitflip.pxc2"), bad)
			write(filepath.Join(out, "bad-bitflip.raw"), raw)
		}
	}
}

func write(name string, data []byte) {
	if err := os.WriteFile(name, data, 0o644); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen:", err)
	os.Exit(1)
}
