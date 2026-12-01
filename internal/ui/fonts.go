package ui

import (
	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/text"
	"movio/internal/util"
	"os"
)

var (
	baseColl   []font.FontFace
	extraColl  []font.FontFace
	loadedFont = map[string]bool{}
)

// Fallback fonts per script (Windows system fonts). They load only when such text is actually shown,
// so memory stays low for Latin-only use.
var scriptFonts = []struct {
	name   string
	lo, hi rune
	files  []string
}{
	{"indic", 0x0900, 0x0DFF, []string{`C:\Windows\Fonts\Nirmala.ttc`}},
	{"ethiopic", 0x1200, 0x139F, []string{`C:\Windows\Fonts\Nirmala.ttc`}},
	{"thai", 0x0E00, 0x0EFF, []string{`C:\Windows\Fonts\LeelawUI.ttf`}},
	{"khmer", 0x1780, 0x19FF, []string{`C:\Windows\Fonts\LeelawUI.ttf`}},
	{"hangul", 0x1100, 0x11FF, []string{`C:\Windows\Fonts\malgun.ttf`}},
	{"hangul2", 0xAC00, 0xD7AF, []string{`C:\Windows\Fonts\malgun.ttf`}},
	{"cjk", 0x2E80, 0x9FFF, []string{`C:\Windows\Fonts\msyh.ttc`, `C:\Windows\Fonts\YuGothR.ttc`}},
	{"cjkfull", 0xFF00, 0xFFEF, []string{`C:\Windows\Fonts\msyh.ttc`}},
	{"symbols", 0x2190, 0x2BFF, []string{`C:\Windows\Fonts\seguisym.ttf`}},
	{"emoji", 0x1F000, 0x1FAFF, []string{`C:\Windows\Fonts\seguiemj.ttf`}},
	{"dingbats", 0x2600, 0x27BF, []string{`C:\Windows\Fonts\seguiemj.ttf`, `C:\Windows\Fonts\seguisym.ttf`}},
	{"cherokee", 0x13A0, 0x13FF, []string{`C:\Windows\Fonts\gadugi.ttf`}},
}

// ensureFonts loads fallback fonts the first time text needs them, then rebuilds the shaper.
func (a *App) ensureFonts(s string) {
	changed := false
	for _, r := range s {
		if r < 0x0590 {
			continue
		}
		for _, sf := range scriptFonts {
			if r < sf.lo || r > sf.hi || loadedFont[sf.name] {
				continue
			}
			loadedFont[sf.name] = true
			for _, f := range sf.files {
				if loadedFont[f] {
					continue
				}
				loadedFont[f] = true
				b, err := os.ReadFile(f)
				if err != nil {
					continue
				}
				if faces, err := opentype.ParseCollection(b); err == nil {
					extraColl = append(extraColl, faces...)
					for _, ff := range faces { // bold text must find these glyphs too (the files only have a regular weight)
						ff.Font.Weight = font.Bold
						extraColl = append(extraColl, ff)
					}
					changed = true
				}
			}
		}
	}
	if changed {
		all := append(append([]font.FontFace(nil), baseColl...), extraColl...)
		a.th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(all))
		util.Dbg("fallback fonts loaded")
		a.inv() // redraw so text shaped before the font arrived is drawn again
	}
}
