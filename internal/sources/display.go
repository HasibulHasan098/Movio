package sources

import (
	"fmt"
	"movio/internal/util"
	"regexp"
	"strings"
)

// Emoji are kept (the UI draws them with Segoe UI Emoji). Only invisible joiners/selectors, skin-tone
// modifiers and regional-indicator flags, which the font would show as stray boxes or letters, are removed.
var emojiRe = regexp.MustCompile(`[\x{FE0F}\x{200D}\x{1F1E6}-\x{1F1FF}\x{1F3FB}-\x{1F3FF}]`)

func Plain(s string) string {
	s = emojiRe.ReplaceAllString(s, "")
	return strings.TrimSpace(regexp.MustCompile(`\s{2,}`).ReplaceAllString(s, " "))
}

var reLangTag = regexp.MustCompile(`\[([^\]]{2,20})\]`)

// Language is the audio language a provider put in brackets in the stream name ("Castle [Hindi] - 720P"), if any.
func (s *Src) Language() string {
	if m := reLangTag.FindStringSubmatch(s.Name); m != nil {
		t := strings.TrimSpace(m[1])
		if reMultiTag.MatchString(t) {
			return "Multi"
		}
		return t
	}
	if reMultiTitle.MatchString(s.Name + " " + s.Title) {
		return "Multi"
	}
	return ""
}

// a bracket tag that lists several languages ("Hindi + English", "Hindi, Tamil"), or says multi/dual audio, is shown
// as [Multi]: the audio selector in the player picks the track.
var reMultiTag = regexp.MustCompile(`(?i)multi|dual|\+|,|/|&|\band\b|\s-\s`)
var reMultiTitle = regexp.MustCompile(`(?i)\b(multi|dual)[ ._-]?(audio|lang|language)s?\b`)

var reBracket = regexp.MustCompile(`\s*\[[^\]]*\]`)
var reQualTag = regexp.MustCompile(`(?i)^\s*\[\s*(\d{3,4}p|[248]k|hdr|dv|hevc|\d+(\.\d+)?\s*(gb|mb))`)

// StripLangTags removes the language tags ([HIN], [MULTI] [DEU · ENG]) from a description; the name carries [Multi]
// and the audio selector the languages. Quality tags such as [1080p] stay.
func StripLangTags(t string) string {
	return reBracket.ReplaceAllStringFunc(t, func(m string) string {
		if reQualTag.MatchString(m) {
			return m
		}
		return ""
	})
}

func (s *Src) DisplayName() string {
	n := util.FirstNonEmpty(Plain(util.FirstNonEmpty(s.Source, util.FirstNonEmpty(s.Name, s.Repo))), "Source")
	if l := s.Language(); l != "" {
		n += " [" + l + "]"
	}
	return n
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
