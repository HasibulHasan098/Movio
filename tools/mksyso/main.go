// mksyso turns an .ico (PNG entries) into a Windows COFF resource object (.syso) so the exe carries its icon.
package main

import (
	"bytes"
	"encoding/binary"
	"os"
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

	// layout: root dir -> per-type dirs -> per-id dirs (lang) -> data entries -> data
	types := []uint16{3, 14}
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
