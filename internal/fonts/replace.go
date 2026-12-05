package fonts

import (
	"strconv"
	"strings"

	"golang.org/x/text/unicode/runenames"
)

// Kinds of replaced characters, in the order the finding lists them.
const (
	kindArrow   = "arrow"
	kindNumber  = "circled number"
	kindHyphen  = "non-breaking hyphen"
	kindTM      = "trademark sign"
	kindEmoji   = "emoji"
	zeroWidthJ  = 0x200D
	flagA       = 0x1F1E6
	flagZ       = 0x1F1FF
	skinToneLow = 0x1F3FB
	skinToneTop = 0x1F3FF
)

var kinds = []string{kindArrow, kindNumber, kindHyphen, kindTM, kindEmoji}

// arrows maps arrows to the ASCII arrows programmers and mathematicians write.
var arrows = map[rune]string{
	0x2192: "->", 0x27F6: "->", 0x2794: "->", 0x279C: "->", 0x279D: "->", 0x279E: "->", 0x2799: "->",
	0x2190: "<-", 0x27F5: "<-", 0x21A9: "<-", // ↩ marks the link back from an endnote
	0x21AA: "->",
	0x2194: "<->", 0x27F7: "<->",
	0x21D2: "=>", 0x27F9: "=>",
	0x21D0: "<=", 0x27F8: "<=",
	0x21D4: "<=>", 0x27FA: "<=>",
	0x21A6: "|->", 0x27FC: "|->",
}

// replacement returns the text that stands in for a single character, and its kind.
func replacement(r rune) (string, string, bool) {
	if a, ok := arrows[r]; ok {
		return a, kindArrow, true
	}
	if n := circledNumber(r); n >= 0 {
		return "(" + strconv.Itoa(n) + ")", kindNumber, true
	}
	if r == 0x2011 { // the hyphen U+2010 looks the same and only allows a break
		return "‐", kindHyphen, true
	}
	if r == 0x2122 { // the reader fonts draw © and ®, but not ™
		return "(TM)", kindTM, true
	}
	return "", "", false
}

// circledNumber returns the number a circled digit stands for, or -1.
func circledNumber(r rune) int {
	switch {
	case r == 0x24EA: // ⓪
		return 0
	case r >= 0x2460 && r <= 0x2473: // ① to ⑳
		return int(r-0x2460) + 1
	case r >= 0x2776 && r <= 0x277F: // ❶ to ❿
		return int(r-0x2776) + 1
	case r >= 0x2780 && r <= 0x2789: // ➀ to ➉
		return int(r-0x2780) + 1
	case r >= 0x278A && r <= 0x2793: // ➊ to ➓
		return int(r-0x278A) + 1
	}
	return -1
}

// isEmoji reports whether r is a pictograph from the emoji planes that has a name.
func isEmoji(r rune) bool {
	return r >= 0x1F000 && r <= 0x1FAFF && !isEmojiModifier(r) && runenames.Name(r) != ""
}

// isEmojiModifier reports the characters that only change the emoji before them.
func isEmojiModifier(r rune) bool {
	return r >= skinToneLow && r <= skinToneTop || r == 0xFE0E || r == 0xFE0F
}

// emojiName is the lower-case Unicode name of r. A flag letter is the letter alone.
func emojiName(r rune) string {
	if r >= flagA && r <= flagZ {
		return string('A' + (r - flagA))
	}
	return strings.ToLower(runenames.Name(r))
}

// replaced tallies replaced characters by kind.
type replaced map[string]int

// String lists the counts in the order of kinds.
func (c replaced) String() string {
	var parts []string
	for _, k := range kinds {
		if n := c[k]; n > 0 {
			noun := k
			if n > 1 && k != kindEmoji {
				noun += "s"
			}
			parts = append(parts, strconv.Itoa(n)+" "+noun)
		}
	}
	return strings.Join(parts, ", ")
}
