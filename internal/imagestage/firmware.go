package imagestage

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/gif" // registers the formats for DecodeConfig
	_ "image/jpeg"
	_ "image/png"
	"path"
	"strings"
)

// CrossInk's largest source image.
const (
	firmwareMaxWidth  = 2048
	firmwareMaxHeight = 3072
)

// Reasons why CrossInk cannot show an image as it is, in the order the finding lists them.
var firmwareReasons = []string{
	"SVG",
	"other formats",
	"progressive JPEG",
	"16-bit PNG",
	"interlaced",
	"larger than 2048x3072",
}

// firmwareProblem returns the index in firmwareReasons of the first reason why CrossInk cannot show
// the image at name as it is, or -1. CrossInk chooses the decoder by file extension.
func firmwareProblem(name, mediaType string, data []byte) int {
	ext := strings.ToLower(path.Ext(name))
	switch {
	case mediaType == "image/svg+xml":
		return 0
	case ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".gif":
		return 1
	case (ext == ".jpg" || ext == ".jpeg") && progressiveJPEG(data):
		return 2
	case ext == ".png" && len(data) > 28 && bytes.HasPrefix(data, []byte("\x89PNG")):
		if data[24] == 16 {
			return 3
		}
		if data[28] == 1 {
			return 4
		}
	case ext == ".gif" && interlacedGIF(data):
		return 4
	}
	if c, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && (c.Width > firmwareMaxWidth || c.Height > firmwareMaxHeight) {
		return 5
	}
	return -1
}

// progressiveJPEG reports whether the first frame header is SOF2.
func progressiveJPEG(data []byte) bool {
	for i := 2; i+4 <= len(data); {
		if data[i] != 0xFF {
			return false
		}
		marker := data[i+1]
		switch {
		case marker == 0xC2:
			return true
		case marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC:
			return false // another frame type
		case marker == 0xDA:
			return false
		}
		i += 2 + int(binary.BigEndian.Uint16(data[i+2:]))
	}
	return false
}

// interlacedGIF reports whether the first image of a GIF is interlaced.
func interlacedGIF(data []byte) bool {
	if len(data) < 13 {
		return false
	}
	i := 13
	if data[10]&0x80 != 0 {
		i += 3 << (data[10]&7 + 1) // global colour table
	}
	for i < len(data) {
		switch data[i] {
		case 0x2C: // image descriptor
			return i+9 < len(data) && data[i+9]&0x40 != 0
		case 0x21: // extension: label, then sub-blocks
			i += 2
			for i < len(data) && data[i] != 0 {
				i += int(data[i]) + 1
			}
			i++
		default:
			return false
		}
	}
	return false
}
