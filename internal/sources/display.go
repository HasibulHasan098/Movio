package sources

import (
	"fmt"
	"movio/internal/util"
	"regexp"
	"strings"
)

var emojiRe = regexp.MustCompile(`[\x{1F000}-\x{1FAFF}\x{1F1E6}-\x{1F1FF}\x{2190}-\x{2BFF}\x{FE0F}\x{200D}]`)

func Plain(s string) string {
	s = emojiRe.ReplaceAllString(s, "")
	return strings.TrimSpace(regexp.MustCompile(`\s{2,}`).ReplaceAllString(s, " "))
}

func (s *Src) DisplayName() string {
	return util.FirstNonEmpty(Plain(util.FirstNonEmpty(s.Source, util.FirstNonEmpty(s.Name, s.Repo))), "Source")
}

func sizeText(gb float64) string {
	switch {
	case gb >= 10:
		return fmt.Sprintf("%.0f GB", gb)
	case gb >= 1:
		return fmt.Sprintf("%.1f GB", gb)
	case gb > 0:
		return fmt.Sprintf("%d MB", int(gb*1024))
	}
	return ""
}

var (
	reHDR10p = regexp.MustCompile(`(?i)hdr10\+`)
	reHDR10  = regexp.MustCompile(`(?i)hdr10`)
	reHDR    = regexp.MustCompile(`(?i)\bhdr\b`)
	reHEVC   = regexp.MustCompile(`(?i)x265|hevc`)
	reAVC    = regexp.MustCompile(`(?i)h264|avc|x264`)
	reAtmos  = regexp.MustCompile(`(?i)atmos`)
	re51     = regexp.MustCompile(`(?i)\b5\.1\b`)
	re71     = regexp.MustCompile(`(?i)\b7\.1\b`)
	reMulti  = regexp.MustCompile(`(?i)multi`)
)

func (s *Src) Badges() []string {
	t := s.Title + " " + s.Name
	var b []string
	switch {
	case reHDR10p.MatchString(t):
		b = append(b, "HDR10+")
	case reHDR10.MatchString(t):
		b = append(b, "HDR10")
	case reHDR.MatchString(t):
		b = append(b, "HDR")
	}
	switch {
	case reHEVC.MatchString(t):
		b = append(b, "HEVC")
	case reAVC.MatchString(t):
		b = append(b, "H.264")
	}
	switch {
	case reAtmos.MatchString(t):
		b = append(b, "ATMOS")
	case re51.MatchString(t):
		b = append(b, "5.1")
	case re71.MatchString(t):
		b = append(b, "7.1")
	case reMulti.MatchString(t):
		b = append(b, "MULTI")
	}
	if sz := sizeText(ParseSizeGB(s.Name, s.Title)); sz != "" {
		b = append(b, sz)
	}
	if s.IsTorrent() && s.Seeders > 0 {
		b = append(b, fmt.Sprintf("%d seeders", s.Seeders))
	}
	return b
}
