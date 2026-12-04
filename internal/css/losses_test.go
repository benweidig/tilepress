package css

import (
	"strings"
	"testing"
)

func TestCrossInkLosses(t *testing.T) {
	tests := []struct {
		name, text string
		want       Losses
	}{
		{"plain", `p { margin: 0 } .a, h1 > b { font-weight: bold }`, Losses{}},
		{"media", `@media screen { p { x: 1 } .b { y: 2 } } p { z: 3 }`, Losses{Nested: 2}},
		{"supports nested in media", `@media screen { @supports (x: y) { p { x: 1 } } }`, Losses{Nested: 1}},
		{"selectors", `p + p, a:hover, [lang] b, h1 ~ p, p::first-letter, .c { x: 1 }`, Losses{Selectors: 4}},
		{"font-face and import", `@import "a.css"; @font-face { src: url(a) } /* p:hover {} */ p { x: 1 }`, Losses{}},
		{"too many rules", strings.Repeat(`p { x: 1 } `, 1501), Losses{TooLarge: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			got := CrossInkLosses(tt.text)

			// ASSERT
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
