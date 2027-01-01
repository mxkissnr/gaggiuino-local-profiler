package img

import (
	"bytes"
	"encoding/binary"
)

// stripMetadata removes embedded metadata (EXIF with its GPS position, XMP,
// text) from an image without decoding it. ok is false when the container
// cannot be parsed and may hold metadata: always for a JPEG, for a PNG or WebP
// only when a metadata chunk name occurs in it. Other formats are returned
// unchanged.
func stripMetadata(data []byte, ext string) (stripped []byte, ok bool) {
	var markers []string
	switch ext {
	case "jpg":
		return stripJPEGMetadata(data)
	case "png":
		stripped, ok = stripPNGMetadata(data)
		markers = []string{"eXIf", "tEXt", "zTXt", "iTXt"}
	case "webp":
		stripped, ok = stripWebPMetadata(data)
		markers = []string{"EXIF", "XMP "}
	default:
		return data, true
	}
	if ok {
		return stripped, true
	}
	for _, marker := range markers {
		if bytes.Contains(data, []byte(marker)) {
			return nil, false
		}
	}
	return data, true
}

// stripPNGMetadata drops the eXIf, text and time chunks and anything after
// IEND. The remaining chunks keep their bytes, so their checksums stay valid.
func stripPNGMetadata(data []byte) ([]byte, bool) {
	const signature = "\x89PNG\r\n\x1a\n"
	if !bytes.HasPrefix(data, []byte(signature)) {
		return nil, false
	}
	out := append(make([]byte, 0, len(data)), signature...)
	for rest := data[len(signature):]; len(rest) >= 12; {
		size := uint64(binary.BigEndian.Uint32(rest)) + 12 // length, type, checksum
		if size > uint64(len(rest)) {
			return nil, false
		}
		kind := string(rest[4:8])
		switch kind {
		case "eXIf", "tEXt", "zTXt", "iTXt", "tIME":
		default:
			out = append(out, rest[:size]...)
		}
		if kind == "IEND" {
			return out, true
		}
		rest = rest[size:]
	}
	return nil, false
}

// stripWebPMetadata drops the EXIF and XMP chunks, clears their flags in the
// VP8X header and rewrites the RIFF size.
func stripWebPMetadata(data []byte) ([]byte, bool) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil, false
	}
	end := uint64(binary.LittleEndian.Uint32(data[4:])) + 8
	if end < 12 || end > uint64(len(data)) {
		return nil, false
	}
	out := append(make([]byte, 0, len(data)), data[:12]...)
	for rest := data[12:end]; len(rest) > 0; {
		if len(rest) < 8 {
			return nil, false
		}
		payload := uint64(binary.LittleEndian.Uint32(rest[4:]))
		size := 8 + payload + payload%2
		if size > uint64(len(rest)) {
			return nil, false
		}
		switch string(rest[:4]) {
		case "EXIF", "XMP ":
		case "VP8X":
			if payload < 10 {
				return nil, false
			}
			start := len(out)
			out = append(out, rest[:size]...)
			out[start+8] &^= 0x08 | 0x04
		default:
			out = append(out, rest[:size]...)
		}
		rest = rest[size:]
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out, true
}
