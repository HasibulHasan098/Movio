// Package util holds small shared helpers: logging, HTTP client, data directory, version.
package util

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func BytesReader(b []byte) io.Reader { return bytes.NewReader(b) }

// DataDirBase lets a platform (Android) choose the folder for saved data.
var DataDirBase func() string

func DataDir() string {
	base, err := os.UserConfigDir()
	if DataDirBase != nil {
		base, err = DataDirBase(), nil
	}
	if err != nil {
		base = os.TempDir()
	}
	d := filepath.Join(base, "Movio")
	os.MkdirAll(d, 0o755)
	return d
}

const UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36"

var HttpClient = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           DialContext,
	ForceAttemptHTTP2:     true,
	ResponseHeaderTimeout: 30 * time.Second,
	MaxIdleConnsPerHost:   8,
	IdleConnTimeout:       60 * time.Second,
}}

func Dbg(msg string) {
	if os.Getenv("MOVIO_LOG") == "" {
		return
	}
	f, err := os.OpenFile(os.Getenv("MOVIO_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		f.WriteString(time.Now().Format("15:04:05 ") + msg + "\n")
		f.Close()
	}
}

// openURL opens a link in the default browser / handler.
func OpenURL(u string) {
	exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
}

var DbgOn = os.Getenv("MOVIO_LOG") != ""

// version is stamped at build time (-ldflags "-X main.version=...").
var Version = "3.3.2"

func FilterEmpty(s ...string) []string {
	var o []string
	for _, x := range s {
		if x != "" {
			o = append(o, x)
		}
	}
	return o
}

func MinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func FirstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// netSem caps how many metadata/script requests run at the same time, so a burst (search, home rows,
// provider scripts) cannot flood the connection and make everything slow.
var netSem = make(chan struct{}, 10)

func NetAcquire() { netSem <- struct{}{} }
func NetRelease() { <-netSem }
