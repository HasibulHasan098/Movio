package ui

import (
	"fmt"
	"gioui.org/layout"
	"image"
	"io"
	"movio/internal/p2p"
	"movio/internal/util"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const updateRepo = "HasibulHasan098/Movio"

type updateState struct {
	mu    sync.Mutex
	stage int // 0 none, 1 available, 2 downloading, 3 installing, 4 failed
	tag   string
	url   string
	pct   int
	err   string
}

func verParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, _ := strconv.Atoi(strings.TrimFunc(p, func(r rune) bool { return r < '0' || r > '9' }))
		out = append(out, n)
	}
	return out
}

func newerVersion(remote, local string) bool {
	r, l := verParts(remote), verParts(local)
	for i := 0; i < len(r) || i < len(l); i++ {
		var a, b int
		if i < len(r) {
			a = r[i]
		}
		if i < len(l) {
			b = l[i]
		}
		if a != b {
			return a > b
		}
	}
	return false
}

// checkUpdate runs once at launch, in the background.
func (a *App) checkUpdate() {
	time.Sleep(3 * time.Second) // let the first screen load first
	a.checkUpdateNow(false)
}

// checkUpdateNow asks GitHub for the latest release. When the person asked for it (the Settings button) the answer
// is also shown as a message.
func (a *App) checkUpdateNow(manual bool) {
	say := func(s string) {
		if manual {
			a.toast(s)
		}
	}
	cur := util.Version
	if v := os.Getenv("MOVIO_FAKEVER"); v != "" { // dev: pretend to be an older build
		cur = v
	}
	// The releases page redirects to the newest tag. Unlike api.github.com it has no 60-requests-an-hour limit per
	// address (which answers 403 on shared networks and VPNs), and the installer's file name is predictable.
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest("GET", "https://github.com/"+updateRepo+"/releases/latest", nil)
	req.Header.Set("User-Agent", "Movio-updater")
	resp, err := client.Do(req)
	if err != nil {
		util.Dbg("update check: " + err.Error())
		say("Couldn't reach GitHub. Check your connection.")
		return
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	tag := loc[strings.LastIndex(loc, "/")+1:]
	if resp.StatusCode < 300 || resp.StatusCode > 399 || !strings.Contains(loc, "/releases/tag/") || tag == "" {
		util.Dbg(fmt.Sprintf("update check: HTTP %d %q", resp.StatusCode, loc))
		say(fmt.Sprintf("Update check failed (HTTP %d)", resp.StatusCode))
		return
	}
	if !newerVersion(tag, cur) {
		util.Dbg("update check: up to date (" + tag + ")")
		say("Movio " + cur + " is up to date")
		return
	}
	ver := strings.TrimPrefix(tag, "v")
	a.upd.mu.Lock()
	a.upd.stage, a.upd.tag = 1, ver
	a.upd.url = "https://github.com/" + updateRepo + "/releases/download/" + tag + "/Movio-Setup-" + ver + ".exe"
	a.upd.mu.Unlock()
	util.Dbg("update available: " + tag)
	say("Movio " + ver + " is available")
	a.inv()
}

func (a *App) startUpdate() {
	u := &a.upd
	u.mu.Lock()
	if u.stage != 1 && u.stage != 4 {
		u.mu.Unlock()
		return
	}
	u.stage, u.pct, u.err = 2, 0, ""
	url := u.url
	u.mu.Unlock()
	a.inv()
	go func() {
		fail := func(e error) {
			u.mu.Lock()
			u.stage, u.err = 4, e.Error()
			u.mu.Unlock()
			a.inv()
		}
		dir := filepath.Join(os.TempDir(), "Movio-Update")
		os.RemoveAll(dir)
		os.MkdirAll(dir, 0o755)
		setup := filepath.Join(dir, "Movio-Setup.exe")
		resp, err := (&http.Client{}).Get(url)
		if err != nil {
			fail(err)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			fail(fmt.Errorf("download failed (HTTP %d)", resp.StatusCode))
			return
		}
		f, err := os.Create(setup)
		if err != nil {
			fail(err)
			return
		}
		var got int64
		buf := make([]byte, 256<<10)
		last := time.Now()
		for {
			n, rerr := resp.Body.Read(buf)
			if n > 0 {
				if _, werr := f.Write(buf[:n]); werr != nil {
					f.Close()
					fail(werr)
					return
				}
				got += int64(n)
				if resp.ContentLength > 0 && time.Since(last) > 150*time.Millisecond {
					last = time.Now()
					u.mu.Lock()
					u.pct = int(got * 100 / resp.ContentLength)
					u.mu.Unlock()
					a.inv()
				}
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				f.Close()
				fail(rerr)
				return
			}
		}
		f.Close()
		if resp.ContentLength > 0 && got != resp.ContentLength {
			fail(fmt.Errorf("download incomplete"))
			return
		}
		u.mu.Lock()
		u.stage = 3
		u.mu.Unlock()
		a.inv()
		installed := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Movio", "Movio.exe")
		cmd := exec.Command("cmd")
		cmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow:    true,
			CreationFlags: 0x00000008 | 0x00000200, // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
			CmdLine:       fmt.Sprintf(`cmd /C ""%s" /S & start "" "%s""`, setup, installed),
		}
		if err := cmd.Start(); err != nil {
			fail(err)
			return
		}
		time.Sleep(400 * time.Millisecond)
		p2p.CloseTorrentClient()
		os.Exit(0) // the installer replaces Movio.exe and starts the new version
	}()
}

func (a *App) layoutUpdate(gtx C) {
	u := &a.upd
	u.mu.Lock()
	stage, tag, pct, errMsg := u.stage, u.tag, u.pct, u.err
	u.mu.Unlock()
	if stage == 0 {
		return
	}
	later := a.clk("updlater")
	now := a.clk("updnow")
	if stage == 1 || stage == 4 {
		if later.Clicked(gtx) {
			u.mu.Lock()
			u.stage = 0
			u.mu.Unlock()
			return
		}
		if now.Clicked(gtx) {
			a.startUpdate()
		}
	}
	var title, sub string
	switch stage {
	case 1:
		title, sub = "Update available", "Movio "+tag+" is ready to install."
	case 2:
		title, sub = "Downloading update…", fmt.Sprintf("%d%%", pct)
	case 3:
		title, sub = "Installing update…", "Movio will restart in a moment."
	case 4:
		title, sub = "Update failed", errMsg
	}
	layout.SE.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Max.X = dp(gtx, 380)
		return inset(gtx, 0, 0, 20, 20, func(gtx C) D {
			return wrap(gtx, cS1, dp(gtx, 26), func(gtx C) D {
				return inset(gtx, 22, 18, 22, 18, func(gtx C) D {
					kids := []layout.FlexChild{
						layout.Rigid(func(gtx C) D { return a.label(gtx, 16, cInk, title, true, 1) }),
						layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 4, 0, 0, func(gtx C) D { return a.label(gtx, 14, cMut, sub, false, 2) })
						}),
					}
					if stage == 1 || stage == 4 {
						kids = append(kids, layout.Rigid(func(gtx C) D {
							return inset(gtx, 0, 14, 0, 0, func(gtx C) D {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx C) D {
										return a.capsuleI(gtx, now, "refresh", map[bool]string{true: "Retry", false: "Update now"}[stage == 4], cInk, cBg, 40)
									}),
									layout.Rigid(func(gtx C) D { return D{Size: image.Pt(dp(gtx, 8), 1)} }),
									layout.Rigid(func(gtx C) D { return a.capsuleI(gtx, later, "close", "Later", cS2, cInk, 40) }))
							})
						}))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
				})
			})
		})
	})
}
