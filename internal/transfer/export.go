package transfer

import (
	"archive/zip"
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/davstore"
)

// Export is a file that has not been written yet.
type Export struct {
	Name, Type string
	// Write can take long. It asks for the data a bit at a time.
	Write func(ctx context.Context, w io.Writer) error
}

// Collection exports one calendar or address book of the user. day is part of
// the name.
func (s *Service) Collection(ctx context.Context, userID int64, kind *davstore.Kind, id int64, day time.Time) (Export, error) {
	list, err := s.store.Named(ctx, userID, kind, id)
	if err != nil {
		return Export{}, err
	}
	if id == 0 || len(list) == 0 {
		return Export{}, davstore.ErrNoCollection
	}
	c := list[0]
	kindOfFile, _, _ := strings.Cut(kind.ContentType, ";")
	return Export{fileName(c.Name, map[string]bool{}, dated(day)+ending(kind)), kindOfFile + "; charset=utf-8", func(ctx context.Context, w io.Writer) error {
		return s.write(ctx, w, c, day)
	}}, nil
}

// Everything exports all calendars and address books as a ZIP file.
func (s *Service) Everything(ctx context.Context, userID int64, day time.Time) (Export, error) {
	list, err := s.store.Named(ctx, userID, nil, 0)
	if err != nil {
		return Export{}, err
	}
	if len(list) == 0 {
		return Export{}, davstore.ErrNoLogin
	}
	return Export{"Scrinium" + dated(day) + ".zip", "application/zip", func(ctx context.Context, w io.Writer) error {
		archive := zip.NewWriter(w)
		used := map[string]bool{}
		for _, c := range list {
			file, err := archive.CreateHeader(&zip.FileHeader{Name: fileName(c.Name, used, ending(c.Kind)), Method: zip.Deflate, Modified: day})
			if err != nil {
				return err
			}
			if err := s.write(ctx, file, c, day); err != nil {
				return err
			}
		}
		return archive.Close()
	}}, nil
}

func (s *Service) write(ctx context.Context, w io.Writer, c davstore.Named, now time.Time) error {
	out := bufio.NewWriterSize(w, 64<<10)
	each := func(see func(data string) error) error {
		return s.store.Each(ctx, c.ID, func(_ int64, data string) error { return see(data) })
	}
	if c.Kind != calendar.Kind {
		if err := each(func(data string) error {
			_, err := out.WriteString(vcard.ForFile(data))
			return err
		}); err != nil {
			return err
		}
		return out.Flush()
	}
	f := ics.File{Name: c.Name, Color: c.Color, Now: now}
	if err := each(func(data string) error { f.Look(data); return nil }); err != nil {
		return err
	}
	if err := f.Begin(out); err != nil {
		return err
	}
	if err := each(func(data string) error { return f.Add(out, data) }); err != nil {
		return err
	}
	if err := f.End(out); err != nil {
		return err
	}
	return out.Flush()
}

func dated(day time.Time) string { return " " + day.Format(time.DateOnly) }

func ending(kind *davstore.Kind) string { return kind.Ending }

// fileName makes a name that every system accepts, and that is not used yet.
func fileName(name string, used map[string]bool, end string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	if name = strings.Trim(name, " ."); name == "" {
		name = "_"
	}
	for n, base := 2, name; used[strings.ToLower(name+end)]; n++ {
		name = fmt.Sprintf("%s (%d)", base, n)
	}
	used[strings.ToLower(name+end)] = true
	return name + end
}
