// Package assets holds the files embedded into Movio.exe.
package assets

import _ "embed"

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
