package shares

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	stddraw "image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/luiscleto/shepherdr/internal/uploads"
)

const (
	// thumbnailName is the thumbnail's file beside the shared file. Only a
	// file with an image's extension gets a thumbnail, so a shared file with
	// this name never meets one. An empty one says the image can't have a
	// thumbnail, so it isn't decoded again.
	thumbnailName = ".thumbnail"
	// thumbnailSide covers the list's 52 px square at three device pixels
	// each.
	thumbnailSide    = 160
	thumbnailQuality = 80
	thumbnailTime    = 20 * time.Second

	maxThumbnailPixels = 40_000_000
	maxThumbnailMemory = 320 << 20
)

var errNoThumbnail = errors.New("the image can't have a thumbnail")

var thumbnailExtensions = map[string]bool{"png": true, "jpg": true, "jpeg": true, "gif": true, "webp": true}

// Thumbnail opens the small preview of a shared image, making it the first
// time it is asked for. It reports false for any other file and for an image
// that can't or shouldn't be decoded. One thumbnail is made at a time, which
// bounds the memory decoding takes.
func (s *Store) Thumbnail(ctx context.Context, id string) (file *os.File, record Record, contentType string, found bool) {
	original, record, found := s.Open(id)
	if !found {
		return nil, Record{}, "", false
	}
	defer original.Close()
	if !thumbnailExtensions[extension(record.Name)] {
		return nil, Record{}, "", false
	}
	if file, contentType, err := s.openThumbnail(id); !errors.Is(err, os.ErrNotExist) {
		return file, record, contentType, err == nil
	}
	select {
	case s.thumbnailing <- struct{}{}:
		defer func() { <-s.thumbnailing }()
	case <-ctx.Done():
		return nil, Record{}, "", false
	}
	file, contentType, err := s.openThumbnail(id)
	if errors.Is(err, os.ErrNotExist) {
		if err = s.makeThumbnail(ctx, id, original); err == nil {
			file, contentType, err = s.openThumbnail(id)
		}
	}
	if err != nil {
		s.logger.Debug("A shared image has no thumbnail", "id", id, "error", err)
		return nil, Record{}, "", false
	}
	return file, record, contentType, true
}

// openThumbnail opens a thumbnail already made. Its first byte tells the two
// formats makeThumbnail writes apart.
func (s *Store) openThumbnail(id string) (*os.File, string, error) {
	file, err := uploads.OpenPrivateRegularAt(s.root, filepath.Join(id, thumbnailName), "thumbnail")
	if err != nil {
		return nil, "", err
	}
	var first [1]byte
	if _, err := file.ReadAt(first[:], 0); err != nil {
		file.Close()
		return nil, "", errNoThumbnail
	}
	if first[0] == 0xff {
		return file, "image/jpeg", nil
	}
	return file, "image/png", nil
}

// makeThumbnail keeps original's thumbnail, or an empty one when it can't
// have any. The finished file is moved into place, so a partial one is never
// served, and only while the shared file is still listed. A request that ends
// early leaves nothing.
func (s *Store) makeThumbnail(ctx context.Context, id string, original io.ReadSeeker) error {
	limited, cancel := context.WithTimeout(ctx, thumbnailTime)
	defer cancel()
	data, err := encodeThumbnail(&contextReader{ctx: limited, data: original})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		s.logger.Debug("A shared image couldn't be made smaller", "id", id, "error", err)
		data = nil
	}
	temporary := filepath.Join(incomingName, id+thumbnailName)
	defer s.root.Remove(temporary)
	file, err := s.root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.ContainsFunc(s.records, func(record Record) bool { return record.ID == id }) {
		return os.ErrNotExist
	}
	return s.root.Rename(temporary, filepath.Join(id, thumbnailName))
}

type contextReader struct {
	ctx  context.Context
	data io.ReadSeeker
}

func (r *contextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.data.Read(buffer)
}

func (r *contextReader) Seek(offset int64, whence int) (int64, error) {
	return r.data.Seek(offset, whence)
}

// encodeThumbnail is the square of the image the list shows, at most
// thumbnailSide wide: a JPEG, or a PNG when parts are transparent. A GIF gives
// its first frame. The size the image declares is checked before anything is
// decoded.
func encodeThumbnail(original io.ReadSeeker) ([]byte, error) {
	config, format, err := image.DecodeConfig(original)
	if err != nil {
		return nil, err
	}
	width, height := int64(config.Width), int64(config.Height)
	if width <= 0 || height <= 0 || width > maxThumbnailPixels || height > maxThumbnailPixels || width*height > maxThumbnailPixels {
		return nil, fmt.Errorf("%w: it is %d by %d pixels", errNoThumbnail, width, height)
	}
	// The most memory decoding takes for each pixel.
	var perPixel int64
	turn := 1
	switch format {
	case "jpeg":
		if _, err := original.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		header, err := readJPEGHeader(bufio.NewReader(original))
		if err != nil {
			return nil, err
		}
		turn = header.orientation
		perPixel = 8
		if header.progressive {
			// Every coefficient is kept until the last scan.
			perPixel = 24
		}
	case "png":
		perPixel = 6
		switch config.ColorModel {
		case color.NRGBA64Model, color.RGBA64Model, color.Gray16Model:
			perPixel = 12
		}
	case "gif":
		perPixel = 5
	case "webp":
		perPixel = 8
	default:
		return nil, fmt.Errorf("%w: %s", errNoThumbnail, format)
	}
	if width*height*perPixel > maxThumbnailMemory {
		return nil, fmt.Errorf("%w: decoding %d by %d pixels takes too much memory", errNoThumbnail, width, height)
	}
	if _, err := original.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	decoded, _, err := image.Decode(original)
	if err != nil {
		return nil, err
	}
	if format == "gif" {
		// The first frame may cover only part of the picture.
		picture := image.NewRGBA(image.Rect(0, 0, config.Width, config.Height))
		stddraw.Draw(picture, decoded.Bounds(), decoded, decoded.Bounds().Min, stddraw.Src)
		decoded = picture
	}
	shown := shownSquare(decoded.Bounds(), turn)
	side := min(shown.Dx(), thumbnailSide)
	small := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.BiLinear.Scale(small, small.Bounds(), decoded, shown, draw.Src, nil)
	small = upright(small, turn)
	var output bytes.Buffer
	if small.Opaque() {
		err = jpeg.Encode(&output, small, &jpeg.Options{Quality: thumbnailQuality})
	} else {
		err = png.Encode(&output, small)
	}
	return output.Bytes(), err
}

// shownSquare is the part of a picture the list shows, as the browser does for
// the original: the middle of a wide one and the top of a tall one, once
// upright.
func shownSquare(stored image.Rectangle, orientation int) image.Rectangle {
	side := min(stored.Dx(), stored.Dy())
	spare := image.Pt(stored.Dx()-side, stored.Dy()-side)
	wide := spare.X > 0
	if orientation >= 5 {
		wide = !wide
	}
	switch {
	case wide:
		spare = spare.Div(2)
	case orientation == 1 || orientation == 2 || orientation == 5 || orientation == 6:
		spare = image.Point{}
	}
	corner := stored.Min.Add(spare)
	return image.Rectangle{Min: corner, Max: corner.Add(image.Pt(side, side))}
}

// upright turns a square image the way its EXIF orientation, 1 to 8, says a
// viewer should, as the browser does for the original.
func upright(square *image.RGBA, orientation int) *image.RGBA {
	if orientation == 1 {
		return square
	}
	last := square.Bounds().Dx() - 1
	turned := image.NewRGBA(square.Bounds())
	for y := 0; y <= last; y++ {
		for x := 0; x <= last; x++ {
			fromX, fromY := x, y
			if orientation >= 5 {
				fromX, fromY = y, x
			}
			switch orientation {
			case 2, 3, 7, 8:
				fromX = last - fromX
			}
			switch orientation {
			case 3, 4, 6, 7:
				fromY = last - fromY
			}
			turned.SetRGBA(x, y, square.RGBAAt(fromX, fromY))
		}
	}
	return turned
}

type jpegHeader struct {
	orientation int
	progressive bool
}

// readJPEGHeader reads the segments before the image data for the two things
// image.DecodeConfig doesn't say: whether the JPEG is progressive, which
// takes more memory to decode, and which way up it is. It refuses anything
// but plain segments, so it never reads a file differently than the decoder.
func readJPEGHeader(data *bufio.Reader) (jpegHeader, error) {
	header := jpegHeader{orientation: 1}
	malformed := fmt.Errorf("%w: its JPEG header is malformed", errNoThumbnail)
	var start [2]byte
	if _, err := io.ReadFull(data, start[:]); err != nil || start != [2]byte{0xff, 0xd8} {
		return header, malformed
	}
	for {
		var segment [4]byte
		if _, err := io.ReadFull(data, segment[:]); err != nil {
			return header, malformed
		}
		marker, length := segment[1], int(binary.BigEndian.Uint16(segment[2:]))-2
		if segment[0] != 0xff || length < 0 {
			return header, malformed
		}
		switch {
		case marker >= 0xc0 && marker <= 0xc2:
			header.progressive = marker == 0xc2
			return header, nil
		case marker == 0xe1:
			content := make([]byte, length)
			if _, err := io.ReadFull(data, content); err != nil {
				return header, malformed
			}
			if value := exifOrientation(content); value != 0 {
				header.orientation = value
			}
		case marker == 0xc4 || marker == 0xdb || marker == 0xdd || marker >= 0xe0 && marker <= 0xef || marker == 0xfe:
			if _, err := data.Discard(length); err != nil {
				return header, malformed
			}
		default:
			return header, malformed
		}
	}
}

// exifOrientation is the orientation, 1 to 8, in an EXIF segment's first
// directory, or 0 if it has none. Nothing else in it is read.
func exifOrientation(segment []byte) int {
	tiff, found := bytes.CutPrefix(segment, []byte("Exif\x00\x00"))
	if !found || len(tiff) < 8 {
		return 0
	}
	var order binary.ByteOrder = binary.BigEndian
	if tiff[0] == 'I' {
		order = binary.LittleEndian
	}
	offset := int64(order.Uint32(tiff[4:]))
	if offset+2 > int64(len(tiff)) {
		return 0
	}
	entries := tiff[offset+2:]
	for count := order.Uint16(tiff[offset:]); count > 0 && len(entries) >= 12; count-- {
		if order.Uint16(entries) == 0x0112 && order.Uint16(entries[2:]) == 3 {
			if value := int(order.Uint16(entries[8:])); value >= 1 && value <= 8 {
				return value
			}
			return 0
		}
		entries = entries[12:]
	}
	return 0
}
