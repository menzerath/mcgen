// Package assets bundles all required assets (images, fonts) into a single package.
package assets

import "embed"

// Background is the empty achievement box shared by all achievements.
//
//go:embed background.png
var Background []byte

// Icons contains the icons which are placed on the background.
//
//go:embed icons/*.png
var Icons embed.FS

// FontFile contains the font used for the achievement title and description.
//
//go:embed font.ttf
var FontFile []byte
