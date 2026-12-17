package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
)

// Windows resources: the icon, as a COFF object file (.syso) that the Go
// linker puts into the .exe. Layout of the .rsrc section: the resource
// directory tree (type → id → language), the data entries, then the data.

const (
	rtIcon      = 3
	rtGroupIcon = 14
	langNeutral = 0
)

type machine struct {
	id      uint16 // COFF machine type
	relType uint16 // relocation type for a section-relative address (ADDR32NB)
}

var machines = map[string]machine{
	"amd64": {0x8664, 3},
	"arm64": {0xaa64, 2},
	"386":   {0x14c, 7},
}

type resource struct {
	typ, id uint16
	data    []byte
}

// iconResources scales the icon to each size and returns the RT_ICON
// entries (PNG images) and the RT_GROUP_ICON that lists them.
func iconResources(icon image.Image, sizes []int) []resource {
	var res []resource
	var group bytes.Buffer
	binary.Write(&group, binary.LittleEndian, [3]uint16{0, 1, uint16(len(sizes))})
	for i, size := range sizes {
		var buf bytes.Buffer
		if err := png.Encode(&buf, scale(icon, size)); err != nil {
			panic(err)
		}
		id := uint16(i + 1)
		res = append(res, resource{rtIcon, id, buf.Bytes()})
		dim := uint8(size)
		if size >= 256 {
			dim = 0 // 0 means 256
		}
		group.Write([]byte{dim, dim, 0, 0})
		binary.Write(&group, binary.LittleEndian, struct {
			Planes, BitCount uint16
			BytesInRes       uint32
			ID               uint16
		}{1, 32, uint32(buf.Len()), id})
	}
	return append(res, resource{rtGroupIcon, 1, group.Bytes()})
}

// syso builds a COFF object holding the resources, for one architecture.
// Resources must be sorted by type, then id.
func syso(res []resource, m machine) []byte {
	le := binary.LittleEndian
	var sec bytes.Buffer
	put := func(v any) { binary.Write(&sec, le, v) }

	// Group by type.
	var types []uint16
	byType := map[uint16][]resource{}
	for _, r := range res {
		if len(byType[r.typ]) == 0 {
			types = append(types, r.typ)
		}
		byType[r.typ] = append(byType[r.typ], r)
	}

	dirSize := func(entries int) int { return 16 + 8*entries }
	// Offsets of each part of the tree.
	rootSize := dirSize(len(types))
	typeDirs := map[uint16]int{}
	off := rootSize
	for _, t := range types {
		typeDirs[t] = off
		off += dirSize(len(byType[t]))
	}
	idDirs := make([]int, len(res))
	for i := range res {
		idDirs[i] = off
		off += dirSize(1)
	}
	dataEntries := make([]int, len(res))
	for i := range res {
		dataEntries[i] = off
		off += 16
	}
	dataOffs := make([]int, len(res))
	for i, r := range res {
		off = (off + 7) &^ 7
		dataOffs[i] = off
		off += len(r.data)
	}

	dir := func(n int) {
		put(struct {
			Char, Time               uint32
			Major, Minor, Named, IDs uint16
		}{0, 0, 0, 0, 0, uint16(n)})
	}
	const subdir = 0x80000000
	dir(len(types))
	for _, t := range types {
		put([2]uint32{uint32(t), subdir | uint32(typeDirs[t])})
	}
	i := 0
	for _, t := range types {
		dir(len(byType[t]))
		for range byType[t] {
			put([2]uint32{uint32(res[i].id), subdir | uint32(idDirs[i])})
			i++
		}
	}
	for i := range res {
		dir(1)
		put([2]uint32{langNeutral, uint32(dataEntries[i])})
	}
	var relocs []uint32
	for i, r := range res {
		relocs = append(relocs, uint32(sec.Len())) // OffsetToData needs relocating
		put([4]uint32{uint32(dataOffs[i]), uint32(len(r.data)), 0, 0})
	}
	for i, r := range res {
		for sec.Len() < dataOffs[i] {
			sec.WriteByte(0)
		}
		sec.Write(r.data)
	}

	// The object file: header, one section, its data, relocations, one
	// symbol (the section) and an empty string table.
	var out bytes.Buffer
	w := func(v any) { binary.Write(&out, le, v) }
	const headerSize, sectionHeaderSize = 20, 40
	rawPtr := headerSize + sectionHeaderSize
	relocPtr := rawPtr + sec.Len()
	symPtr := relocPtr + 10*len(relocs)
	w(struct {
		Machine, Sections   uint16
		Time, SymPtr, Syms  uint32
		OptSize, Characters uint16
	}{m.id, 1, 0, uint32(symPtr), 1, 0, 0})
	w(struct {
		Name                                    [8]byte
		VSize, VAddr, RawSize, RawPtr, RelocPtr uint32
		LinePtr                                 uint32
		Relocs, Lines                           uint16
		Characteristics                         uint32
	}{[8]byte{'.', 'r', 's', 'r', 'c'}, 0, 0, uint32(sec.Len()), uint32(rawPtr), uint32(relocPtr), 0,
		uint16(len(relocs)), 0, 0x40000040}) // initialized data, readable
	out.Write(sec.Bytes())
	for _, r := range relocs {
		w(struct {
			Addr, Sym uint32
			Type      uint16
		}{r, 0, m.relType})
	}
	w(struct {
		Name    [8]byte
		Value   uint32
		Section int16
		Type    uint16
		Class   uint8
		Aux     uint8
	}{[8]byte{'.', 'r', 's', 'r', 'c'}, 0, 1, 0, 3, 0}) // static
	w(uint32(4)) // string table size
	return out.Bytes()
}
