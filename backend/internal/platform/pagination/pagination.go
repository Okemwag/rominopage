// Package pagination implements the opaque keyset cursors of SPEC §6.
package pagination

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"
)

const (
	DefaultLimit = 50
	MaxLimit     = 100
)

var ErrInvalidCursor = errors.New("pagination: invalid cursor")

// Cursor is a keyset position. Kind binds it to one listing so a cursor from
// one endpoint cannot be replayed against another.
type Cursor struct {
	Kind string    `json:"k"`
	At   time.Time `json:"t"`
	ID   uuid.UUID `json:"i"`
}

func Encode(c Cursor) string {
	raw, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(raw)
}

// Decode parses a cursor for the given kind. An empty string means "first page".
func Decode(s, kind string) (*Cursor, error) {
	if s == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(raw) > 256 {
		return nil, ErrInvalidCursor
	}
	var c Cursor
	if err := json.Unmarshal(raw, &c); err != nil || c.Kind != kind || c.ID == uuid.Nil || c.At.IsZero() {
		return nil, ErrInvalidCursor
	}
	return &c, nil
}

// Params reads limit and cursor from a query string.
type Params struct {
	Limit  int
	Cursor *Cursor
}

var ErrInvalidLimit = errors.New("pagination: limit must be between 1 and 100")

func Parse(q url.Values, kind string) (Params, error) {
	p := Params{Limit: DefaultLimit}
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > MaxLimit {
			return Params{}, ErrInvalidLimit
		}
		p.Limit = n
	}
	c, err := Decode(q.Get("cursor"), kind)
	if err != nil {
		return Params{}, err
	}
	p.Cursor = c
	return p, nil
}
