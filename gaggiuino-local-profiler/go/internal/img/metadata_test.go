package img

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"os"
	"strings"
	"testing"
)

const gps = "GPS-52.5200N"

func pngChunk(kind, data string) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	b = append(b, kind+data...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE([]byte(kind+data)))
}

func webpChunk(kind, data string) []byte {
	b := binary.LittleEndian.AppendUint32([]byte(kind), uint32(len(data)))
	b = append(b, data...)
	if len(data)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

func webpFile(chunks ...[]byte) []byte {
	body := append([]byte("WEBP"), bytes.Join(chunks, nil)...)
	return append(binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body))), body...)
}

func TestStripMetadata_PNG(t *testing.T) {
	clean := encodePNG(t, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	const ihdrEnd = 8 + 25
	dirty := bytes.Join([][]byte{clean[:ihdrEnd], pngChunk("eXIf", gps), pngChunk("tEXt", gps), clean[ihdrEnd:], []byte(gps)}, nil)
	got, ok := stripMetadata(dirty, "png")
	if !ok || !bytes.Equal(got, clean) {
		t.Errorf("ok = %v, stripped PNG differs from the clean one", ok)
	}
	if _, ok := stripMetadata(dirty[:ihdrEnd+30], "png"); ok {
		t.Error("a truncated PNG with metadata was accepted")
	}
	if got, ok := stripMetadata(clean[:len(clean)-6], "png"); !ok || !bytes.Equal(got, clean[:len(clean)-6]) {
		t.Error("a truncated PNG without metadata was not kept as it is")
	}
}

func TestStripMetadata_WebP(t *testing.T) {
	dirty := webpFile(webpChunk("VP8X", "\x1c"+strings.Repeat("\x00", 9)), webpChunk("VP8L", "abc"), webpChunk("EXIF", gps), webpChunk("XMP ", gps))
	want := webpFile(webpChunk("VP8X", "\x10"+strings.Repeat("\x00", 9)), webpChunk("VP8L", "abc"))
	got, ok := stripMetadata(dirty, "webp")
	if !ok || !bytes.Equal(got, want) {
		t.Errorf("ok = %v, got %q, want %q", ok, got, want)
	}
	if _, ok := stripMetadata(dirty[:len(dirty)-3], "webp"); ok {
		t.Error("a truncated WebP was accepted")
	}
}

// Over the decode cap the original bytes are stored, still without metadata.
func TestSave_RawFallbackStripsPNGMetadata(t *testing.T) {
	huge := hugePNG(20000, 20000)
	const ihdrEnd = 8 + 25
	data := bytes.Join([][]byte{huge[:ihdrEnd], pngChunk("eXIf", gps), huge[ihdrEnd:], pngChunk("IEND", "")}, nil)
	dir := t.TempDir()
	ext, ok := Save(dir, "", 1, data, "image/png", ModeUpload)
	if !ok {
		t.Fatal("Save rejected the image")
	}
	stored, err := os.ReadFile(Path(dir, 1, ext, ""))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stored, []byte(gps)) {
		t.Error("the stored image still holds its EXIF data")
	}
}
