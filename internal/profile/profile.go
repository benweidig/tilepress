// Package profile holds the values of a target device.
package profile

import "image"

// Profile is what tilepress needs to know about a device.
type Profile struct {
	Name string
	// Screen is the panel size in portrait orientation.
	Screen image.Point
	// ImageBox is the largest size a content image may have.
	// CrossInk uses a sidecar only when its size equals the laid-out size.
	ImageBox image.Point
	// DecorationBox is the box an SVG is measured in to tell a decoration from a figure.
	// It stays when the image box is overridden, so the decoration limits keep their meaning.
	DecorationBox image.Point
	// CoverBox is the largest size of the cover image.
	CoverBox image.Point
}

// Picco is the BOOX Tiles, measured with margins of 8 px left and right, 5 px top and bottom,
// and the normal status bar.
var Picco = Profile{
	Name:          "picco",
	Screen:        image.Pt(480, 800),
	ImageBox:      image.Pt(458, 760),
	DecorationBox: image.Pt(458, 760),
	CoverBox:      image.Pt(480, 800),
}

// WithImageBox returns the profile with the image box set to width and height.
// A value of 0 keeps the profile's own.
func (p Profile) WithImageBox(width, height int) Profile {
	if width > 0 {
		p.ImageBox.X = width
	}
	if height > 0 {
		p.ImageBox.Y = height
	}
	return p
}

// Default is the profile used when none is chosen.
var Default = Picco
