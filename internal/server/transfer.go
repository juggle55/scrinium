package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/transfer"
)

// --- export --------------------------------------------------------------------------

// exportCalendar sends a calendar as a file.
func (s *server) exportCalendar(w http.ResponseWriter, r *http.Request, in byID) {
	s.exportCollection(w, r, access.Calendar, calendar.Kind, in.ID)
}

// exportAddressBook sends an address book as a file.
func (s *server) exportAddressBook(w http.ResponseWriter, r *http.Request, in byID) {
	s.exportCollection(w, r, access.AddressBook, contacts.Kind, in.ID)
}

func (s *server) exportCollection(w http.ResponseWriter, r *http.Request, asked access.Kind, kind *davstore.Kind, id int64) {
	g, err := s.may(r.Context(), access.Read, asked, id)
	if err != nil {
		fail(w, err)
		return
	}
	file, err := s.opts.Transfer.Collection(r.Context(), g.Owner, kind, id, time.Now())
	download(w, r, file, err)
}

// exportEverything sends all calendars and address books in one file.
func (s *server) exportEverything(w http.ResponseWriter, r *http.Request, _ none) {
	file, err := s.opts.Transfer.Everything(r.Context(), userID(r.Context()), time.Now())
	download(w, r, file, err)
}

// download sends a file while it is written.
func download(w http.ResponseWriter, r *http.Request, file transfer.Export, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", file.Type)
	h.Set("Content-Disposition", mime.Disposition(false, file.Name))
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox; frame-ancestors 'none'")
	h.Set("Cache-Control", "no-store")
	if err := file.Write(r.Context(), w); err != nil {
		if !errors.Is(err, context.Canceled) && r.Context().Err() == nil {
			slog.Error("export failed", "err", err)
		}
		// Half a file must not look like a whole one.
		panic(http.ErrAbortHandler)
	}
}

// --- import --------------------------------------------------------------------------

// currentImport has nothing if the user has not chosen a file, or an hour ago.
type currentImport struct {
	Import *transfer.Import `json:"import"`
}

func (s *server) getImport(ctx context.Context, _ none) (currentImport, error) {
	return currentImport{s.opts.Transfer.Current(userID(ctx))}, nil
}

// readImport takes files, each as "file" of a form, and stores nothing yet. The answer is
// an Import.
func (s *server) readImport(w http.ResponseWriter, r *http.Request, _ none) {
	r.Body = http.MaxBytesReader(w, r.Body, transfer.MaxUpload+1<<20)
	files, err := readFiles(r)
	if err != nil {
		fail(w, err)
		return
	}
	current, err := s.opts.Transfer.Read(userID(r.Context()), files)
	respond(w, http.StatusCreated, current, err)
}

func readFiles(r *http.Request) (files []transfer.Upload, err error) {
	form, err := r.MultipartReader()
	if err != nil {
		return nil, errBadRequest
	}
	for left := int64(transfer.MaxUpload); ; {
		part, err := form.NextPart()
		if err == io.EOF && len(files) > 0 {
			return files, nil
		}
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, transfer.TooLarge()
		}
		if err != nil || part.FormName() != "file" || len(files) == maxImportFiles {
			return nil, errBadRequest
		}
		data, err := io.ReadAll(io.LimitReader(part, left+1))
		if left -= int64(len(data)); left < 0 || errors.As(err, &tooLarge) {
			return nil, transfer.TooLarge()
		}
		if err != nil {
			return nil, errBadRequest // the upload was interrupted
		}
		files = append(files, transfer.Upload{Name: part.FileName(), Data: data})
	}
}

// maxImportFiles is how many files someone can choose at once.
const maxImportFiles = 500

type importRef struct {
	ID string `path:"id"`
}

type importWith[T any] struct {
	ID   string `path:"id"`
	Body T
}

// mayImport asks about an import. It returns ErrNothing if there is none, for example
// because it has ended by itself.
func (s *server) mayImport(ctx context.Context, need access.Level, id string) (owner int64, err error) {
	g, err := s.access.AskImport(userID(ctx), need, id)
	return g.Owner, err
}

// importInto also asks about the collections that the entries go into, and the accounts that get new ones.
func (s *server) importInto(ctx context.Context, need access.Level, id string, targets []transfer.Target) (owner int64, err error) {
	if owner, err = s.mayImport(ctx, need, id); err != nil {
		return 0, noImport(err)
	}
	for _, t := range targets {
		if t.CollectionID == 0 && t.NewName != "" {
			if _, err := s.may(ctx, access.Write, access.CalendarServer, t.AccountID); err != nil {
				return 0, err
			}
		}
		if t.CollectionID != 0 {
			_, err := s.may(ctx, access.Write, access.Collection, t.CollectionID)
			if errors.Is(err, davstore.ErrReadOnly) {
				kind := calendar.Kind
				if _, err := s.may(ctx, access.Read, access.AddressBook, t.CollectionID); err == nil {
					kind = contacts.Kind
				}
				err = refuse(http.StatusForbidden, transfer.ReadOnly(kind))
			}
			if err != nil {
				return 0, err
			}
		}
	}
	return owner, nil
}

func noImport(err error) error {
	if errors.Is(err, access.ErrNothing) {
		return invalid.New(phrase.ImportGone.Say())
	}
	return err
}

type importPreviewRequest struct {
	Targets []transfer.Target `json:"targets"` // in the order of the sources
}

// maxTargets is enough for a ZIP file with hundreds of calendars.
const maxTargets = 512 << 10

// previewImport says what an import would do.
func (s *server) previewImport(ctx context.Context, in importWith[importPreviewRequest]) ([]transfer.Preview, error) {
	owner, err := s.importInto(ctx, access.Read, in.ID, in.Body.Targets)
	if err != nil {
		return nil, err
	}
	return s.opts.Transfer.Preview(ctx, owner, in.ID, in.Body.Targets)
}

func (s *server) startImport(ctx context.Context, in importWith[transfer.Start]) (current transfer.Import, err error) {
	owner, err := s.importInto(ctx, access.Write, in.ID, in.Body.Targets)
	if err != nil {
		return current, err
	}
	return found(s.opts.Transfer.Start(ctx, owner, in.ID, in.Body))
}

func (s *server) undoImport(ctx context.Context, in importRef) (current transfer.Import, err error) {
	owner, err := s.mayImport(ctx, access.Write, in.ID)
	if err != nil {
		return current, noImport(err)
	}
	return found(s.opts.Transfer.Undo(owner, in.ID))
}

// stopImport ends an import, or forgets one that does not run.
func (s *server) stopImport(ctx context.Context, in importRef) error {
	owner, err := s.mayImport(ctx, access.Write, in.ID)
	if errors.Is(err, access.ErrNothing) {
		return nil // it has stopped already
	}
	if err != nil {
		return err
	}
	return s.opts.Transfer.Stop(owner, in.ID)
}
