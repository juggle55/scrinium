package accounts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image/png"

	"github.com/juggle55/scrinium/internal/accounts/queries"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	// PictureSide is the width and the height of a picture in pixels: enough for the largest button on sharp screens.
	PictureSide = 160
	// MaxPicture is a little more than a PNG of this size can have.
	MaxPicture = 110_000
)

// ErrNoPicture means that an account shows its icon or its letter.
var ErrNoPicture = errors.New("the account has no picture")

// PictureChange is a picture that comes with an account. The browser makes a PNG of any file, also of an SVG: that
// could have scripts, so it never gets here.
type PictureChange struct {
	// NewPicture is a PNG of 160 x 160 pixels in base64. Without it, the picture stays, and if it is empty, it goes.
	NewPicture *string `json:"newPicture,omitempty"`
}

// PNG checks the picture and writes it anew, so that nothing is left of what else was in the file. It is nil
// without one.
func (p PictureChange) PNG() ([]byte, error) {
	if p.NewPicture == nil || *p.NewPicture == "" {
		return nil, nil
	}
	bad := invalid.New(phrase.BadPicture.Say())
	data, err := base64.StdEncoding.Strict().DecodeString(*p.NewPicture)
	if err != nil || len(data) > MaxPicture {
		return nil, bad
	}
	// Before anything is unpacked, which could be large.
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != PictureSide || config.Height != PictureSide {
		return nil, bad
	}
	picture, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, bad
	}
	var out bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err := encoder.Encode(&out, picture); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// SetPicture stores a PNG from PictureChange for an account of a user, or takes its picture away if data is nil. It
// returns what the account has as its Picture then.
func (s *Store) SetPicture(ctx context.Context, userID, id int64, data []byte) (version string, err error) {
	if data == nil {
		return "", s.q.DeletePicture(ctx, queries.DeletePictureParams{AccountID: id, UserID: userID})
	}
	sum := sha256.Sum256(data)
	version = hex.EncodeToString(sum[:6])
	return version, s.q.PutPicture(ctx, queries.PutPictureParams{Version: version, Png: data, AccountID: id, UserID: userID})
}

// Picture returns the PNG of an account.
func (s *Store) Picture(ctx context.Context, userID, id int64) ([]byte, error) {
	data, err := s.q.Picture(ctx, queries.PictureParams{ID: id, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoPicture
	}
	return data, err
}
