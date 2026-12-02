// Package assets holds the files embedded into Movio.exe.
package assets

import (
	"embed"
)

//go:embed icons.json
var IconsJSON []byte

//go:embed libmpv-2.dll.gz
var MpvDLLgz []byte

//go:embed shims.bundle.js
var ShimsJS string

//go:embed prelude.js
var PreludeJS string

//go:embed logo.png
var LogoPNG []byte

//go:embed movio.ico
var IcoBytes []byte

// Top10 holds the outlined numbers 1.png … 10.png and title.png for the Top 10 row.
//
//go:embed top10/*.png
var Top10 embed.FS
