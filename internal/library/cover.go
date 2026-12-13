package library

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sqlite"
	_ "golang.org/x/image/webp"

	"github.com/MaLuns/faro/locales"
)

const maxCoverBytes = 25 << 20

// A saved book carries only the filename. Keep a selection in memory until
// the form is saved so cancelling it never leaves a file behind.
type Cover struct {
	bookID  int64 // Origin of a loaded selection, including an empty one.
	name    string
	pending string
}

func (c Cover) Empty() bool { return c.name == "" }

// PendingSize is the number of bytes ready to save in the crop dialog.
func (c Cover) PendingSize() int { return len(c.pending) }

func readImage(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxCoverBytes+1))
}

func NewCover(data []byte) (Cover, error) {
	name, err := coverFilename(data)
	if err != nil {
		return Cover{}, err
	}
	return Cover{name: name, pending: string(data)}, nil
}

func coverFilename(data []byte) (string, error) {
	cfg, format, err := coverConfig(data)
	if err != nil {
		return "", err
	}
	if cfg.Width > MaxCoverWidth || cfg.Height > maxCoverHeight {
		return "", errors.New(locales.LibraryCoverPixels())
	}
	return fmt.Sprintf("%x.%s", sha256.Sum256(data), format), nil
}

// Check encoded size and pixel count before a bitmap is allocated. This also
// applies to covers in imported book backups.
func coverConfig(data []byte) (image.Config, string, error) {
	if len(data) > maxCoverBytes {
		return image.Config{}, "", errors.New(locales.LibraryCoverSize())
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg" && format != "webp") {
		return image.Config{}, "", errors.New(locales.LibraryCoverType())
	}
	if cfg.Height <= 0 || cfg.Width <= 0 || cfg.Width > 50_000_000/cfg.Height {
		return image.Config{}, "", errors.New(locales.LibraryCoverPixels())
	}
	return cfg, format, nil
}

var coverName = regexp.MustCompile(`^[0-9a-f]{64}\.(png|jpeg|webp)$`)

func coverPath(name string) (string, error) {
	if !coverName.MatchString(name) {
		return "", errors.New(locales.LibraryCoverUnavailable())
	}
	root, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "covers", name), nil
}

func (c Cover) Bytes() ([]byte, error) {
	if c.Empty() {
		return nil, nil
	}
	if c.pending != "" {
		return []byte(c.pending), nil
	}
	path, err := coverPath(c.name)
	if err != nil {
		return nil, err
	}
	data, err := readImage(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errors.New(locales.LibraryCoverUnavailable())
	}
	if err != nil {
		return nil, err
	}
	name, err := coverFilename(data)
	if err != nil || name != c.name {
		return nil, errors.New(locales.LibraryCoverUnavailable())
	}
	return data, nil
}

func (c Cover) save() error {
	if c.pending == "" {
		// Reusing another book's file requires that it still exists.
		_, err := c.Bytes()
		return err
	}
	path, err := coverPath(c.name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeAtomic(path, func(f *os.File) error {
		_, err := f.WriteString(c.pending)
		return err
	})
}

// Publish a new image only after all book edits have succeeded, but before
// committing its reference. Keep the previous file until the commit succeeds.
func writeBook(db *sqlite.DB, b *Book, write func(*sqlite.Tx) error) error {
	// Editing metadata from an older snapshot must not undo a cover change.
	if b.ID != 0 && b.Cover.bookID == b.ID {
		return db.TransactionFunc(context.Background(), write)
	}
	var previous string
	var published bool
	err := db.TransactionFunc(context.Background(), func(tx *sqlite.Tx) error {
		if b.ID != 0 {
			rows, err := tx.Query("DELETE FROM book_covers WHERE book_id=? AND filename<>? RETURNING filename", b.ID, b.Cover.name)
			if err != nil {
				return err
			}
			if len(rows.Values) > 0 {
				previous = rows.Values[0][0].(string)
			}
		}
		if err := write(tx); err != nil || b.Cover.Empty() {
			return err
		}
		if _, err := tx.Execute("INSERT OR IGNORE INTO book_covers(book_id,filename) VALUES (?,?)", b.ID, b.Cover.name); err != nil {
			return err
		}
		if err := b.Cover.save(); err != nil {
			return err
		}
		published = b.Cover.pending != ""
		return nil
	})
	if err == nil {
		removeUnusedCover(db, previous)
	} else if published {
		removeUnusedCover(db, b.Cover.name)
	}
	return err
}

// Serialize cleanup with other writers. Books in the recycle bin still count.
func removeUnusedCover(db *sqlite.DB, name string) {
	if name == "" {
		return
	}
	err := db.TransactionFunc(context.Background(), func(tx *sqlite.Tx) error {
		rows, err := tx.Query("SELECT 1 FROM book_covers WHERE filename=? LIMIT 1", name)
		if err != nil || len(rows.Values) != 0 {
			return err
		}
		path, err := coverPath(name)
		if err != nil {
			return err
		}
		return os.Remove(path)
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("clean up cover: %v", err)
	}
}
