// Package icons embeds the PNG icon images of the built-in tools and quick actions.
//
// Icons are 256×256 transparent-background illustrations normalized by
// design/brand/prep_icons (no plate behind the subject). Adding an icon means dropping a
// new <name>.png here and calling PNG("<name>").
package icons

import "embed"

//go:embed *.png
var files embed.FS

// PNG returns the embedded icon image for name (without the .png suffix),
// or nil when there is no such icon.
func PNG(name string) []byte {
	data, err := files.ReadFile(name + ".png")
	if err != nil {
		return nil
	}
	return data
}
