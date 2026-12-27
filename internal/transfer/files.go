// Package transfer brings events and contacts in from files, and saves the
// user's own as files.
package transfer

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	// MaxUpload limits the files of one import together, in bytes.
	MaxUpload   = 50 << 20
	maxUnpacked = 200 << 20
	maxFiles    = 2000 // in a ZIP file
	maxEntries  = 20_000
	maxProblems = 100 // that are listed
)

// Upload is a file that the user has chosen.
type Upload struct {
	Name string
	Data []byte
}

// source is what goes into one calendar or address book.
type source struct {
	kind *davstore.Kind
	contentline.Contents
	columns []string // of a CSV file that nobody understands
}

// TooLarge is the error for files above the limits.
func TooLarge() error {
	return invalid.New(phrase.ImportFileSize.Say(strconv.Itoa(MaxUpload>>20), strconv.Itoa(maxUnpacked>>20)))
}

// read takes files apart.
func read(files []Upload, now time.Time) (sources []source, err error) {
	r := reader{now: now, left: maxUnpacked}
	for _, f := range files {
		if err := r.file(f, true); err != nil {
			return nil, err
		}
	}
	entries, problems := 0, 0
	for _, s := range r.sources {
		entries += len(s.Entries)
		problems += len(s.Problems)
	}
	if entries > maxEntries {
		return nil, invalid.New(phrase.ImportTooMany.Say(strconv.Itoa(maxEntries)))
	}
	if entries+problems == 0 {
		return nil, invalid.New(phrase.ImportNoFile.Say())
	}
	return r.sources, nil
}

type reader struct {
	now     time.Time
	left    int64 // bytes to unpack
	sources []source
	singles map[*davstore.Kind]int // where files with one entry go, as index + 1
}

func (r *reader) file(f Upload, unpack bool) error {
	if bytes.HasPrefix(f.Data, []byte("PK\x03\x04")) {
		if !unpack {
			return nil // a ZIP file in another one
		}
		return r.zip(f)
	}
	name := cleanName(f.Name)
	text := Decode(f.Data)
	head := strings.ToUpper(text[:min(len(text), 4096)])
	switch {
	case strings.Contains(head, "BEGIN:VCALENDAR"):
		r.add(source{kind: calendar.Kind, Contents: ics.ReadFile(text, r.now)}, name)
		r.add(source{kind: calendar.TaskKind, Contents: ics.ReadTasks(text, r.now)}, name)
	case strings.Contains(head, "BEGIN:VCARD"):
		r.add(source{kind: contacts.Kind, Contents: vcard.ReadFile(text)}, name)
	case strings.EqualFold(path.Ext(f.Name), ".csv"):
		if contents, columns, ok := readCSV(text, r.now); ok {
			r.add(source{kind: contacts.Kind, Contents: contents, columns: columns}, name)
		}
	}
	return nil
}

func (r *reader) zip(f Upload) error {
	archive, err := zip.NewReader(bytes.NewReader(f.Data), int64(len(f.Data)))
	if err != nil {
		return invalid.New(phrase.ImportBadZip.Say())
	}
	if len(archive.File) > maxFiles {
		return TooLarge()
	}
	for _, file := range archive.File {
		switch strings.ToLower(path.Ext(file.Name)) {
		case ".ics", ".ical", ".ifb", ".vcf", ".vcard", ".csv":
		default:
			continue
		}
		if strings.HasPrefix(file.Name, "__MACOSX/") || strings.HasPrefix(path.Base(file.Name), "._") {
			continue // what macOS adds to each file
		}
		data, err := r.unpack(file)
		if err != nil {
			return err
		}
		if err := r.file(Upload{file.Name, data}, false); err != nil {
			return err
		}
	}
	return nil
}

// unpack does not believe the size that the file claims to have.
func (r *reader) unpack(file *zip.File) ([]byte, error) {
	in, err := file.Open()
	if err != nil {
		return nil, invalid.New(phrase.ImportBadZip.Say())
	}
	defer in.Close()
	data, err := io.ReadAll(io.LimitReader(in, r.left+1))
	if r.left -= int64(len(data)); r.left < 0 {
		return nil, TooLarge()
	}
	if err != nil {
		return nil, invalid.New(phrase.ImportBadZip.Say())
	}
	return data, nil
}

// add keeps what one file has. Some programs write one file for each entry:
// these belong together.
func (r *reader) add(s source, name string) {
	if len(s.Entries)+len(s.Problems)+s.Others == 0 {
		return
	}
	single := s.Name == "" && len(s.Entries)+len(s.Problems) <= 1
	if at := r.singles[s.kind]; single && at > 0 {
		into := &r.sources[at-1]
		into.Entries = append(into.Entries, s.Entries...)
		into.Problems = append(into.Problems, s.Problems...)
		into.Others += s.Others
		into.Name = ""
		return
	}
	if s.Name == "" {
		s.Name = name
	}
	if s.Name = strings.TrimSpace(cut(s.Name, davstore.MaxCollectionName)); !validColor(s.Color) {
		s.Color = ""
	} else {
		s.Color = s.Color[:7] // Apple adds how opaque it is
	}
	r.sources = append(r.sources, s)
	if single {
		if r.singles == nil {
			r.singles = map[*davstore.Kind]int{}
		}
		r.singles[s.kind] = len(r.sources)
	}
}

func validColor(s string) bool {
	if len(s) != 7 && len(s) != 9 || s[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(s[1:], 16, 64)
	return err == nil
}

// cleanName returns what to call a file. It is only shown, never used as a path.
func cleanName(name string) string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	if name = contentline.Line(strings.TrimSuffix(name, path.Ext(name))); name == "." || name == "/" {
		return ""
	}
	return name
}

func cut(s string, length int) string {
	if utf8.RuneCountInString(s) <= length {
		return s
	}
	return string([]rune(s)[:length])
}

// Decode returns the text of a file. Without a mark, what is not UTF-8 comes
// from an old Windows, unless its lines say what they are.
func Decode(data []byte) string {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(data, []byte("\xef\xbb\xbf")):
		data = data[3:]
	case bytes.HasPrefix(data, []byte("\xff\xfe")):
		order = binary.LittleEndian
	case bytes.HasPrefix(data, []byte("\xfe\xff")):
		order = binary.BigEndian
	}
	text := string(data)
	if order != nil {
		units := make([]uint16, 0, len(data)/2)
		for i := 2; i+1 < len(data); i += 2 {
			units = append(units, order.Uint16(data[i:]))
		}
		text = string(utf16.Decode(units))
	} else if !utf8.ValidString(text) && !strings.Contains(strings.ToUpper(text), "CHARSET=") {
		text = vcard.ToUTF8(text, "")
	}
	if !strings.Contains(text, "\n") {
		text = strings.ReplaceAll(text, "\r", "\n") // an old Mac
	}
	// Servers would refuse them, or could not send them again.
	forbidden := func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' }
	if strings.ContainsFunc(text, forbidden) {
		text = strings.Map(func(r rune) rune {
			if forbidden(r) {
				return -1
			}
			return r
		}, text)
	}
	return text
}

var errStopped = errors.New("stopped by the user")
