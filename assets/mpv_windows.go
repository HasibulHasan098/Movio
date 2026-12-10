//go:build windows

package assets

import _ "embed"

//go:embed libmpv-2.dll.gz
var MpvDLLgz []byte
