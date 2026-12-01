package sources

import (
	"regexp"
)

var QRe = regexp.MustCompile(`(?i)(2160p?|4k|1440p?|1080p?|720p?|480p?)`)
