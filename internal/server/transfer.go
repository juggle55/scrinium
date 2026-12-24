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

func (s *server) exportCalendar(w http.ResponseWriter, r *http.Request) {
	s.exportCollection(w, r, access.Calendar, calendar.Kind)
}

func (s *server) exportAddressBook(w http.ResponseWriter, r *http.Request) {
	s.exportCollection(w, r, access.AddressBook, contacts.Kind)
}

func (s *server) exportCollection(w http.ResponseWriter, r *http.Request, asked access.Kind, kind *davstore.Kind) {
	g, err := s.may(r.Context(), access.Read, asked, pathID(r))
	if err != nil {
		fail(w, err)
		return
	}
	file, err := s.opts.Transfer.Collection(r.Context(), g.Owner, kind, pathID(r), time.Now())
	download(w, r, file, err)
}

func (s *server) exportEverything(w http.ResponseWriter, r *http.Request) {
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

func (s *server) getImport(w http.ResponseWriter, r *http.Request) {
	respond(w, http.StatusOK, currentImport{s.opts.Transfer.Current(userID(r.Context()))}, nil)
}

// readImport takes files, each as "file" of a form, and stores nothing yet.
func (s *server) readImport(w http.ResponseWriter, r *http.Request) {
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

// mayImport asks about the import in the path. It returns ErrNothing if there is
// none, for example because it has ended by itself.
func (s *server) mayImport(r *http.Request, need access.Level) (owner int64, err error) {
	g, err := s.access.AskImport(userID(r.Context()), need, r.PathValue("id"))
	return g.Owner, err
}

// importInto also asks about the collections that the entries go into.
func (s *server) importInto(r *http.Request, need access.Level, targets []transfer.Target) (owner int64, err error) {
	if owner, err = s.mayImport(r, need); err != nil {
		return 0, noImport(err)
	}
	for _, t := range targets {
		if t.CollectionID != 0 {
			if _, err := s.may(r.Context(), access.Write, access.Collection, t.CollectionID); err != nil {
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

func (s *server) previewImport(w http.ResponseWriter, r *http.Request) {
	var req importPreviewRequest
	if err := readLargeJSON(w, r, &req, maxTargets); err != nil {
		fail(w, err)
		return
	}
	owner, err := s.importInto(r, access.Read, req.Targets)
	if err != nil {
		fail(w, err)
		return
	}
	previews, err := s.opts.Transfer.Preview(r.Context(), owner, r.PathValue("id"), req.Targets)
	respond(w, http.StatusOK, previews, err)
}

// maxTargets is enough for a ZIP file with hundreds of calendars.
const maxTargets = 512 << 10

func (s *server) startImport(w http.ResponseWriter, r *http.Request) {
	var req transfer.Start
	if err := readLargeJSON(w, r, &req, maxTargets); err != nil {
		fail(w, err)
		return
	}
	owner, err := s.importInto(r, access.Write, req.Targets)
	if err != nil {
		fail(w, err)
		return
	}
	current, err := s.opts.Transfer.Start(r.Context(), owner, r.PathValue("id"), req)
	respond(w, http.StatusOK, current, err)
}

func (s *server) undoImport(w http.ResponseWriter, r *http.Request) {
	owner, err := s.mayImport(r, access.Write)
	if err != nil {
		fail(w, noImport(err))
		return
	}
	current, err := s.opts.Transfer.Undo(owner, r.PathValue("id"))
	respond(w, http.StatusOK, current, err)
}

// stopImport ends an import, or forgets one that does not run.
func (s *server) stopImport(w http.ResponseWriter, r *http.Request) {
	owner, err := s.mayImport(r, access.Write)
	if err == nil {
		err = s.opts.Transfer.Stop(owner, r.PathValue("id"))
	} else if errors.Is(err, access.ErrNothing) {
		err = nil // it has stopped already
	}
	respond(w, http.StatusNoContent, nil, err)
}
