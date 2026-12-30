package accounts

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"testing"

	"github.com/juggle55/scrinium/internal/invalid"
)

func pngOf(t *testing.T, width, height int, at func(x, y int) color.Color) []byte {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		for y := range height {
			m.Set(x, y, at(x, y))
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, m); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func red(int, int) color.Color { return color.NRGBA{200, 30, 30, 128} }

func TestPictureChange(t *testing.T) {
	t.Parallel()
	good := pngOf(t, PictureSide, PictureSide, red)
	of := func(data []byte) PictureChange {
		text := base64.StdEncoding.EncodeToString(data)
		return PictureChange{&text}
	}
	// A note of the file, before its last part, and something after its end.
	note := []byte("tEXtComment\x00<script>")
	part := binary.BigEndian.AppendUint32(nil, uint32(len(note)-4))
	part = binary.BigEndian.AppendUint32(append(part, note...), crc32.ChecksumIEEE(note))
	noted := append(append(bytes.Clone(good[:len(good)-12]), part...), good[len(good)-12:]...)
	for what, data := range map[string][]byte{"clean": good, "with a note": noted, "with more after it": append(bytes.Clone(good), "<script>"...)} {
		got, err := of(data).PNG()
		if err != nil {
			t.Errorf("%s: %v", what, err)
			continue
		}
		if bytes.Contains(got, []byte("script")) {
			t.Errorf("%s: it is still there", what)
		}
		if m, err := png.Decode(bytes.NewReader(got)); err != nil || color.NRGBAModel.Convert(m.At(5, 5)) != red(5, 5) {
			t.Errorf("%s: it looks different: %v", what, err)
		}
	}
	// The largest one that there can be.
	noise := pngOf(t, PictureSide, PictureSide, func(int, int) color.Color {
		n := rand.Uint32()
		return color.NRGBA{uint8(n), uint8(n >> 8), uint8(n >> 16), uint8(n>>24) | 1}
	})
	if got, err := of(noise).PNG(); err != nil || len(got) > MaxPicture {
		t.Errorf("noise: %d bytes of %d, %v", len(got), len(noise), err)
	}

	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewGray(image.Rect(0, 0, PictureSide, PictureSide)), nil); err != nil {
		t.Fatal(err)
	}
	var refused *invalid.Error
	for what, data := range map[string][]byte{
		"an SVG":        []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="160" height="160"><script>alert(1)</script></svg>`),
		"a JPEG":        photo.Bytes(),
		"cut off":       good[:len(good)/2],
		"too small":     pngOf(t, PictureSide-1, PictureSide, red),
		"too large":     pngOf(t, 4000, 4000, red),
		"much too long": append(bytes.Clone(good), make([]byte, MaxPicture)...),
	} {
		if got, err := of(data).PNG(); !errors.As(err, &refused) || got != nil {
			t.Errorf("%s: %d bytes, %v", what, len(got), err)
		}
	}
	text, empty := "not base64!", ""
	if _, err := (PictureChange{&text}).PNG(); !errors.As(err, &refused) {
		t.Error(err)
	}
	for _, none := range []PictureChange{{}, {&empty}} {
		if got, err := none.PNG(); got != nil || err != nil {
			t.Errorf("%v: %v %v", none, got, err)
		}
	}
}

func TestSetPicture(t *testing.T) {
	t.Parallel()
	s, database := newStore(t)
	a, err := s.Create(t.Context(), 1, Settings{Name: "A", Enabled: true, Mail: mailSettings()}, MailPassword("x"))
	if err != nil {
		t.Fatal(err)
	}
	check := func(version, data string) {
		t.Helper()
		now, err := s.Get(t.Context(), 1, a.ID)
		if err != nil || now.Picture != version {
			t.Errorf("version %q, want %q: %v", now.Picture, version, err)
		}
		got, err := s.Picture(t.Context(), 1, a.ID)
		if string(got) != data || (data == "") != errors.Is(err, ErrNoPicture) {
			t.Errorf("%q, want %q: %v", got, data, err)
		}
	}
	set := func(userID int64, data []byte) string {
		t.Helper()
		version, err := s.SetPicture(t.Context(), userID, a.ID, data)
		if err != nil {
			t.Fatal(err)
		}
		return version
	}
	check("", "")
	one := set(1, []byte("one"))
	check(one, "one")
	two := set(1, []byte("two"))
	if two == one {
		t.Error("another picture has the same version")
	}
	// Someone else changes nothing, and gets nothing.
	set(2, []byte("three"))
	set(2, nil)
	check(two, "two")
	if _, err := s.Picture(t.Context(), 2, a.ID); !errors.Is(err, ErrNoPicture) {
		t.Error(err)
	}
	// Other changes leave it alone.
	if now, err := s.Update(t.Context(), 1, a.ID, func(in *Settings) error { in.Icon = IconHome; return nil }, Passwords{}); err != nil || now.Picture != two {
		t.Errorf("%q %v", now.Picture, err)
	}
	if version := set(1, nil); version != "" {
		t.Error(version)
	}
	check("", "")
	set(1, []byte("one"))
	if err := s.Delete(t.Context(), 1, a.ID); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := database.QueryRow(`SELECT COUNT(*) FROM account_pictures`).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d are left, %v", left, err)
	}
}
