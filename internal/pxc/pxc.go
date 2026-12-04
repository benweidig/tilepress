// Package pxc writes CrossInk's pre-dithered image sidecars: PXC2 files, the optimizer manifest
// and the COIX index.
//
// CrossInk shows a sidecar instead of decoding the image when the book is rendered in grey mode
// and the sidecar's size equals the laid-out size of the image. The format is specified in
// CrossInk's docs/file-formats.md, section "Optimizer image transport".
package pxc

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
)

// Limits enforced by the firmware.
const (
	MaxSide     = 1024
	MaxRawBytes = 128 * 1024
	MaxImages   = 256
	blockBytes  = 2048
	headerBytes = 32
	blockHeader = 12
)

// Levels of a pixel, darkest first.
const (
	Black     = 0
	DarkGrey  = 1
	LightGrey = 2
	White     = 3
)

// Pixels is an image in CrossInk's four grey levels.
type Pixels struct {
	Width, Height int
	// Levels holds one value from Black to White per pixel, row by row.
	Levels []uint8
}

// RowBytes is the packed size of one row.
func (p Pixels) RowBytes() int { return (p.Width + 3) / 4 }

// RawBytes is the packed size of the whole image.
func (p Pixels) RawBytes() int { return p.RowBytes() * p.Height }

// Fits reports whether the firmware accepts a sidecar of this size.
func (p Pixels) Fits() bool {
	return p.Width >= 1 && p.Height >= 1 && p.Width <= MaxSide && p.Height <= MaxSide &&
		p.RawBytes() <= MaxRawBytes
}

// Packed returns the rows with four pixels per byte, most significant first.
// The bits after the last pixel of a row are zero.
func (p Pixels) Packed() []byte {
	rowBytes := p.RowBytes()
	out := make([]byte, rowBytes*p.Height)
	for y := range p.Height {
		row := out[y*rowBytes:]
		for x := range p.Width {
			row[x/4] |= (p.Levels[y*p.Width+x] & 3) << (6 - 2*(x%4))
		}
	}
	return out
}

// Unpack is the inverse of Packed.
func Unpack(width, height int, packed []byte) Pixels {
	p := Pixels{Width: width, Height: height, Levels: make([]uint8, width*height)}
	rowBytes := p.RowBytes()
	for y := range height {
		for x := range width {
			p.Levels[y*width+x] = packed[y*rowBytes+x/4] >> (6 - 2*(x%4)) & 3
		}
	}
	return p
}

// Codec selects how blocks are compressed.
type Codec int

const (
	// Smallest picks per block the smaller of PackBits and DEFLATE, or raw if neither saves space.
	Smallest Codec = iota
	// PackBits uses PackBits where it saves space, as CrossInk's browser encoder does.
	PackBits
	// Deflate uses raw DEFLATE where it saves space.
	Deflate
)

const (
	codecRaw      = 0
	codecDeflate  = 1
	codecPackBits = 2
)

// Encode returns p as a PXC2 file.
func Encode(p Pixels, c Codec) ([]byte, error) {
	if !p.Fits() || len(p.Levels) != p.Width*p.Height {
		return nil, fmt.Errorf("pxc: unsupported size %dx%d", p.Width, p.Height)
	}
	return encodePacked(p.Width, p.Height, p.Packed(), c), nil
}

// encodePacked builds the PXC2 file from packed rows.
func encodePacked(width, height int, raw []byte, c Codec) []byte {
	p := Pixels{Width: width, Height: height}
	var blocks bytes.Buffer
	count := 0
	for off := 0; off < len(raw); off += blockBytes {
		block := raw[off:min(off+blockBytes, len(raw))]
		codec, encoded := encodeBlock(block, c)
		var h [blockHeader]byte
		h[0] = codec
		binary.LittleEndian.PutUint16(h[2:], uint16(len(block)))
		binary.LittleEndian.PutUint16(h[4:], uint16(len(encoded)))
		binary.LittleEndian.PutUint16(h[6:], uint16(count))
		binary.LittleEndian.PutUint32(h[8:], crc32.ChecksumIEEE(block))
		blocks.Write(h[:])
		blocks.Write(encoded)
		count++
	}
	total := headerBytes + blocks.Len()
	out := make([]byte, headerBytes, total)
	copy(out, "PXC2")
	out[4] = 2 // version
	out[5] = 1 // four 2-bit pixels per byte
	le := binary.LittleEndian
	le.PutUint16(out[6:], headerBytes)
	le.PutUint16(out[8:], uint16(p.Width))
	le.PutUint16(out[10:], uint16(p.Height))
	le.PutUint16(out[12:], uint16(p.RowBytes()))
	le.PutUint16(out[14:], blockBytes)
	le.PutUint16(out[16:], uint16(count))
	le.PutUint32(out[20:], uint32(len(raw)))
	le.PutUint32(out[24:], crc32.ChecksumIEEE(raw))
	le.PutUint32(out[28:], uint32(total))
	return append(out, blocks.Bytes()...)
}

func encodeBlock(block []byte, c Codec) (byte, []byte) {
	codec, best := byte(codecRaw), block
	if c == Smallest || c == PackBits {
		if enc := packBits(block); len(enc) < len(best) {
			codec, best = codecPackBits, enc
		}
	}
	if c == Smallest || c == Deflate {
		if enc := deflate(block); len(enc) < len(best) {
			codec, best = codecDeflate, enc
		}
	}
	return codec, best
}

// packBits encodes data exactly as CrossInk's browser encoder does: runs of three or more equal
// bytes become a repeat, everything else literal chunks of at most 128 bytes.
func packBits(data []byte) []byte {
	var out []byte
	for i := 0; i < len(data); {
		run := 1
		for run < 128 && i+run < len(data) && data[i+run] == data[i] {
			run++
		}
		if run >= 3 {
			out = append(out, byte(257-run), data[i])
			i += run
			continue
		}
		start := i
		for i < len(data) && i-start < 128 {
			if i+2 < len(data) && data[i] == data[i+1] && data[i] == data[i+2] {
				break
			}
			i++
		}
		out = append(out, byte(i-start-1))
		out = append(out, data[start:i]...)
	}
	return out
}

func deflate(data []byte) []byte {
	var buf bytes.Buffer
	w, _ := flate.NewWriter(&buf, flate.BestCompression) // the level is valid
	w.Write(data)
	w.Close()
	return buf.Bytes()
}

// ErrInvalid reports a PXC2 file the firmware would reject.
var ErrInvalid = errors.New("pxc: invalid PXC2 data")

// Decode parses a PXC2 file with the firmware's checks.
func Decode(data []byte) (Pixels, error) {
	le := binary.LittleEndian
	if len(data) < headerBytes || string(data[:4]) != "PXC2" || data[4] != 2 || data[5] != 1 ||
		le.Uint16(data[6:]) != headerBytes {
		return Pixels{}, fmt.Errorf("%w: header", ErrInvalid)
	}
	w, h := int(le.Uint16(data[8:])), int(le.Uint16(data[10:]))
	p := Pixels{Width: w, Height: h}
	raw := p.RawBytes()
	if !p.Fits() || int(le.Uint16(data[12:])) != p.RowBytes() || le.Uint16(data[14:]) != blockBytes ||
		int(le.Uint16(data[16:])) != (raw+blockBytes-1)/blockBytes || le.Uint16(data[18:]) != 0 ||
		int(le.Uint32(data[20:])) != raw || int(le.Uint32(data[28:])) != len(data) {
		return Pixels{}, fmt.Errorf("%w: header fields", ErrInvalid)
	}
	out := make([]byte, 0, raw)
	rest := data[headerBytes:]
	for seq := 0; len(out) < raw; seq++ {
		if len(rest) < blockHeader {
			return Pixels{}, fmt.Errorf("%w: truncated block header", ErrInvalid)
		}
		codec, flags := rest[0], rest[1]
		rawLen, encLen := int(le.Uint16(rest[2:])), int(le.Uint16(rest[4:]))
		if codec > 2 || flags != 0 || rawLen != min(blockBytes, raw-len(out)) || encLen < 1 ||
			encLen > blockBytes || int(le.Uint16(rest[6:])) != seq ||
			(codec == codecRaw && encLen != rawLen) || (codec != codecRaw && encLen >= rawLen) ||
			len(rest) < blockHeader+encLen {
			return Pixels{}, fmt.Errorf("%w: block %d header", ErrInvalid, seq)
		}
		encoded := rest[blockHeader : blockHeader+encLen]
		block, err := decodeBlock(codec, encoded, rawLen)
		if err != nil {
			return Pixels{}, fmt.Errorf("%w: block %d: %v", ErrInvalid, seq, err)
		}
		if crc32.ChecksumIEEE(block) != le.Uint32(rest[8:]) {
			return Pixels{}, fmt.Errorf("%w: block %d CRC", ErrInvalid, seq)
		}
		out = append(out, block...)
		rest = rest[blockHeader+encLen:]
	}
	if len(rest) != 0 || crc32.ChecksumIEEE(out) != le.Uint32(data[24:]) {
		return Pixels{}, fmt.Errorf("%w: trailing data or pixel CRC", ErrInvalid)
	}
	return Unpack(w, h, out), nil
}

func decodeBlock(codec byte, encoded []byte, rawLen int) ([]byte, error) {
	switch codec {
	case codecRaw:
		return encoded, nil
	case codecDeflate:
		in := bytes.NewReader(encoded)
		r := flate.NewReader(in)
		out := make([]byte, rawLen)
		if _, err := io.ReadFull(r, out); err != nil {
			return nil, err
		}
		// The stream must end exactly here, with no output and no input left over.
		if n, _ := r.Read(make([]byte, 1)); n != 0 || in.Len() != 0 {
			return nil, errors.New("DEFLATE stream does not end with the block")
		}
		return out, nil
	default:
		var out []byte
		for i := 0; i < len(encoded); {
			c := int(encoded[i])
			i++
			switch {
			case c == 128:
				return nil, errors.New("PackBits control 128")
			case c < 128:
				if i+c+1 > len(encoded) {
					return nil, errors.New("PackBits literal overruns")
				}
				out = append(out, encoded[i:i+c+1]...)
				i += c + 1
			default:
				if i == len(encoded) {
					return nil, errors.New("PackBits repeat without value")
				}
				out = append(out, bytes.Repeat(encoded[i:i+1], 257-c)...)
				i++
			}
			if len(out) > rawLen {
				return nil, errors.New("PackBits output overruns")
			}
		}
		if len(out) != rawLen {
			return nil, errors.New("PackBits output too short")
		}
		return out, nil
	}
}
