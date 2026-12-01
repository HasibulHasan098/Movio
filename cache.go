package main

// Torrent cache policy:
//   - pieces are stored on disk in %TEMP%\movio-cache while you watch;
//   - when the cache reaches cacheCap (1 GB) the oldest, already-watched pieces are deleted (disk space
//     is released with an NTFS sparse "zero data" call) and the next pieces are stored again;
//   - everything is removed when playback stops, when the app closes, and at the next start (crash leftovers).

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	g "github.com/anacrolix/generics"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/storage"
)

var (
	cacheDir       = filepath.Join(os.TempDir(), "movio-cache")
	cacheCap int64 = 1 << 30
)

func init() {
	if v, _ := strconv.Atoi(os.Getenv("MOVIO_CACHE_MB")); v > 0 { // dev/test override
		cacheCap = int64(v) << 20
	}
}

func newCacheStorage() storage.ClientImpl {
	return storage.NewFileOpts(storage.NewFileClientOpts{
		ClientBaseDir:   cacheDir,
		PieceCompletion: storage.NewMapPieceCompletion(), // in memory: nothing persists between runs
		UsePartFiles:    g.Some(false),
		DisableMmap:     true, // plain file I/O so we can safely release old ranges
	})
}

// purgeCache removes all cached torrent data (retries: files can stay locked for a moment).
func purgeCache() {
	for i := 0; i < 12; i++ {
		if err := os.RemoveAll(cacheDir); err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// ---------- playhead tracking ----------

type posReader struct {
	torrent.Reader
	pos *atomic.Int64
}

func (p *posReader) Read(b []byte) (int, error) {
	n, err := p.Reader.Read(b)
	p.pos.Add(int64(n))
	return n, err
}

func (p *posReader) Seek(off int64, whence int) (int64, error) {
	n, err := p.Reader.Seek(off, whence)
	if err == nil {
		p.pos.Store(n)
	}
	return n, err
}

// ---------- rolling eviction ----------

type janitor struct {
	t    *torrent.Torrent
	f    *torrent.File
	pos  *atomic.Int64
	stop chan struct{}
	once sync.Once
	path string
}

func startJanitor(t *torrent.Torrent, f *torrent.File, pos *atomic.Int64) *janitor {
	j := &janitor{t: t, f: f, pos: pos, stop: make(chan struct{})}
	go func() {
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-j.stop:
				return
			case <-tick.C:
				j.sweep()
			}
		}
	}()
	return j
}

func (j *janitor) halt() { j.once.Do(func() { close(j.stop) }) }

// sweep keeps the stored size of the playing file at or under cacheCap.
func (j *janitor) sweep() {
	info := j.t.Info()
	if info == nil {
		return
	}
	pl := info.PieceLength
	first, end := j.f.BeginPieceIndex(), j.f.EndPieceIndex()
	var done int64
	var complete []int
	for i := first; i < end; i++ {
		if j.t.Piece(i).State().Complete {
			done += info.Piece(i).Length()
			complete = append(complete, i)
		}
	}
	if done <= cacheCap {
		return
	}
	target := cacheCap * 85 / 100 // hysteresis: free a chunk, then store again
	play := int((j.f.Offset() + j.pos.Load()) / pl)
	keepBack := int((8<<20)/pl) + 2 // always keep a few pieces behind the playhead
	// 1) oldest already-watched pieces first
	for _, i := range complete {
		if done <= target || i >= play-keepBack {
			break
		}
		done -= j.evict(i, pl)
	}
	// 2) still too big (you jumped back): drop the far end ahead of the playhead
	if done > target {
		farthest := play + int((256<<20)/pl)
		for k := len(complete) - 1; k >= 0 && done > target; k-- {
			if i := complete[k]; i > farthest {
				done -= j.evict(i, pl)
			}
		}
	}
}

func (j *janitor) evict(i int, pl int64) int64 {
	p := j.t.Piece(i)
	n := j.t.Info().Piece(i).Length()
	if err := p.Storage().MarkNotComplete(); err != nil {
		return 0
	}
	p.UpdateCompletion()
	if j.path == "" {
		j.path = findCacheFile(filepath.Base(j.f.Path()))
		if j.path == "" {
			dbg("cache file not found for " + j.f.Path())
		}
	}
	if j.path != "" {
		off := int64(i)*pl - j.f.Offset()
		length := n
		if off < 0 {
			length += off
			off = 0
		}
		if off+length > j.f.Length() {
			length = j.f.Length() - off
		}
		if length > 0 {
			releaseRange(j.path, off, length)
			dbg(fmt.Sprintf("evict piece %d off=%d len=%d file=%s", i, off, length, filepath.Base(j.path)))
		}
	}
	return n
}

func findCacheFile(base string) string {
	var found string
	filepath.Walk(cacheDir, func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() && fi.Name() == base {
			found = p
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// releaseRange deallocates [off, off+n) of a file so the disk space is actually freed (NTFS sparse files).
func releaseRange(path string, off, n int64) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return
	}
	defer f.Close()
	h := syscall.Handle(f.Fd())
	var ret uint32
	const fsctlSetSparse, fsctlSetZeroData = 0x900C4, 0x980C8
	syscall.DeviceIoControl(h, fsctlSetSparse, nil, 0, nil, 0, &ret, nil)
	zero := struct{ From, To int64 }{off, off + n}
	syscall.DeviceIoControl(h, fsctlSetZeroData, (*byte)(unsafe.Pointer(&zero)), 16, nil, 0, &ret, nil)
}

// cacheBytesOnDisk is the real (allocated) size of the cache folder, for logging/tests.
func cacheBytesOnDisk() int64 {
	var total int64
	filepath.Walk(cacheDir, func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			total += allocatedSize(p, fi.Size())
		}
		return nil
	})
	return total
}

var pGetCompressedFileSize = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCompressedFileSizeW")

// allocatedSize returns the on-disk size (sparse holes excluded).
func allocatedSize(path string, fallback int64) int64 {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return fallback
	}
	var hi uint32
	lo, _, _ := pGetCompressedFileSize.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&hi)))
	if lo == 0xFFFFFFFF {
		return fallback
	}
	return int64(hi)<<32 | int64(uint32(lo))
}
