package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/benweidig/tilepress/internal/container"
	"github.com/benweidig/tilepress/internal/images"
	"github.com/benweidig/tilepress/internal/profile"
	"github.com/benweidig/tilepress/internal/pxc"
	"github.com/benweidig/tilepress/internal/run"
	"github.com/benweidig/tilepress/internal/testbook"
)

// newImagesCmd shows what the image pipeline makes of real books, for tuning by eye.
func newImagesCmd(e env) *cobra.Command {
	var out, sample string
	var photos, lineArt int
	cmd := &cobra.Command{
		Use:    "images [flags] BOOK...",
		Short:  "Write the processed images of books as PNG previews, or a sample book for the device",
		Hidden: true,
		Args:   cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			var found []sampleImage
			failed := false
			for _, path := range args {
				dir := ""
				if sample == "" {
					dir = filepath.Join(out, strings.TrimSuffix(filepath.Base(path), ".epub"))
				}
				imgs, err := processBook(e, path, dir)
				if err != nil {
					fmt.Fprintf(e.stderr, "tilepress: %s: %v\n", path, err)
					failed = true
				}
				found = append(found, imgs...)
			}
			if sample != "" {
				if err := writeSample(e, sample, pick(found, images.Photo, photos), pick(found, images.LineArt, lineArt)); err != nil {
					fmt.Fprintln(e.stderr, "tilepress:", err)
					return exitError{exitFailure}
				}
				fmt.Fprintf(e.stdout, "Wrote %s. Copy it to the SD card and open it on the device.\n", sample)
			}
			if failed {
				return exitError{exitFailure}
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&out, "output", "o", "tilepress-images", "write the previews below `DIR`")
	cmd.Flags().StringVar(&sample, "book", "", "write a sample book with tone variants to `FILE` instead of previews")
	cmd.Flags().IntVar(&photos, "photos", 8, "photos in the sample book")
	cmd.Flags().IntVar(&lineArt, "line-art", 4, "line-art images in the sample book")
	return cmd
}

// sampleImage is a source image with its classification.
type sampleImage struct {
	name      string
	data      []byte
	mediaType string
	result    images.Result
}

// processBook runs every raster image of a book through the pipeline.
// With a dir it writes the previews there and prints one line per image.
func processBook(e env, path, dir string) ([]sampleImage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	b, err := container.Read(data)
	if err != nil {
		return nil, err
	}
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	var found []sampleImage
	for i, item := range b.Package.Manifest {
		if !strings.HasPrefix(item.MediaType, "image/") || item.MediaType == "image/svg+xml" {
			continue
		}
		entry, ok := b.Entry(item.Path)
		if !ok {
			continue
		}
		r, err := images.Process(entry.Data, profile.Default.ImageBox)
		if err != nil {
			fmt.Fprintf(e.stdout, "%-50s error: %v\n", item.Path, err)
			continue
		}
		found = append(found, sampleImage{filepath.Base(path) + ": " + item.Path, entry.Data, item.MediaType, r})
		if dir == "" {
			continue
		}
		name := fmt.Sprintf("%03d-%s-%s", i, r.Kind, filepath.Base(item.Path))
		if err := writePNG(filepath.Join(dir, name+".png"), images.Preview(r.Pixels)); err != nil {
			return nil, err
		}
		if err := writePNG(filepath.Join(dir, name+".scaled.png"), r.Scaled); err != nil {
			return nil, err
		}
		fmt.Fprintf(e.stdout, "%-50s %-7s peaks %.2f extremes %.2f stddev %5.1f  %4dx%-4d %6d -> %6d %s\n",
			item.Path, r.Kind, r.Stats.Peaks, r.Stats.Extremes, r.Stats.StdDev,
			r.Pixels.Width, r.Pixels.Height, len(entry.Data), len(r.Fallback), r.FallbackType)
	}
	return found, nil
}

// pick returns up to n images of a kind, spread evenly over all found.
// Images under 200 px high show too little to judge.
func pick(all []sampleImage, kind images.Kind, n int) []sampleImage {
	var pool []sampleImage
	for _, s := range all {
		if s.result.Kind == kind && s.result.Stats.Size.Y >= 200 {
			pool = append(pool, s)
		}
	}
	if n >= len(pool) {
		return pool
	}
	picked := make([]sampleImage, 0, n)
	for i := range n {
		picked = append(picked, pool[i*len(pool)/n])
	}
	return picked
}

// variant is one way of toning an image. Nil options mean no sidecar.
type variant struct {
	label string
	opts  *images.Options
}

func photoVariants() []variant {
	d := images.Defaults(images.Photo)
	return []variant{
		{"A tilepress default", &d},
		{"B gamma 1.0", &images.Options{Gamma: 1, Sharpen: d.Sharpen, Dither: true}},
		{"C gamma 1.4", &images.Options{Gamma: 1.4, Sharpen: d.Sharpen, Dither: true}},
		{"D no sharpening", &images.Options{Gamma: d.Gamma, Dither: true}},
	}
}

func lineArtVariants() []variant {
	d := images.Defaults(images.LineArt)
	return []variant{
		{"A tilepress default", &d},
		{"B no sharpening", &images.Options{Gamma: 1}},
		{"C dithered", &images.Options{Gamma: 1, Sharpen: d.Sharpen, Dither: true}},
	}
}

// sampleBox leaves room for the caption line above each image.
var sampleBox = image.Pt(profile.Default.ImageBox.X, 700)

func writeSample(e env, path string, photos, lineArt []sampleImage) error {
	spec := testbook.Spec{ID: "images", Title: "tilepress images", Version: version, Intro: sampleIntro}
	add := func(kind string, set []sampleImage, variants []variant) error {
		for i, s := range set {
			fmt.Fprintf(e.stdout, "%s %d: %s\n", kind, i+1, s.name)
			r, err := images.Process(s.data, sampleBox)
			if err != nil {
				return err
			}
			for _, v := range variants {
				px := images.Tone(r.Scaled, *v.opts)
				spec.Pages = append(spec.Pages, page(fmt.Sprintf("%s %d %s", kind, i+1, v.label), r.Fallback, r.FallbackType, &px))
			}
			spec.Pages = append(spec.Pages,
				page(fmt.Sprintf("%s %d E tilepress fallback", kind, i+1), r.Fallback, r.FallbackType, nil),
				page(fmt.Sprintf("%s %d F CrossInk alone", kind, i+1), s.data, s.mediaType, nil))
		}
		return nil
	}
	if err := add("Photo", photos, photoVariants()); err != nil {
		return err
	}
	if err := add("Line art", lineArt, lineArtVariants()); err != nil {
		return err
	}
	b, err := testbook.Build(spec)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := container.Write(&buf, b); err != nil {
		return err
	}
	return run.WriteFileAtomic(path, buf.Bytes())
}

func page(label string, img []byte, mediaType string, sidecar *pxc.Pixels) testbook.Page {
	return testbook.Page{Label: label, Caption: label, Image: img, MediaType: mediaType, Sidecar: sidecar}
}

const sampleIntro = `<h1>tilepress images</h1>
<p>Each image appears in several versions, one per page.</p>
<p>A to D are pre-dithered sidecars with different tone settings. A is the current default.</p>
<p>E is the greyscale fallback tilepress writes. CrossInk dithers it itself.</p>
<p>F is the original image from the book, as CrossInk shows it today.</p>
<p>Set the reader setting Images to Display, not Display (B&amp;W). Turn dark mode off.</p>
<p>Note for each image which version looks best.</p>
`

func writePNG(path string, g image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, g); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
