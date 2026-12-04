// Package lang reads language tags the way CrossInk does and detects the language of a text.
//
// CrossInk uses dc:language only to choose hyphenation patterns. It has patterns for the
// languages in Hyphenated, so detection is limited to them.
package lang

import (
	"strings"
	"unicode"
)

// Hyphenated are the languages CrossInk hyphenates, as ISO 639-1 codes.
var Hyphenated = []string{"de", "en", "es", "fr", "it", "pl", "pt", "ru", "sv", "uk"}

// iso639_2 maps the three-letter codes CrossInk accepts to two-letter ones.
var iso639_2 = map[string]string{
	"eng": "en", "fra": "fr", "fre": "fr", "deu": "de", "ger": "de", "rus": "ru",
	"spa": "es", "ita": "it", "ukr": "uk", "swe": "sv", "por": "pt", "pol": "pl",
}

// Primary returns the primary subtag of tag as CrossInk reads it: two lower-case letters, with
// the three-letter codes it knows mapped to two. It reports false for a tag CrossInk cannot read.
func Primary(tag string) (string, bool) {
	p, _, _ := strings.Cut(strings.TrimSpace(tag), "-")
	p, _, _ = strings.Cut(p, "_")
	p = strings.ToLower(p)
	for _, r := range p {
		if r < 'a' || r > 'z' {
			return "", false
		}
	}
	switch len(p) {
	case 2:
		return p, true
	case 3:
		two, ok := iso639_2[p]
		return two, ok
	}
	return "", false
}

// stopwords are frequent function words of each language in Hyphenated.
var stopwords = map[string]string{
	"de": "der die und den das ist nicht ein eine sich mit auch auf dem des im zu es ich sie von wie aber war wir",
	"en": "the and of to is that it was for with as his on be at by you he this not are but from have",
	"es": "el los las que del y en es por con una para no se lo su como más pero al",
	"fr": "le les et des est une du que pas pour dans qui sur au avec ce il je ne mais elle sont",
	"it": "il di che è non per una con del della sono gli ma anche come più nel si la le un alla nella quando era",
	"pl": "i w nie na się że to z jest do jak ale co tak po od są czy już jego",
	"pt": "o os de que não uma com para do da em é se no na mas como por ao dos",
	"ru": "и в не на что я с он как это по но из то его все она так же",
	"sv": "och att det som en är på för av med inte den har jag till om var men ett",
	"uk": "і в не на що я з він як це та але до від його вона так же є ще",
}

// index maps each stop word to the languages that use it.
var index = func() map[string][]string {
	m := map[string][]string{}
	for l, words := range stopwords {
		for _, w := range strings.Fields(words) {
			m[w] = append(m[w], l)
		}
	}
	return m
}()

const (
	// minHits is the least number of stop words the detected language needs.
	minHits = 20
	// lead is the factor by which the detected language must beat the next one.
	lead = 1.5
)

// Detect returns the language of text, one of Hyphenated. It reports false when the text is
// too short or matches no language clearly.
func Detect(text string) (string, bool) {
	hits := map[string]int{}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
		for _, l := range index[w] {
			hits[l]++
		}
	}
	best, second := "", 0
	for _, l := range Hyphenated {
		switch {
		case best == "" || hits[l] > hits[best]:
			if best != "" {
				second = hits[best]
			}
			best = l
		case hits[l] > second:
			second = hits[l]
		}
	}
	if hits[best] < minHits || float64(hits[best]) < lead*float64(second) {
		return "", false
	}
	return best, true
}
