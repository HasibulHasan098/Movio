package main

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }

func dataDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	d := filepath.Join(base, "Movio")
	os.MkdirAll(d, 0o755)
	return d
}

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36"

var httpClient = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	ResponseHeaderTimeout: 30 * time.Second,
	MaxIdleConnsPerHost:   8,
	IdleConnTimeout:       60 * time.Second,
}}

func dbg(msg string) {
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
func openURL(u string) {
	exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
}

var dbgOn = os.Getenv("MOVIO_LOG") != ""
