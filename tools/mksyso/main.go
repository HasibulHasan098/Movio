// mksyso turns an .ico (PNG entries) into a Windows COFF resource object (.syso) so the exe carries its icon.
package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"strconv"
	"strings"
)

type blob struct {
	typ, id uint16
	data    []byte
}

func main() {
	ico, _ := os.ReadFile(os.Args[1])
	n := int(binary.LittleEndian.Uint16(ico[4:]))
	var blobs []blob
	var grp bytes.Buffer
	binary.Write(&grp, binary.LittleEndian, [3]uint16{0, 1, uint16(n)})
	for i := 0; i < n; i++ {
		e := ico[6+16*i:]
		size := binary.LittleEndian.Uint32(e[8:])
		off := binary.LittleEndian.Uint32(e[12:])
		blobs = append(blobs, blob{3, uint16(i + 1), ico[off : off+size]})
		grp.Write([]byte{e[0], e[1], 0, 0, 1, 0, 32, 0})
		binary.Write(&grp, binary.LittleEndian, size)
		binary.Write(&grp, binary.LittleEndian, uint16(i+1))
	}
	blobs = append(blobs, blob{14, 1, grp.Bytes()})
	// optional: mksyso <ico> <out> <version> <description>  adds the Windows version info + manifest, so
	// launchers (Start, Raycast, Task Manager) show a real app name instead of "Movio.exe".
	if len(os.Args) >= 5 {
		blobs = append(blobs, blob{16, 1, versionInfo(os.Args[3], os.Args[4])}, blob{24, 1, []byte(manifest)})
	}

	// layout: root dir -> per-type dirs -> per-id dirs (lang) -> data entries -> data
	types := []uint16{3, 14}
	if len(os.Args) >= 5 {
		types = append(types, 16, 24)
	}
	var sec bytes.Buffer
	type rel struct{ at uint32 }
	var rels []rel
	dirSize := func(n int) int { return 16 + 8*n }
	idsOf := func(t uint16) []blob {
		var o []blob
		for _, b := range blobs {
			if b.typ == t {
				o = append(o, b)
			}
		}
		return o
	}
	// compute offsets
	rootSz := dirSize(len(types))
	typeOff := map[uint16]int{}
	off := rootSz
	for _, t := range types {
		typeOff[t] = off
		off += dirSize(len(idsOf(t)))
	}
	langOff := map[[2]uint16]int{}
	for _, t := range types {
		for _, b := range idsOf(t) {
			langOff[[2]uint16{t, b.id}] = off
			off += dirSize(1)
		}
	}
	entOff := map[[2]uint16]int{}
	for _, t := range types {
		for _, b := range idsOf(t) {
			entOff[[2]uint16{t, b.id}] = off
			off += 16
		}
	}
	dataOff := map[[2]uint16]int{}
	for _, t := range types {
		for _, b := range idsOf(t) {
			dataOff[[2]uint16{t, b.id}] = off
			off += (len(b.data) + 3) &^ 3
		}
	}
	dirHdr := func(n int) {
		binary.Write(&sec, binary.LittleEndian, [3]uint32{0, 0, 0})
		binary.Write(&sec, binary.LittleEndian, [2]uint16{0, uint16(n)})
	}
	dirHdr(len(types))
	for _, t := range types {
		binary.Write(&sec, binary.LittleEndian, [2]uint32{uint32(t), 0x80000000 | uint32(typeOff[t])})
	}
	for _, t := range types {
		l := idsOf(t)
		dirHdr(len(l))
		for _, b := range l {
			binary.Write(&sec, binary.LittleEndian, [2]uint32{uint32(b.id), 0x80000000 | uint32(langOff[[2]uint16{t, b.id}])})
		}
	}
	for _, t := range types {
		for _, b := range idsOf(t) {
			dirHdr(1)
			binary.Write(&sec, binary.LittleEndian, [2]uint32{0x409, uint32(entOff[[2]uint16{t, b.id}])})
		}
	}
	for _, t := range types {
		for _, b := range idsOf(t) {
			rels = append(rels, rel{uint32(sec.Len())})
			binary.Write(&sec, binary.LittleEndian, [4]uint32{uint32(dataOff[[2]uint16{t, b.id}]), uint32(len(b.data)), 0, 0})
		}
	}
	for _, t := range types {
		for _, b := range idsOf(t) {
			sec.Write(b.data)
			for sec.Len()%4 != 0 {
				sec.WriteByte(0)
			}
		}
	}
	var out bytes.Buffer
	rawLen := sec.Len()
	relOff := 20 + 40 + rawLen
	symOff := relOff + 10*len(rels)
	binary.Write(&out, binary.LittleEndian, struct {
		Machine, NSec         uint16
		Time, SymPtr, NSyms   uint32
		OptSize, Characterist uint16
	}{0x8664, 1, 0, uint32(symOff), 1, 0, 0})
	out.Write([]byte(".rsrc\x00\x00\x00"))
	binary.Write(&out, binary.LittleEndian, struct {
		VSize, VAddr, RawSize, RawPtr, RelPtr, LinePtr uint32
		NRel, NLine                                    uint16
		Chars                                          uint32
	}{0, 0, uint32(rawLen), 60, uint32(relOff), 0, uint16(len(rels)), 0, 0x40000040})
	out.Write(sec.Bytes())
	for _, r := range rels {
		binary.Write(&out, binary.LittleEndian, struct {
			Addr, Sym uint32
			Type      uint16
		}{r.at, 0, 3}) // IMAGE_REL_AMD64_ADDR32NB against section symbol
	}
	out.Write([]byte(".rsrc\x00\x00\x00"))
	binary.Write(&out, binary.LittleEndian, struct {
		Value   uint32
		Section int16
		Type    uint16
		Class   uint8
		Aux     uint8
	}{0, 1, 0, 3, 0})
	binary.Write(&out, binary.LittleEndian, uint32(4))
	os.WriteFile(os.Args[2], out.Bytes(), 0o644)
}

const manifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="Movio.Movio" version="1.0.0.0"/>
  <description>Movio</description>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application>
    <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
  </application></compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings>
    <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
    <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
  </windowsSettings></application>
</assembly>`

func u16(s string) []byte {
	var b bytes.Buffer
	for _, r := range s {
		binary.Write(&b, binary.LittleEndian, uint16(r))
	}
	binary.Write(&b, binary.LittleEndian, uint16(0))
	return b.Bytes()
}

func pad4(b *bytes.Buffer) {
	for b.Len()%4 != 0 {
		b.WriteByte(0)
	}
}

// vnode builds one VS_VERSIONINFO node: wLength, wValueLength, wType, key, value, children.
func vnode(key string, text bool, valLen int, value, children []byte) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, [3]uint16{0, uint16(valLen), 0})
	if text {
		b.Bytes()[4] = 1
	}
	b.Write(u16(key))
	pad4(&b)
	b.Write(value)
	pad4(&b)
	b.Write(children)
	out := b.Bytes()
	binary.LittleEndian.PutUint16(out[0:], uint16(len(out)))
	return out
}

func versionInfo(ver, desc string) []byte {
	var a, b, c, d uint16
	fmtScan(ver, &a, &b, &c, &d)
	ms, ls := uint32(a)<<16|uint32(b), uint32(c)<<16|uint32(d)
	var fixed bytes.Buffer
	binary.Write(&fixed, binary.LittleEndian, []uint32{0xFEEF04BD, 0x00010000, ms, ls, ms, ls, 0x3F, 0, 0x40004, 1, 0, 0, 0})
	strs := [][2]string{
		{"CompanyName", "Hasibul Hasan"},
		{"FileDescription", desc},
		{"FileVersion", ver},
		{"InternalName", "Movio"},
		{"LegalCopyright", "Copyright (c) Hasibul Hasan"},
		{"OriginalFilename", "Movio.exe"},
		{"ProductName", "Movio"},
		{"ProductVersion", ver},
	}
	var tbl bytes.Buffer
	for _, kv := range strs {
		v := u16(kv[1])
		tbl.Write(vnode(kv[0], true, len(v)/2, v, nil))
		pad4(&tbl)
	}
	stringTable := vnode("040904B0", true, 0, nil, tbl.Bytes())
	sfi := vnode("StringFileInfo", true, 0, nil, stringTable)
	var tr bytes.Buffer
	binary.Write(&tr, binary.LittleEndian, [2]uint16{0x0409, 0x04B0})
	vr := vnode("Translation", false, 4, tr.Bytes(), nil)
	vfi := vnode("VarFileInfo", true, 0, nil, vr)
	var kids bytes.Buffer
	kids.Write(sfi)
	pad4(&kids)
	kids.Write(vfi)
	return vnode("VS_VERSION_INFO", false, fixed.Len(), fixed.Bytes(), kids.Bytes())
}

func fmtScan(v string, p ...*uint16) {
	parts := strings.Split(v, ".")
	for i := range p {
		if i < len(parts) {
			n, _ := strconv.Atoi(parts[i])
			*p[i] = uint16(n)
		}
	}
}
