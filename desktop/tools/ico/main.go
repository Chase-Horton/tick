// Command ico packs PNG files into one .ico, each as a PNG-compressed entry.
// Usage: go run ./tools/ico out.ico 16.png 32.png 48.png 256.png
package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"log"
	"os"
)

func main() {
	if len(os.Args) < 3 {
		log.Fatal("usage: ico out.ico in.png...")
	}
	var imgs [][]byte
	var sizes []int
	for _, p := range os.Args[2:] {
		b, err := os.ReadFile(p)
		if err != nil {
			log.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			log.Fatal(p, err)
		}
		imgs = append(imgs, b)
		sizes = append(sizes, cfg.Width)
	}
	var out bytes.Buffer
	binary.Write(&out, binary.LittleEndian, [3]uint16{0, 1, uint16(len(imgs))})
	offset := 6 + 16*len(imgs)
	for i, b := range imgs {
		dim := byte(sizes[i])
		if sizes[i] >= 256 {
			dim = 0
		}
		out.Write([]byte{dim, dim, 0, 0})
		binary.Write(&out, binary.LittleEndian, []uint16{1, 32})
		binary.Write(&out, binary.LittleEndian, []uint32{uint32(len(b)), uint32(offset)})
		offset += len(b)
	}
	for _, b := range imgs {
		out.Write(b)
	}
	if err := os.WriteFile(os.Args[1], out.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}
