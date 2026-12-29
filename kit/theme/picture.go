package theme

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg" // for image.DecodeConfig
	_ "image/png"
	"net/http"
)

// LargestLogo leaves room in a setup of 200 KB, because base64 adds a third.
const LargestLogo = 140 << 10

// A small file can hold a picture that fills the memory of every phone.
const mostPixels = 2048

var errPicture = errors.New("not a usable PNG, JPEG or WebP picture")

// picture says what a picture is by its content, whatever it claims to be. An SVG is refused,
// because it can hold programs.
func picture(content []byte) (string, error) {
	if len(content) > LargestLogo {
		return "", errPicture
	}
	var width, height int
	kind := http.DetectContentType(content)
	switch kind {
	case "image/png", "image/jpeg":
		c, format, err := image.DecodeConfig(bytes.NewReader(content))
		if err != nil || "image/"+format != kind {
			return "", errPicture
		}
		width, height = c.Width, c.Height
	case "image/webp":
		width, height = webpSize(content)
	default:
		return "", errPicture
	}
	if width < 1 || height < 1 || width > mostPixels || height > mostPixels {
		return "", errPicture
	}
	return kind, nil
}

// webpSize reads the size from the start of a WebP, or returns 0. Go itself can't read them.
func webpSize(b []byte) (width, height int) {
	if len(b) < 30 {
		return 0, 0
	}
	at := func(i int) int { return int(b[i]) | int(b[i+1])<<8 }
	switch string(b[12:16]) {
	case "VP8 ":
		if string(b[23:26]) == "\x9d\x01\x2a" {
			return at(26) & 0x3fff, at(28) & 0x3fff
		}
	case "VP8L":
		if b[20] == 0x2f {
			bits := at(21) | at(23)<<16
			return bits&0x3fff + 1, bits>>14&0x3fff + 1
		}
	case "VP8X":
		return at(24) | int(b[26])<<16 + 1, at(27) | int(b[29])<<16 + 1
	}
	return 0, 0
}
