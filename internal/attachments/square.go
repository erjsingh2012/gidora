package attachments

import (
	"context"
	"errors"
	"image"
	"io"
)

// ErrNoPicture says that a file is no PNG, JPEG or GIF, is broken, or would take
// too much memory to read.
var ErrNoPicture = errNoPreview

// ErrOutside says that the square asked for doesn't lie within the picture.
var ErrOutside = errors.New("the square lies outside the picture")

// Square cuts a square out of a picture as it stands upright: size pixels from x
// and y, where size 0 takes the smaller side. The square is scaled down, never up,
// to side pixels and written again as PNG, so that nothing else of the file is
// kept. It reads only the first frame of a GIF and turns a photo as its camera
// noted. Errors other than ErrNoPicture and ErrOutside come from ctx or src.
func Square(ctx context.Context, src io.ReadSeeker, x, y, size, side int) ([]byte, error) {
	p := &patient{ctx: ctx, src: src}
	picture, turn, err := decode(p)
	if err != nil {
		if p.err != nil {
			return nil, p.err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrNoPicture
	}
	b := picture.Bounds()
	w, h := b.Dx(), b.Dy()
	if turn >= 5 { // upright, the sides are swapped
		w, h = h, w
	}
	if size == 0 {
		size = min(w, h)
	}
	if x < 0 || y < 0 || size <= 0 || x > w-size || y > h-size {
		return nil, ErrOutside
	}
	// Find the square in the picture as it was stored, and turn only the result.
	ax, ay := upright(x, y, b.Dx(), b.Dy(), turn)
	bx, by := upright(x+size-1, y+size-1, b.Dx(), b.Dy(), turn)
	part := image.Rect(min(ax, bx), min(ay, by), max(ax, bx)+1, max(ay, by)+1).Add(b.Min)
	cut, ok := picture.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return nil, ErrNoPicture
	}
	return encode(rotate(shrink(cut.SubImage(part), side, side), turn), "image/png")
}

// upright returns the stored pixel that is shown at x and y once a w by h picture
// is turned by the Exif orientation turn, as rotate does.
func upright(x, y, w, h, turn int) (int, int) {
	switch turn {
	case 2:
		return w - 1 - x, y
	case 3:
		return w - 1 - x, h - 1 - y
	case 4:
		return x, h - 1 - y
	case 5:
		return y, x
	case 6:
		return y, h - 1 - x
	case 7:
		return w - 1 - y, h - 1 - x
	case 8:
		return w - 1 - y, x
	}
	return x, y
}
