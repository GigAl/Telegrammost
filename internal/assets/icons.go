package assets

import (
	"encoding/binary"
	"fmt"
)

// IconFrame selects the closest PNG/DIB ICO entry without decoding the image.
func IconFrame(size int) ([]byte, error) {
	b, err := Files.ReadFile("web/app.ico")
	if err != nil {
		return nil, err
	}
	if len(b) < 6 || binary.LittleEndian.Uint16(b[2:4]) != 1 {
		return nil, fmt.Errorf("invalid icon")
	}
	count := int(binary.LittleEndian.Uint16(b[4:6]))
	if count > (len(b)-6)/16 {
		return nil, fmt.Errorf("invalid icon table")
	}
	best, score := -1, 1<<30
	for i := 0; i < count; i++ {
		n := int(b[6+i*16])
		if n == 0 {
			n = 256
		}
		difference := n - size
		if difference < 0 {
			difference = -difference + 256
		}
		if difference < score {
			best, score = i, difference
		}
	}
	if best < 0 {
		return nil, fmt.Errorf("empty icon")
	}
	entry := b[6+best*16 : 22+best*16]
	length, offset := uint64(binary.LittleEndian.Uint32(entry[8:12])), uint64(binary.LittleEndian.Uint32(entry[12:16]))
	if offset+length > uint64(len(b)) {
		return nil, fmt.Errorf("invalid icon frame")
	}
	return b[offset : offset+length], nil
}
