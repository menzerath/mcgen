// Package generator handles the generation of achievement images.
package generator

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/fogleman/gg"
	"github.com/golang/freetype/truetype"
	"github.com/menzerath/mcgen/assets"
	"golang.org/x/image/font"
)

// list of errors returned by the generator
var (
	ErrUnknownBackground = fmt.Errorf("unknown background")
)

// A Generator manages all resources required to generate achievement images and provides a method to generate them.
type Generator struct {
	Background image.Image
	Icons      map[string]image.Image
	FontFace   font.Face

	imageWritingLock sync.Mutex
}

// New returns a new generator.
// It loads all embedded assets for quick access when needed.
func New() (*Generator, error) {
	generator := &Generator{
		Icons: make(map[string]image.Image),
	}

	background, _, err := image.Decode(bytes.NewReader(assets.Background))
	if err != nil {
		return nil, fmt.Errorf("decoding background: %w", err)
	}
	generator.Background = background

	// read all embedded icon files and put them into our generator's map
	files, err := assets.Icons.ReadDir("icons")
	if err != nil {
		return nil, fmt.Errorf("reading icons: %w", err)
	}
	for _, file := range files {
		content, err := assets.Icons.ReadFile(fmt.Sprintf("icons/%s", file.Name()))
		if err != nil {
			return nil, fmt.Errorf("reading icon %s: %w", file.Name(), err)
		}

		icon, _, err := image.Decode(bytes.NewReader(content))
		if err != nil {
			return nil, fmt.Errorf("decoding icon %s: %w", file.Name(), err)
		}

		generator.Icons[file.Name()] = icon
		slog.Debug("loaded icon", "name", file.Name())
	}
	slog.Debug("loaded all icons", "count", len(generator.Icons))

	// parse the font and store it in our generator
	parsedFont, err := truetype.Parse(assets.FontFile)
	if err != nil {
		return nil, fmt.Errorf("parsing font: %w", err)
	}
	generator.FontFace = truetype.NewFace(
		parsedFont,
		&truetype.Options{
			Size:    16,
			Hinting: font.HintingFull,
		},
	)
	slog.Debug("loaded font")

	return generator, nil
}

// IconNames returns the names of all available icons in alphabetical order.
func (generator *Generator) IconNames() []string {
	names := make([]string, 0, len(generator.Icons))
	for _, file := range slices.Sorted(maps.Keys(generator.Icons)) {
		names = append(names, strings.TrimSuffix(file, ".png"))
	}
	return names
}

// Generate generates an achievement image with the icon named by background and the given text.
// It will return an error if the background is unknown.
func (generator *Generator) Generate(background string, textTop string, textBottom string) ([]byte, error) {
	// the API calls the icon "background", as every icon used to be a full background image
	icon, exists := generator.Icons[fmt.Sprintf("%s.png", background)]
	if !exists {
		return nil, ErrUnknownBackground
	}

	dc := gg.NewContextForImage(generator.Background)
	dc.DrawImage(icon, 16, 16)
	dc.SetFontFace(generator.FontFace)

	// write text on background
	// we need to lock this because the freetype library (used by gg when running DrawString) is not thread-safe
	generator.imageWritingLock.Lock()

	dc.SetColor(color.RGBA{R: 255, G: 255, B: 0, A: 255})
	dc.DrawString(textTop, 60, 28)

	dc.SetColor(color.RGBA{R: 255, G: 255, B: 255, A: 255})
	dc.DrawString(textBottom, 60, 50)

	generator.imageWritingLock.Unlock()

	// encode image as bytes
	buffer := new(bytes.Buffer)
	if err := png.Encode(buffer, dc.Image()); err != nil {
		return nil, fmt.Errorf("encoding image: %w", err)
	}

	return buffer.Bytes(), nil
}
