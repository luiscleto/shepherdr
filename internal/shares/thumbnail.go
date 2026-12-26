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
	"runtime/debug"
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
	// thumbnailTime is how long making one may take, and thumbnailWait how
	// long a request waits for one: waiting requests hold the few connections
	// a browser has, which the rest of the page needs too.
	thumbnailTime = 20 * time.Second
	thumbnailWait = 2 * time.Second
	// thumbnailTries is how often an image may run out of time before it goes
	// without a thumbnail.
	thumbnailTries = 3

	maxThumbnailPixels = 40_000_000
	// maxPictureSide keeps the whole rows decoders hold small.
	maxPictureSide     = 16384
	maxThumbnailMemory = 352 << 20
	// processMemory is what all of Shepherdr aims to stay within during a
	// decode.
	processMemory = maxThumbnailMemory + 32<<20
)

var errNoThumbnail = errors.New("the image can't have a thumbnail")

var thumbnailExtensions = map[string]bool{"png": true, "jpg": true, "jpeg": true, "gif": true, "webp": true}

// Thumbnail opens the small preview of a shared image. One is made when the
// file is shared, or here for a file shared before there were any. It reports
// false for any other file, for an image that can't or shouldn't be decoded,
// for one that isn't as it was shared, and for one whose thumbnail isn't ready
// soon; that one is still made, for the next time.
func (s *Store) Thumbnail(ctx context.Context, id string) (file *os.File, record Record, contentType string, found bool) {
	s.mu.Lock()
	index := slices.IndexFunc(s.records, func(record Record) bool { return record.ID == id })
	if index < 0 || !thumbnailExtensions[extension(s.records[index].Name)] {
		s.mu.Unlock()
		return nil, Record{}, "", false
	}
	record = s.records[index]
	s.mu.Unlock()
	original, err := s.openAsShared(record)
	if err != nil {
		return nil, Record{}, "", false
	}
	original.Close()
	file, contentType, err = s.openThumbnail(id)
	if errors.Is(err, os.ErrNotExist) {
		s.mu.Lock()
		made := s.startThumbnail(id)
		s.mu.Unlock()
		waiting, cancel := context.WithTimeout(ctx, thumbnailWait)
		defer cancel()
		select {
		case <-made:
			file, contentType, err = s.openThumbnail(id)
		case <-waiting.Done():
		}
	}
	if err != nil {
		return nil, Record{}, "", false
	}
	return file, record, contentType, true
}

// making is a thumbnail under way: done closes once it ends, and cancel ends
// it early.
type making struct {
	done   chan struct{}
	cancel context.CancelFunc
}

// startThumbnail makes a thumbnail in the background, unless that is already
// under way. The returned channel closes once it ends, with or without one.
// One image is decoded at a time, which bounds the memory decoding takes. Call
// with s.mu held.
func (s *Store) startThumbnail(id string) <-chan struct{} {
	if making, found := s.making[id]; found {
		return making.done
	}
	made := make(chan struct{})
	if s.closing.Err() != nil {
		close(made)
		return made
	}
	ctx, cancel := context.WithCancel(s.closing)
	s.making[id] = making{done: made, cancel: cancel}
	s.makers.Add(1)
	go func() {
		defer s.makers.Done()
		defer cancel()
		defer func() {
			s.mu.Lock()
			delete(s.making, id)
			s.mu.Unlock()
			close(made)
		}()
		select {
		case s.decoding <- struct{}{}:
			defer func() { <-s.decoding }()
		case <-ctx.Done():
			return
		}
		if err := s.makeThumbnail(ctx, id); err != nil {
			s.logger.Debug("A shared image has no thumbnail", "id", id, "error", err)
		}
	}()
	return made
}

func (s *Store) makeThumbnail(ctx context.Context, id string) error {
	if file, _, err := s.openThumbnail(id); !errors.Is(err, os.ErrNotExist) {
		if err == nil {
			file.Close()
		}
		return err
	}
	original, _, found := s.Open(id)
	if !found {
		return os.ErrNotExist
	}
	defer original.Close()
	ctx, cancel := context.WithTimeout(ctx, thumbnailTime)
	defer cancel()
	return s.keepThumbnail(id, &pictureReader{ctx: ctx, data: original})
}

// openThumbnail opens a thumbnail already made. Its first byte tells the two
// formats keepThumbnail writes apart.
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

// keepThumbnail keeps original's thumbnail, or an empty one when the image
// itself can't have any or keeps running out of time. Any other failure keeps
// nothing, so it is tried again. The finished file is moved into place, so a
// partial one is never served, and only while the shared file is still listed.
func (s *Store) keepThumbnail(id string, original *pictureReader) error {
	var data []byte
	var pictureErr error
	holdingMemory(func() { data, pictureErr = encodeThumbnail(original) })
	if original.err != nil {
		if !errors.Is(original.err, context.DeadlineExceeded) || !s.lateTooOften(id) {
			return original.err
		}
		pictureErr = original.err
	}
	if pictureErr != nil {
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
	delete(s.late, id)
	if !slices.ContainsFunc(s.records, func(record Record) bool { return record.ID == id }) {
		return os.ErrNotExist
	}
	return errors.Join(pictureErr, s.root.Rename(temporary, filepath.Join(id, thumbnailName)))
}

// lateTooOften counts a try that ran out of time, and reports whether it was
// the last one.
func (s *Store) lateTooOften(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.late[id]++
	return s.late[id] >= thumbnailTries
}

// holdingMemory runs one decode. Garbage may otherwise grow to as much as the
// picture before it is collected, so until the decode ends and its memory is
// released, the whole process collects it near processMemory instead, or at
// the operator's own limit if that is lower.
func holdingMemory(decode func()) {
	previous := debug.SetMemoryLimit(-1)
	debug.SetMemoryLimit(min(previous, processMemory))
	defer debug.SetMemoryLimit(previous)
	decode()
	debug.FreeOSMemory()
}

// pictureReader reads an image until ctx ends. It remembers why it stopped, to
// tell an image that couldn't be read from one that can't be decoded.
type pictureReader struct {
	ctx  context.Context
	data io.ReadSeeker
	err  error
}

func (r *pictureReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		r.err = err
		return 0, err
	}
	count, err := r.data.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		r.err = err
	}
	return count, err
}

func (r *pictureReader) Seek(offset int64, whence int) (int64, error) {
	position, err := r.data.Seek(offset, whence)
	if err != nil {
		r.err = err
	}
	return position, err
}

// encodeThumbnail is the square of the image the list shows, at most
// thumbnailSide wide: a JPEG, or a PNG when parts are transparent. A GIF gives
// its first frame. What decoding would take is checked before anything is
// decoded.
func encodeThumbnail(original io.ReadSeeker) (data []byte, err error) {
	// A fault in a decoder must not stop Shepherdr.
	defer func() {
		if fault := recover(); fault != nil {
			data, err = nil, fmt.Errorf("%w: decoding it failed: %v", errNoThumbnail, fault)
		}
	}()
	plan, err := planDecode(original)
	if err != nil {
		return nil, err
	}
	if plan.memory > maxThumbnailMemory {
		return nil, fmt.Errorf("%w: decoding it could take %d MiB", errNoThumbnail, plan.memory>>20)
	}
	if _, err := original.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	decoded, format, err := image.Decode(original)
	if err != nil {
		return nil, err
	}
	if format == "gif" {
		// The first frame may cover only part of the picture.
		picture := image.NewRGBA(plan.bounds)
		stddraw.Draw(picture, decoded.Bounds(), decoded, decoded.Bounds().Min, stddraw.Src)
		decoded = picture
	}
	shown := shownSquare(decoded.Bounds(), plan.orientation)
	side := min(shown.Dx(), thumbnailSide)
	small := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.BiLinear.Scale(small, small.Bounds(), decoded, shown, draw.Src, nil)
	small = upright(small, plan.orientation)
	var output bytes.Buffer
	if small.Opaque() {
		err = jpeg.Encode(&output, small, &jpeg.Options{Quality: thumbnailQuality})
	} else {
		err = png.Encode(&output, small)
	}
	return output.Bytes(), err
}

type decodePlan struct {
	bounds      image.Rectangle
	orientation int
	// memory is the most that decoding and scaling allocate in all, so it
	// holds even if none of it is collected on the way.
	memory int64
}

// planDecode reads an image's header, checks its size, and works out what
// decoding it takes from what each decoder allocates.
func planDecode(original io.ReadSeeker) (decodePlan, error) {
	plan := decodePlan{orientation: 1}
	config, format, err := image.DecodeConfig(original)
	if err != nil {
		return plan, err
	}
	width, height := int64(config.Width), int64(config.Height)
	if width <= 0 || height <= 0 || width > maxPictureSide || height > maxPictureSide || width*height > maxThumbnailPixels {
		return plan, fmt.Errorf("%w: it is %d by %d pixels", errNoThumbnail, width, height)
	}
	plan.bounds = image.Rect(0, 0, config.Width, config.Height)
	size, err := original.Seek(0, io.SeekEnd)
	if err != nil {
		return plan, err
	}
	if _, err := original.Seek(0, io.SeekStart); err != nil {
		return plan, err
	}
	header := bufio.NewReader(original)
	var perPixel, fixed int64
	switch format {
	case "jpeg":
		jpegHeader, err := readJPEGHeader(header)
		if err != nil {
			return plan, err
		}
		plan.orientation = jpegHeader.orientation
		// A byte for each of three or four components, and a converted copy.
		components := int64(3)
		if config.ColorModel == color.CMYKModel {
			components = 4
		}
		perPixel = components + 4
		if jpegHeader.progressive {
			// Every coefficient, four bytes each, is kept until the last scan.
			perPixel += components * 4
		}
	case "png":
		start, err := header.Peek(29)
		if err != nil || string(start[12:16]) != "IHDR" {
			return plan, fmt.Errorf("%w: its PNG header is malformed", errNoThumbnail)
		}
		perPixel = 4
		switch config.ColorModel {
		case color.NRGBA64Model, color.RGBA64Model, color.Gray16Model:
			perPixel = 8
		}
		if start[28] != 0 {
			// The passes of an interlaced PNG together take another picture.
			perPixel *= 2
		}
	case "gif":
		// A byte, again for an interlaced frame, and the whole picture.
		perPixel = 6
	case "webp":
		start, err := header.Peek(16)
		if err != nil || int64(binary.LittleEndian.Uint32(start[4:]))+8 > size {
			return plan, fmt.Errorf("%w: its WebP header is malformed", errNoThumbnail)
		}
		// The encoded picture is held whole.
		fixed = size
		if string(start[12:16]) == "VP8 " {
			perPixel = 3
		} else {
			// A lossless picture or transparency: two copies while its
			// transforms are undone, then the picture itself, and up to 2,600
			// groups of Huffman trees.
			perPixel = 12
			fixed += 210 << 20
		}
	default:
		return plan, fmt.Errorf("%w: %s", errNoThumbnail, format)
	}
	// The margin covers JPEG's whole blocks, up to 32 pixels, and the rows
	// PNG holds. Scaling keeps four numbers for each pixel of a column.
	plan.memory = (width+32)*(height+32)*perPixel + fixed + min(width, height)*thumbnailSide*32 + 1<<20
	return plan, nil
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
