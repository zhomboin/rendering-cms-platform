package imaging

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestPNGAndWebPContainerBoundaries(t *testing.T) {
	png := encodePNG(t, 2, 2)
	webp := webpFile(webpChunk("VP8L", vp8LPayload(2, 2)))
	for _, tc := range []struct {
		format string
		image  []byte
		suffix []byte
	}{
		{TypePNG, png, pngChunk("eXIf", buildEXIFTIFF("2026:11:30 00:00:00"))},
		{TypeWebP, webp, webpChunk("EXIF", buildEXIFTIFF("2026:11:30 00:00:00"))},
	} {
		raw := append(bytes.Clone(tc.image), tc.suffix...)
		raw = append(raw, []byte("file footer")...)
		clean, changed, err := StripMetadata(raw, tc.format)
		if err != nil || !changed || !bytes.Equal(clean, tc.image) {
			t.Fatalf("%s trailing data: changed=%t err=%v", tc.format, changed, err)
		}
		if _, ok := TakenAt(raw, tc.format); ok {
			t.Fatalf("%s read timestamp outside image", tc.format)
		}
	}
	if _, _, err := StripMetadata(png[:len(png)-12], TypePNG); err == nil {
		t.Fatal("missing PNG end marker accepted")
	}
	if _, _, err := StripMetadata(webp[:len(webp)-1], TypeWebP); err == nil {
		t.Fatal("incomplete RIFF body accepted")
	}
	metadataOnly := bytes.Clone(webp)
	binary.LittleEndian.PutUint32(metadataOnly[4:8], 4)
	if _, _, err := Dimensions(metadataOnly); err == nil {
		t.Fatal("WebP dimensions read beyond declared RIFF boundary")
	}
}
