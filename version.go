package main

import (
	_ "embed"

	"atools/internal/version"
)

//go:embed VERSION
var embeddedVersion string

func init() {
	version.SetCurrent(embeddedVersion)
}
