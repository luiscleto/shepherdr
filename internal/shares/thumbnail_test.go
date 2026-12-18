package shares

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

var (
	red  = color.RGBA{R: 200, A: 255}
	blue = color.RGBA{B: 200, A: 255}
)

// halves is a picture whose left half is red and right half blue.
func halves(width, height int) *image.RGBA {
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			if x < width/2 {
				picture.Set(x, y, red)
			} else {
				picture.Set(x, y, blue)
			}
		}
	}
	return picture
}

func encoded(t *testing.T, write func(io.Writer) error) string {
	t.Helper()
	var output bytes.Buffer
	if err := write(&output); err != nil {
		t.Fatal(err)
	}
	return output.String()
}

func pngOf(t *testing.T, picture image.Image) string {
	return encoded(t, func(w io.Writer) error { return png.Encode(w, picture) })
}

func jpegOf(t *testing.T, picture image.Image) string {
	return encoded(t, func(w io.Writer) error { return jpeg.Encode(w, picture, nil) })
}

// turned adds an EXIF segment with orientation to a JPEG.
func turned(data string, orientation byte) string {
	exif := "Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00" + string(orientation) + "\x00\x00\x00\x00\x00\x00"
	return data[:2] + "\xff\xe1" + string(binary.BigEndian.AppendUint16(nil, uint16(len(exif)+2))) + exif + data[2:]
}

func pngChunk(kind string, data []byte) string {
	length := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	body := append([]byte(kind), data...)
	return string(length) + string(binary.BigEndian.AppendUint32(body, crc32.ChecksumIEEE(body)))
}

func pngHeader(width, height uint32, depth, interlace byte) string {
	header := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, width), height)
	return "\x89PNG\r\n\x1a\n" + pngChunk("IHDR", append(header, depth, 6, 0, 0, interlace))
}

// hugePNG declares width by height pixels and has no picture.
func hugePNG(width, height uint32) string { return pngHeader(width, height, 8, 0) }

// blankPNG is a whole transparent PNG, which Go's encoder can't interlace.
func blankPNG(t *testing.T, width, height int, depth, interlace byte) string {
	passes := [][4]int{{0, 0, 1, 1}}
	if interlace != 0 {
		passes = [][4]int{{0, 0, 8, 8}, {4, 0, 8, 8}, {0, 4, 4, 8}, {2, 0, 4, 4}, {0, 2, 2, 4}, {1, 0, 2, 2}, {0, 1, 1, 2}}
	}
	size := 0
	for _, pass := range passes {
		columns, rows := (width-pass[0]+pass[2]-1)/pass[2], (height-pass[1]+pass[3]-1)/pass[3]
		if columns > 0 && rows > 0 {
			size += rows * (1 + columns*4*int(depth)/8)
		}
	}
	data := encoded(t, func(w io.Writer) error {
		compressed := zlib.NewWriter(w)
		_, err := compressed.Write(make([]byte, size))
		return errors.Join(err, compressed.Close())
	})
	return pngHeader(uint32(width), uint32(height), depth, interlace) + pngChunk("IDAT", []byte(data)) + pngChunk("IEND", nil)
}

func decodeBase64(t *testing.T, value string) string {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func thumbnail(t *testing.T, store *Store, id string) (picture image.Image, contentType string, found bool) {
	t.Helper()
	file, record, contentType, found := store.Thumbnail(context.Background(), id)
	if !found {
		return nil, "", false
	}
	defer file.Close()
	picture, format, err := image.Decode(file)
	if err != nil || contentType != "image/"+format || record.ID != id {
		t.Fatalf("thumbnail is %s %q of %s: %v", contentType, format, record.ID, err)
	}
	return picture, contentType, true
}

func near(picture image.Image, x, y int, want color.RGBA) bool {
	got := color.RGBAModel.Convert(picture.At(x, y)).(color.RGBA)
	close := func(a, b uint8) bool { return max(a, b)-min(a, b) < 24 }
	return close(got.R, want.R) && close(got.G, want.G) && close(got.B, want.B) && close(got.A, want.A)
}

func TestThumbnailsAreTheShownSquareOfEachKindOfImage(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "shared"), 10<<20, 10<<20)
	seeThrough := halves(400, 400)
	for y := range 400 {
		for x := range 200 {
			seeThrough.Set(x, y, color.Transparent)
		}
	}
	palette := image.NewPaletted(image.Rect(200, 0, 400, 400), color.Palette{red, blue})
	for index := range palette.Pix {
		palette.Pix[index] = 1
	}
	second := image.NewPaletted(image.Rect(0, 0, 400, 400), color.Palette{red, blue})
	moving := encoded(t, func(w io.Writer) error {
		return gif.EncodeAll(w, &gif.GIF{Image: []*image.Paletted{palette, second}, Delay: []int{1, 1},
			Config: image.Config{ColorModel: palette.Palette, Width: 400, Height: 400}})
	})
	clear := color.RGBA{}
	for _, test := range []struct {
		name, content, contentType string
		side                       int
		left, right                color.RGBA
	}{
		{"wide.png", pngOf(t, halves(900, 300)), "image/jpeg", 160, red, blue},
		{"tall.jpg", jpegOf(t, halves(300, 900)), "image/jpeg", 160, red, blue},
		{"small.JPEG", jpegOf(t, halves(64, 48)), "image/jpeg", 48, red, blue},
		{"clear.png", pngOf(t, seeThrough), "image/png", 160, clear, blue},
		// The first frame covers only the right half.
		{"moving.gif", moving, "image/png", 160, clear, blue},
		{"lossy.webp", decodeBase64(t, "UklGRjgAAABXRUJQVlA4ICwAAACQAQCdASoIAAQAAgA0JaACdLoAA5gA/vBsr+6L7UVgB/7Kx/6Dv/0Hf7JAAA=="), "image/jpeg", 4,
			color.RGBA{0xc0, 0x20, 0x20, 255}, color.RGBA{0xc0, 0x20, 0x20, 255}},
		{"clear.webp", decodeBase64(t, "UklGRhoAAABXRUJQVlA4TA0AAAAvB8AAEAcQERGIiP4HAA=="), "image/png", 4, clear, clear},
	} {
		picture, contentType, found := thumbnail(t, store, put(t, store, test.name, test.content, nil).ID)
		if !found {
			t.Errorf("%s has no thumbnail", test.name)
			continue
		}
		last := test.side - 1
		if contentType != test.contentType || picture.Bounds() != image.Rect(0, 0, test.side, test.side) ||
			!near(picture, 0, last/2, test.left) || !near(picture, last, last/2, test.right) {
			t.Errorf("%s = %s %v, left %v right %v", test.name, contentType, picture.Bounds(), picture.At(0, last/2), picture.At(last, last/2))
		}
	}
}

func TestThumbnailsStandTheWayThePhotoSays(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "shared"), 10<<20, 10<<20)
	// Red is on the left as stored. These are its sides once upright.
	for orientation, redSide := range map[byte]image.Point{
		1: {0, 80}, 2: {159, 80}, 3: {159, 80}, 4: {0, 80}, 5: {80, 0}, 6: {80, 0}, 7: {80, 159}, 8: {80, 159},
	} {
		picture, _, found := thumbnail(t, store, put(t, store, "photo.jpg", turned(jpegOf(t, halves(320, 240)), orientation), nil).ID)
		if !found || !near(picture, redSide.X, redSide.Y, red) || !near(picture, 159-redSide.X, 159-redSide.Y, blue) {
			t.Errorf("orientation %d isn't upright", orientation)
		}
	}
}

func TestThumbnailsShowTheMiddleOfAWidePictureAndTheTopOfATallOne(t *testing.T) {
	wide, tall := image.Rect(0, 0, 300, 100), image.Rect(0, 0, 100, 300)
	first, middle, last := image.Pt(0, 0), image.Pt(100, 0), image.Pt(200, 0)
	for orientation, corners := range map[int][2]image.Point{
		1: {middle, {}}, 2: {middle, {}}, 3: {middle, {0, 200}}, 4: {middle, {0, 200}},
		5: {first, {0, 100}}, 6: {first, {0, 100}}, 7: {last, {0, 100}}, 8: {last, {0, 100}},
	} {
		for index, stored := range []image.Rectangle{wide, tall} {
			want := image.Rectangle{Min: corners[index], Max: corners[index].Add(image.Pt(100, 100))}
			if got := shownSquare(stored, orientation); got != want {
				t.Errorf("orientation %d of %v shows %v, want %v", orientation, stored, got, want)
			}
		}
	}
	if square := image.Rect(0, 0, 9, 9); shownSquare(square, 6) != square {
		t.Error("a square picture isn't shown whole")
	}
}

func TestImagesThatCantBeMadeSmallerKeepNoThumbnailAndStayShared(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	store := openStore(t, dir, 10<<20, 10<<20)
	progressive := []byte(jpegOf(t, halves(16, 16)))
	at := bytes.Index(progressive, []byte{0xff, 0xc0})
	progressive[at+1] = 0xc2
	binary.BigEndian.PutUint16(progressive[at+5:], 5000)
	binary.BigEndian.PutUint16(progressive[at+7:], 5000)
	for name, content := range map[string]string{
		"bomb.png":        hugePNG(50_000, 50_000),
		"widest.png":      hugePNG(1<<31-1, 1<<31-1),
		"progressive.jpg": string(progressive),
		"cut.png":         pngOf(t, halves(400, 400))[:200],
		"page.png":        "<html></html>",
		"empty.gif":       "",
	} {
		record := put(t, store, name, content, nil)
		if _, _, found := thumbnail(t, store, record.ID); found {
			t.Errorf("%s has a thumbnail", name)
		}
		// It isn't decoded again: the empty thumbnail says so.
		if info, err := os.Stat(filepath.Join(dir, record.ID, thumbnailName)); err != nil || info.Size() != 0 {
			t.Errorf("%s: kept %v, %v", name, info, err)
		}
		if file, _, ok := store.Open(record.ID); !ok {
			t.Errorf("%s isn't shared any more", name)
		} else {
			file.Close()
		}
	}
	// The size alone refuses a bomb, before any of the picture is read.
	for _, size := range [][2]uint32{{50_000, 50_000}, {16_000, 16_000}, {maxPictureSide + 1, 1}, {1, maxPictureSide + 1}} {
		if _, err := encodeThumbnail(bytes.NewReader([]byte(hugePNG(size[0], size[1])))); !errors.Is(err, errNoThumbnail) {
			t.Errorf("%v = %v", size, err)
		}
	}
	if _, err := encodeThumbnail(bytes.NewReader(progressive)); !errors.Is(err, errNoThumbnail) {
		t.Errorf("progressive = %v", err)
	}
	for _, name := range []string{"drawing.svg", "photo.avif", "notes.txt", thumbnailName} {
		record := put(t, store, name, pngOf(t, halves(4, 4)), nil)
		if _, _, found := thumbnail(t, store, record.ID); found {
			t.Errorf("%s has a thumbnail", name)
		}
		if got := entries(t, filepath.Join(dir, record.ID)); len(got) != 1 {
			t.Errorf("%s keeps %v", name, got)
		}
	}
}

func TestThumbnailsLastUntilTheFileIsDeleted(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	content := pngOf(t, halves(400, 400))
	store := openStore(t, dir, 1<<20, int64(len(content))*2)
	first := put(t, store, "a.png", content, nil)
	second := put(t, store, "b.png", content, nil)

	for _, record := range []Record{first, second} {
		if _, _, found := thumbnail(t, store, record.ID); !found {
			t.Fatal("no thumbnail")
		}
	}
	made, err := os.Stat(filepath.Join(dir, first.ID, thumbnailName))
	if err != nil || made.Mode().Perm() != 0o600 || len(entries(t, filepath.Join(dir, incomingName))) != 0 {
		t.Fatalf("made %v, %v", made, err)
	}
	store.Close()

	store = openStore(t, dir, 1<<20, int64(len(content))*2)
	if _, _, found := thumbnail(t, store, first.ID); !found || len(store.List()) != 2 {
		t.Fatal("the thumbnail didn't outlast a restart")
	}
	if again, err := os.Stat(filepath.Join(dir, first.ID, thumbnailName)); err != nil || !again.ModTime().Equal(made.ModTime()) {
		t.Fatalf("made again: %v, %v", again, err)
	}
	if _, _, err := store.Delete([]string{first.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, first.ID)); !os.IsNotExist(err) {
		t.Fatalf("deleted folder kept: %v", err)
	}
	if _, _, found := thumbnail(t, store, first.ID); found {
		t.Fatal("a deleted file still has a thumbnail")
	}
	// A thumbnail finished after its file was deleted is dropped.
	if err := store.keepThumbnail(first.ID, picture(content)); err == nil {
		t.Fatal("kept a deleted file's thumbnail")
	}
	if got := entries(t, dir); len(got) != 3 || len(entries(t, filepath.Join(dir, incomingName))) != 0 {
		t.Fatalf("left %v", got)
	}
	// Thumbnails don't count toward the total.
	put(t, store, "c.png", content, nil)
}

func picture(content string) *pictureReader {
	return &pictureReader{ctx: context.Background(), data: strings.NewReader(content)}
}

func TestDecodingTakesNoMoreThanPlanned(t *testing.T) {
	// The row buffers of one very wide row are as large as its picture.
	for _, interlace := range []byte{0, 1} {
		row := blankPNG(t, 27_962_026, 1, 16, interlace)
		if allocated := allocatedBy(func() {
			if _, err := encodeThumbnail(strings.NewReader(row)); !errors.Is(err, errNoThumbnail) {
				t.Errorf("one wide row = %v", err)
			}
		}); allocated > 1<<20 {
			t.Errorf("refusing one wide row took %d bytes", allocated)
		}
	}
	colors := image.NewPaletted(image.Rect(0, 0, 1500, 1500), color.Palette{red, blue})
	for name, content := range map[string]string{
		"png":               blankPNG(t, 1500, 1500, 8, 0),
		"interlaced png":    blankPNG(t, 1500, 1500, 8, 1),
		"16-bit png":        blankPNG(t, 1500, 1500, 16, 0),
		"16-bit interlaced": blankPNG(t, 1500, 1500, 16, 1),
		"wide interlaced":   blankPNG(t, maxPictureSide, 3, 16, 1),
		"tall interlaced":   blankPNG(t, 3, maxPictureSide, 16, 1),
		"jpeg":              jpegOf(t, halves(1500, 1500)),
		"gif":               encoded(t, func(w io.Writer) error { return gif.Encode(w, colors, nil) }),
	} {
		plan, err := planDecode(strings.NewReader(content))
		if err != nil {
			t.Fatal(name, err)
		}
		allocated := allocatedBy(func() {
			if _, err := encodeThumbnail(strings.NewReader(content)); err != nil {
				t.Error(name, err)
			}
		})
		if allocated > plan.memory {
			t.Errorf("%s took %d bytes, planned %d", name, allocated, plan.memory)
		}
	}
}

func allocatedBy(run func()) int64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	run()
	runtime.ReadMemStats(&after)
	return int64(after.TotalAlloc - before.TotalAlloc)
}

func TestASlowDecodeHoldsUpNoRequestAndNoDelete(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "shared"), 1<<20, 1<<20)
	store.decoding <- struct{}{} // another image is being decoded
	kept := put(t, store, "a.png", pngOf(t, halves(40, 40)), nil)
	deleted := put(t, store, "b.png", pngOf(t, halves(40, 40)), nil)
	start := time.Now()
	if _, _, found := thumbnail(t, store, kept.ID); found {
		t.Fatal("got a thumbnail nothing made")
	}
	if waited := time.Since(start); waited > thumbnailWait+time.Second {
		t.Fatalf("waited %v", waited)
	}
	start = time.Now()
	if _, _, err := store.Delete([]string{deleted.ID}); err != nil || time.Since(start) > time.Second {
		t.Fatalf("delete took %v: %v", time.Since(start), err)
	}
	<-store.decoding
	if _, _, found := thumbnail(t, store, kept.ID); !found {
		t.Fatal("the thumbnail wasn't made once its turn came")
	}
}

func TestOnlyAnImagesOwnFaultIsRemembered(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	store := openStore(t, dir, 1<<20, 1<<20)
	content := pngOf(t, halves(400, 400))
	record := put(t, store, "a.png", content, nil)
	if _, _, found := thumbnail(t, store, record.ID); !found {
		t.Fatal("no thumbnail")
	}
	kept := filepath.Join(dir, record.ID, thumbnailName)
	if err := os.Remove(kept); err != nil {
		t.Fatal(err)
	}
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	late, unread := picture(content), picture(content)
	late.ctx = ended
	unread.data = &failingReader{strings.NewReader(content), 300}
	for name, original := range map[string]*pictureReader{"out of time": late, "unreadable": unread} {
		if err := store.keepThumbnail(record.ID, original); err == nil {
			t.Errorf("%s made a thumbnail", name)
		}
		if _, err := os.Stat(kept); !os.IsNotExist(err) {
			t.Errorf("%s was remembered: %v", name, err)
		}
	}
	if _, _, found := thumbnail(t, store, record.ID); !found {
		t.Fatal("it wasn't tried again")
	}
	// An image that keeps running out of time isn't tried for ever.
	if err := os.Remove(kept); err != nil {
		t.Fatal(err)
	}
	for try := 1; try <= thumbnailTries; try++ {
		overdue, cancel := context.WithDeadline(context.Background(), time.Now())
		slow := picture(content)
		slow.ctx = overdue
		err := store.keepThumbnail(record.ID, slow)
		cancel()
		_, statErr := os.Stat(kept)
		if !errors.Is(err, context.DeadlineExceeded) || os.IsNotExist(statErr) != (try < thumbnailTries) {
			t.Fatalf("try %d = %v, kept %v", try, err, statErr)
		}
	}
	if _, _, found := thumbnail(t, store, record.ID); found || len(store.late) != 0 {
		t.Fatalf("after the last try: found %v, counting %v", found, store.late)
	}
}

// endlessJPEG is a small progressive JPEG whose scans take minutes to decode.
func endlessJPEG() string {
	segment := func(marker byte, data ...byte) string {
		return "\xff" + string([]byte{marker, 0, byte(len(data) + 2)}) + string(data)
	}
	// Each scan skips all 140,625 blocks of 3000 by 3000 grey pixels, as runs
	// of 32,767: one 0 bit, then fourteen 1 bits.
	scan := segment(0xda, 1, 1, 0, 1, 1, 0) + "\x7f\xfe\xff\x00\xfd\xff\x00\xfb\xff\x00\xf7\xff\x00\xff\x00"
	return "\xff\xd8" + segment(0xc2, 8, 3000>>8, 3000&0xff, 3000>>8, 3000&0xff, 1, 1, 0x11, 0) +
		segment(0xc4, append([]byte{0x10, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, 0xe0)...) + strings.Repeat(scan, 30_000)
}

func TestDeletingAnImageEndsItsDecodeAndLetsTheNextStart(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "shared"), 4<<20, 4<<20)
	before := debug.SetMemoryLimit(-1)
	slow := put(t, store, "slow.jpg", endlessJPEG(), nil)
	next := put(t, store, "next.png", pngOf(t, halves(40, 40)), nil)
	for deadline := time.Now().Add(5 * time.Second); debug.SetMemoryLimit(-1) != processMemory; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the decode didn't hold the process to its memory")
		}
	}
	// Long enough that it is under way, and far from done.
	time.Sleep(200 * time.Millisecond)
	store.mu.Lock()
	ended := store.making[slow.ID].done
	store.mu.Unlock()
	if ended == nil {
		t.Fatal("the slow image was decoded already")
	}
	if _, _, err := store.Delete([]string{slow.ID}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("a deleted image is still being decoded")
	}
	if _, _, found := thumbnail(t, store, next.ID); !found {
		t.Fatal("the next image has no thumbnail")
	}
	store.Close()
	if after := debug.SetMemoryLimit(-1); after != before {
		t.Fatalf("memory limit = %d, was %d", after, before)
	}
}

// failingReader fails like a bad disk once it would read past limit.
type failingReader struct {
	*strings.Reader
	limit int64
}

func (r *failingReader) Read(buffer []byte) (int, error) {
	at := r.Size() - int64(r.Len())
	if at >= r.limit {
		return 0, errors.New("input/output error")
	}
	return r.Reader.Read(buffer[:min(int64(len(buffer)), r.limit-at)])
}

func FuzzJPEGThumbnail(f *testing.F) {
	var output bytes.Buffer
	_ = jpeg.Encode(&output, halves(16, 16), nil)
	f.Add([]byte(turned(output.String(), 6)))
	f.Fuzz(func(t *testing.T, data []byte) { _, _ = encodeThumbnail(bytes.NewReader(data)) })
}
