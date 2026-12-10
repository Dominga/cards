// Package files keeps the uploaded files of the cards in one directory.
package files

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Dir is the directory the uploaded files live in.
type Dir string

// randomBytes is the length of the random part of the name of a stored file.
const randomBytes = 16

// plain is what the name of a stored file looks like: random hex, and the
// plain extension of the file when it has one.
var plain = regexp.MustCompile(`^[0-9a-f]{32}(\.[a-z0-9]{1,8})?$`)

var extension = regexp.MustCompile(`^[a-z0-9]{1,8}$`)

// Extension is the end of a file name, without the dot, when it is short and
// plain; "" otherwise.
func Extension(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	// A name that is only a dot and a word, like .bashrc, has no extension.
	if ext == "" || ext == strings.ToLower(name) {
		return ""
	}
	ext = strings.TrimPrefix(ext, ".")
	if extension.MatchString(ext) {
		return ext
	}
	return ""
}

// Name is a fresh name for a stored file with that extension. It is random:
// nothing on disk is called the way a user called it.
func Name(ext string) string {
	buf := make([]byte, randomBytes)
	if _, err := rand.Read(buf); err != nil {
		panic("the system source of random bytes is out: " + err.Error())
	}
	name := hex.EncodeToString(buf)
	if ext != "" {
		name += "." + ext
	}
	return name
}

// Path is where a stored file lies.
func (d Dir) Path(name string) string { return filepath.Join(string(d), name) }

// Create writes what r holds to a new file called name and returns its size.
// The name must be fresh: an existing file is never written over.
func (d Dir) Create(name string, r io.Reader) (int64, error) {
	file, err := os.OpenFile(d.Path(name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, fmt.Errorf("create the attachment file: %w", err)
	}
	size, err := io.Copy(file, r)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return size, err
}

// Open opens a stored file for reading. Anything that is not named the way
// stored files are does not exist, whatever lies in the directory.
func (d Dir) Open(name string) (*os.File, error) {
	if !plain.MatchString(name) {
		return nil, fs.ErrNotExist
	}
	return os.Open(d.Path(name))
}

// Remove deletes stored files. A file that is gone already is not an error;
// the first other failure is returned, after every file was tried.
func (d Dir) Remove(names ...string) error {
	var failure error
	for _, name := range names {
		if err := os.Remove(d.Path(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			failure = err
		}
	}
	return failure
}
