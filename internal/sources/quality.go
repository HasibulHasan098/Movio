package sources

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	reH4k   = regexp.MustCompile(`(?i)4k|2160|uhd`)
	reH2k   = regexp.MustCompile(`(?i)1440|2k|qhd`)
	reH1080 = regexp.MustCompile(`(?i)1080|fhd`)
	reH720  = regexp.MustCompile(`(?i)720|hd`)
	reH480  = regexp.MustCompile(`(?i)480|sd`)
	reHp    = regexp.MustCompile(`(?i)(\d{3,4})p`)
)

func parseResHeight(label string) int {
	s := strings.ToLower(label)
	switch {
	case reH4k.MatchString(s):
		return 2160
	case reH2k.MatchString(s):
		return 1440
	case reH1080.MatchString(s):
		return 1080
	case reH720.MatchString(s):
		return 720
	case reH480.MatchString(s):
		return 480
	case strings.Contains(s, "360"):
		return 360
	}
	if m := reHp.FindStringSubmatch(s); m != nil {
		return Atoi(m[1])
	}
	return 0
}

func HeightForPref(v string) int {
	s := strings.ToLower(v)
	switch {
	case strings.Contains(s, "4k") || strings.Contains(s, "2160"):
		return 2160
	case strings.Contains(s, "2k") || strings.Contains(s, "1440"):
		return 1440
	case strings.Contains(s, "720"):
		return 720
	case strings.Contains(s, "480"):
		return 480
	}
	return 1080
}

var reSize = regexp.MustCompile(`(?i)([\d.]+)\s*(gb|mb|tb|g|m|t)\b`)

func ParseSizeGB(vals ...string) float64 {
	for _, v := range vals {
		if m := reSize.FindStringSubmatch(v); m != nil {
			n, _ := strconv.ParseFloat(m[1], 64)
			u := strings.ToLower(m[2])
			switch {
			case strings.HasPrefix(u, "t"):
				return n * 1024
			case strings.HasPrefix(u, "m"):
				return n / 1024
			}
			if n > 0 {
				return n
			}
		}
	}
	return 0
}

func (x *Src) QualityPx() int {
	return parseResHeight(x.Quality)
}
