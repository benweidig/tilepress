package book

import (
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
)

// ContainerPath is the fixed location of the OCF container document.
const ContainerPath = "META-INF/container.xml"

const packageMediaType = "application/oebps-package+xml"

// ErrNoPackage reports a container document without a usable package document reference.
var ErrNoPackage = errors.New("container.xml names no package document")

// Package is the parsed package document (OPF).
type Package struct {
	// Path is the container path of the package document.
	Path    string
	Version string
	// UniqueID is the id of the dc:identifier that identifies the book.
	UniqueID string
	Manifest []Item
	Spine    []ItemRef
}

// Item is one manifest entry.
type Item struct {
	ID string
	// Href is the value as written in the package document.
	Href string
	// Path is Href resolved to a container path.
	Path       string
	MediaType  string
	Properties []string
}

// ItemRef is one spine entry.
type ItemRef struct {
	IDRef  string
	Linear bool
}

// ParseContainer returns the path of the first package document named in container.xml.
func ParseContainer(data []byte) (string, error) {
	var doc struct {
		Rootfiles []struct {
			FullPath  string `xml:"full-path,attr"`
			MediaType string `xml:"media-type,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return "", fmt.Errorf("parse %s: %w", ContainerPath, err)
	}
	for _, r := range doc.Rootfiles {
		if r.FullPath != "" && (r.MediaType == "" || r.MediaType == packageMediaType) {
			return r.FullPath, nil
		}
	}
	return "", ErrNoPackage
}

// ParsePackage parses the package document stored at opfPath.
func ParsePackage(opfPath string, data []byte) (Package, error) {
	var doc struct {
		Version  string `xml:"version,attr"`
		UniqueID string `xml:"unique-identifier,attr"`
		Manifest []struct {
			ID         string `xml:"id,attr"`
			Href       string `xml:"href,attr"`
			MediaType  string `xml:"media-type,attr"`
			Properties string `xml:"properties,attr"`
		} `xml:"manifest>item"`
		Spine []struct {
			IDRef  string `xml:"idref,attr"`
			Linear string `xml:"linear,attr"`
		} `xml:"spine>itemref"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return Package{}, fmt.Errorf("parse %s: %w", opfPath, err)
	}
	pkg := Package{Path: opfPath, Version: doc.Version, UniqueID: doc.UniqueID}
	for _, it := range doc.Manifest {
		pkg.Manifest = append(pkg.Manifest, Item{
			ID:         it.ID,
			Href:       it.Href,
			Path:       ResolveHref(opfPath, it.Href),
			MediaType:  it.MediaType,
			Properties: strings.Fields(it.Properties),
		})
	}
	for _, ref := range doc.Spine {
		pkg.Spine = append(pkg.Spine, ItemRef{IDRef: ref.IDRef, Linear: ref.Linear != "no"})
	}
	return pkg, nil
}

// ResolveHref resolves a relative href against the document at base.
// Percent escapes are decoded. A fragment is dropped.
func ResolveHref(base, href string) string {
	href, _, _ = strings.Cut(href, "#")
	if decoded, err := url.PathUnescape(href); err == nil {
		href = decoded
	}
	return path.Clean(path.Join(path.Dir(base), href))
}

// IsAbsoluteURL reports whether href starts with a URL scheme, such as http: or mailto:.
// A colon after the path, as in a#fn:2, belongs to the fragment and makes no URL.
func IsAbsoluteURL(href string) bool {
	scheme, _, ok := strings.Cut(href, ":")
	if !ok || scheme == "" || strings.ContainsAny(scheme, "/?#") {
		return false
	}
	for i, r := range scheme {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !letter && (i == 0 || !(r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.')) {
			return false
		}
	}
	return true
}
