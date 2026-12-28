package attachments

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/gif"
	"io"
	"testing"
)

func squared(t *testing.T, file []byte, x, y, size int) image.Image {
	t.Helper()
	out, err := Square(t.Context(), bytes.NewReader(file), x, y, size, 128)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out, []byte("\x89PNG\r\n\x1a\n")) || bytes.Contains(out, []byte("SECRET")) {
		t.Error("the square is no plain PNG")
	}
	p, _, err := image.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func red(p image.Image, x, y int) bool {
	r, g, _, _ := p.At(x, y).RGBA()
	return r > 0xd000 && g < 0x3000
}

func TestSquareFromTopLeft(t *testing.T) {
	asGIF := encoded(t, func(w io.Writer) error { return gif.Encode(w, corner(300, 200), nil) })
	for name, file := range map[string][]byte{"png": asPNG(t, corner(300, 200)), "jpeg": asJPEG(t, corner(300, 200)), "gif": asGIF} {
		// The smaller side, from the top left: 200 by 200 scaled to 128.
		p := squared(t, file, 0, 0, 0)
		if p.Bounds().Size() != image.Pt(128, 128) {
			t.Errorf("%s: size %v", name, p.Bounds().Size())
		}
		if !red(p, 10, 10) || red(p, 100, 100) {
			t.Errorf("%s: the square doesn't start at the top left", name)
		}
	}
	// A square of the right part has none of the red corner.
	if p := squared(t, asPNG(t, corner(300, 200)), 100, 0, 200); red(p, 10, 10) {
		t.Error("x was not used")
	}
	// Small pictures are not enlarged.
	if p := squared(t, asPNG(t, corner(64, 48)), 0, 0, 0); p.Bounds().Size() != image.Pt(48, 48) {
		t.Errorf("enlarged to %v", p.Bounds().Size())
	}
}

func TestSquareRotation(t *testing.T) {
	plain := asJPEG(t, corner(400, 200))
	for turn, want := range [][2]bool{
		1: {false, false}, 2: {true, false}, 3: {true, true}, 4: {false, true},
		5: {false, false}, 6: {true, false}, 7: {true, true}, 8: {false, true},
	} {
		if turn == 0 {
			continue
		}
		file := withExif(plain, binary.BigEndian, "MM", uint16(turn))
		size := image.Pt(400, 200)
		if turn >= 5 {
			size = image.Pt(200, 400)
		}
		// The red corner of the upright picture, and the one across from it.
		at, across := image.Pt(0, 0), image.Pt(size.X-40, size.Y-40)
		if want[0] {
			at.X, across.X = across.X, at.X
		}
		if want[1] {
			at.Y, across.Y = across.Y, at.Y
		}
		if p := squared(t, file, at.X, at.Y, 40); !red(p, 2, 2) || !red(p, 37, 37) || !red(p, 2, 37) || !red(p, 37, 2) {
			t.Errorf("%d: the square at %v is not all red", turn, at)
		}
		if p := squared(t, file, across.X, across.Y, 40); red(p, 20, 20) {
			t.Errorf("%d: the square at %v is red", turn, across)
		}
	}
}

func TestNoSquare(t *testing.T) {
	file := asPNG(t, corner(300, 200))
	for _, c := range []struct{ x, y, size int }{{-1, 0, 10}, {0, -1, 10}, {0, 1, 0}, {0, 0, 201}, {101, 0, 200}, {0, 0, -5}} {
		if _, err := Square(t.Context(), bytes.NewReader(file), c.x, c.y, c.size, 128); !errors.Is(err, ErrOutside) {
			t.Errorf("%v: %v", c, err)
		}
	}
	for name, file := range map[string][]byte{
		"text":   []byte("<svg xmlns='http://www.w3.org/2000/svg'><script>alert(1)</script></svg>"),
		"broken": file[:len(file)/2],
		"webp":   []byte("RIFF\x24\x00\x00\x00WEBPVP8 \x18\x00\x00\x00\x30\x01\x00\x9d\x01\x2a\x01\x00\x01\x00\x02\x00"),
	} {
		if _, err := Square(t.Context(), bytes.NewReader(file), 0, 0, 0, 128); !errors.Is(err, ErrNoPicture) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
