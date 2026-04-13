package cursor

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Page is an opaque pagination position for lists ordered by (created_at DESC, id DESC).
type Page struct {
	CreatedAt time.Time `json:"ts"`
	ID        uuid.UUID `json:"id"`
}

var ErrInvalid = errors.New("invalid cursor")

// Encode returns a URL-safe opaque cursor string.
func Encode(p Page) (string, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Decode parses a cursor produced by Encode.
func Decode(s string) (Page, error) {
	var p Page
	if s == "" {
		return p, ErrInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return p, ErrInvalid
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, ErrInvalid
	}
	if p.ID == uuid.Nil {
		return p, ErrInvalid
	}
	return p, nil
}
