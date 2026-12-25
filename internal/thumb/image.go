package thumb

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif" // register decoder
	"image/jpeg"
	_ "image/png" // register decoder
	"io"
	"math"
	"os"

	xdraw "golang.org/x/image/draw"

	_ "golang.org/x/image/bmp"  // register decoder
	_ "golang.org/x/image/webp" // register decoder
)

// Source limits, like h5fs: bounded memory per decode.
const (
	maxSourceBytes     = 32 << 20
	maxSourceDimension = 16384
	maxSourcePixels    = 25_000_000
	jpegQuality        = 80
)

var errSource = errors.New("thumb: unsupported or too large image")

// render decodes an image and returns a width x height thumbnail, cropped
// like h5fs (horizontally centered, top aligned) on a white background.
// A height of 0 returns a proportional sample of at most width pixels on
// the longer side. EXIF orientation is applied and colors are converted to
// sRGB. With useExif the JPEG's embedded EXIF thumbnail is used instead of
// decoding the whole photo, if it is large enough and has the photo's
// aspect ratio.
func render(f *os.File, width, height int, useExif bool) (*image.RGBA, error) {
	fi, err := f.Stat()
	if err != nil {
		return nil, errSource
	}
	return renderSource(f, fi.Size(), width, height, useExif, nil)
}

// renderSource is render for a file or a part of one. raw is set for the
// preview of a RAW file.
func renderSource(f io.ReadSeeker, size int64, width, height int, useExif bool, raw *rawInfo) (*image.RGBA, error) {
	if size <= 0 || size > maxSourceBytes {
		return nil, errSource
	}
	cfg, format, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 ||
		cfg.Width > maxSourceDimension || cfg.Height > maxSourceDimension ||
		cfg.Width*cfg.Height > maxSourcePixels {
		return nil, errSource
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	o := 1
	var src image.Image
	var profile []byte
	if format == "jpeg" {
		info := jpegMetadata(f)
		o, profile = info.orientation, info.profile
		if useExif && height != 0 && info.thumb != nil {
			src = embeddedThumb(info, cfg, width, height)
		}
		if raw != nil {
			o = raw.orientationOf(o, cfg)
		}
	} else {
		profile = embeddedProfile(f, format)
	}
	if src == nil {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		if src, _, err = image.Decode(f); err != nil {
			return nil, errSource
		}
		if format == "webp" {
			expandRange(src)
		}
	}

	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	ow, oh := float64(sw), float64(sh) // displayed size
	if swapsAxes(o) {
		ow, oh = oh, ow
	}

	srcR := ow / oh
	w, h := float64(width), float64(height)
	if height == 0 {
		if srcR >= 1 {
			h = w / srcR
		} else {
			h = w
			w = h * srcR
		}
		if w > ow {
			w, h = ow, oh
		}
	}
	ratio := w / h
	var cx, cw, ch float64
	if srcR <= ratio {
		cw = ow
		ch = cw / ratio
	} else {
		ch = oh
		cw = ch * ratio
		cx = 0.5 * (ow - cw)
	}
	dw, dh := max(int(w), 1), max(int(h), 1)

	crop := storedRect(o, cx, 0, cx+cw, ch, sw, sh).Add(src.Bounds().Min)
	pw, ph := dw, dh
	if swapsAxes(o) {
		pw, ph = dh, dw
	}
	dst := image.NewRGBA(image.Rect(0, 0, pw, ph))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	scale(dst, src, crop)
	t := parseProfile(profile)
	if raw != nil && raw.adobeRGB && profile == nil {
		t = adobeRGB()
	}
	if t != nil {
		t.apply(dst)
	}
	return orient(dst, o), nil
}

// maxScaleCells bounds the memory for scaling: the scaler keeps 32 bytes for
// each column of the result and row of the source.
const maxScaleCells = 2 << 20

// scale draws a part of an image onto the whole of dst. Thumbnails are made
// in one go; for a preview of a large photo that would take 200 MB and more,
// so the width and the height are scaled one after the other, in stripes.
func scale(dst *image.RGBA, src image.Image, part image.Rectangle) {
	w, h, rows := dst.Rect.Dx(), dst.Rect.Dy(), part.Dy()
	if w*rows <= maxScaleCells {
		xdraw.CatmullRom.Scale(dst, dst.Rect, src, part, xdraw.Over, nil)
		return
	}
	// a scaler keeps its memory for the next stripe of the same size
	var scaler xdraw.Scaler
	var last [4]int
	stripe := func(to *image.RGBA, dr image.Rectangle, from image.Image, sr image.Rectangle, op xdraw.Op) {
		if size := [4]int{dr.Dx(), dr.Dy(), sr.Dx(), sr.Dy()}; size != last {
			scaler, last = xdraw.CatmullRom.NewScaler(size[0], size[1], size[2], size[3]), size
		}
		scaler.Scale(to, dr, from, sr, op, nil)
	}
	narrow := image.NewRGBA(image.Rect(0, 0, w, rows))
	step := max(maxScaleCells/2/w, 1)
	for y := 0; y < rows; y += step {
		end := min(y+step, rows)
		stripe(narrow, image.Rect(0, y, w, end), src,
			image.Rect(part.Min.X, part.Min.Y+y, part.Max.X, part.Min.Y+end), xdraw.Src)
	}
	step = max(maxScaleCells/2/rows, 1)
	for x := 0; x < w; x += step {
		end := min(x+step, w)
		stripe(dst, image.Rect(x, 0, end, h).Add(dst.Rect.Min), narrow, image.Rect(x, 0, end, rows), xdraw.Over)
	}
}

// isCMYK reports whether a file is a JPEG for printing.
func isCMYK(r io.ReaderAt, size int64) bool {
	cfg, err := jpeg.DecodeConfig(io.NewSectionReader(r, 0, size))
	return err == nil && cfg.ColorModel == color.CMYKModel
}

// embeddedThumb decodes the EXIF thumbnail if it covers width x height
// (no upscaling) and has the aspect ratio of the photo (no black bars).
func embeddedThumb(info jpegInfo, photo image.Config, width, height int) image.Image {
	img, err := jpeg.Decode(bytes.NewReader(info.thumb))
	if err != nil {
		return nil
	}
	tw, th := img.Bounds().Dx(), img.Bounds().Dy()
	if tw <= 0 || th <= 0 {
		return nil
	}
	dw, dh := tw, th // displayed size
	if swapsAxes(info.orientation) {
		dw, dh = th, tw
	}
	if dw < width || dh < height {
		return nil
	}
	photoR := float64(photo.Width) / float64(photo.Height)
	if math.Abs(float64(tw)/float64(th)-photoR)/photoR > 0.02 {
		return nil
	}
	return img
}

// expandRange corrects the colors of a lossy WebP in place. They are stored
// in the range of video (black is 16, white 235), but the decoder returns
// them as if they used all 256 values like in a JPEG, which looks pale.
func expandRange(img image.Image) {
	var planes *image.YCbCr
	switch m := img.(type) {
	case *image.YCbCr:
		planes = m
	case *image.NYCbCrA:
		planes = &m.YCbCr
	default:
		return // lossless: RGB
	}
	// from is stored for the value to, size values become 255
	stretch := func(plane []uint8, from, to, size float64) {
		var table [256]uint8
		for i := range table {
			v := (float64(i)-from)*255/size + to
			table[i] = uint8(min(max(math.Round(v), 0), 255))
		}
		for i, v := range plane {
			plane[i] = table[v]
		}
	}
	stretch(planes.Y, 16, 0, 219)
	stretch(planes.Cb, 128, 128, 224)
	stretch(planes.Cr, 128, 128, 224)
}

func writeJPEG(path string, img image.Image) error {
	return writeAtomic(path, func(f *os.File) error {
		return jpeg.Encode(f, img, &jpeg.Options{Quality: jpegQuality})
	})
}
