package api

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Dominga/cards/internal/files"
	"github.com/Dominga/cards/internal/store"
	"github.com/Dominga/cards/internal/web"
)

// attachmentJSON is a file on a card as the API shows it.
type attachmentJSON struct {
	ID       int64  `json:"id"`
	CardID   int64  `json:"card_id"`
	FileName string `json:"file_name"`
	MimeType string `json:"mime_type"`
	Size     int64  `json:"size"`
	// Image is true when the file shows in the card; anything else is only downloaded.
	Image bool   `json:"image"`
	URL   string `json:"url"`
	// CreatedBy is 0 once the uploading user is gone.
	CreatedBy int64  `json:"created_by"`
	CreatedAt string `json:"created_at"`
}

// inline are the types a browser may show inside the card. Everything else
// is downloaded: a page or a script of a user must never run on the origin
// of the app.
var inline = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/gif":  true,
	"image/webp": true,
}

func toAttachmentJSON(a *store.Attachment) attachmentJSON {
	// The random part of the stored name tells the copies of a file apart. A
	// browser keeps a file for a long time once it has it, and the id of a
	// removed file can be given to the next one.
	version := strings.SplitN(a.StoredName, ".", 2)[0]
	return attachmentJSON{
		ID:        a.ID,
		CardID:    a.CardID,
		FileName:  a.FileName,
		MimeType:  a.MimeType,
		Size:      a.Size,
		Image:     inline[a.MimeType],
		URL:       fmt.Sprintf("/api/v1/attachments/%d?v=%s", a.ID, version),
		CreatedBy: a.CreatedBy,
		CreatedAt: a.CreatedAt,
	}
}

// envelope is what a multipart body carries around the file itself.
const envelope = 64 << 10

// uploadAttachment adds one file to a card: the multipart field "file".
func (s *Server) uploadAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	card, ok := s.visibleCard(w, r, id)
	if !ok {
		return
	}

	limit := s.cfg.MaxAttachmentBytes
	r.Body = http.MaxBytesReader(w, r.Body, limit+envelope)
	parts, err := r.MultipartReader()
	if err != nil {
		badRequest(w, errors.New("the body is not a file"))
		return
	}
	var part *multipart.Part
	for {
		if part, err = parts.NextPart(); err != nil {
			var over *http.MaxBytesError
			switch {
			case errors.Is(err, io.EOF):
				web.Error(w, http.StatusBadRequest, "validation", "The file is required.")
			case errors.As(err, &over):
				// What surrounds the file in the body counts towards the limit too.
				s.tooLarge(w)
			default:
				badRequest(w, err)
			}
			return
		}
		if part.FormName() == "file" {
			break
		}
	}
	defer part.Close()

	// The type comes from what the file holds; what the browser calls it
	// stands only for a file whose content tells nothing.
	head := bufio.NewReaderSize(part, 512)
	peek, _ := head.Peek(512)
	fileName := fileName(part.FileName())
	attachment := &store.Attachment{
		CardID:     card.ID,
		FileName:   fileName,
		MimeType:   contentType(http.DetectContentType(peek), part.Header.Get("Content-Type")),
		CreatedBy:  current(r).ID,
		StoredName: files.Name(files.Extension(fileName)),
	}
	size, err := s.files.Create(attachment.StoredName, head)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if size == 0 || size > limit {
		// Nothing refers to the file: it must not stay.
		s.files.Remove(attachment.StoredName)
		if size == 0 {
			web.Error(w, http.StatusBadRequest, "validation", "The file is empty.")
		} else {
			s.tooLarge(w)
		}
		return
	}
	attachment.Size = size
	if err := s.store.AddAttachment(r.Context(), attachment); err != nil {
		// The note of the file is not there: the file must not stay either.
		s.files.Remove(attachment.StoredName)
		s.fail(w, r, err)
		return
	}
	web.JSON(w, http.StatusCreated, toAttachmentJSON(attachment))
}

// tooLarge answers a file over the limit of the configuration.
func (s *Server) tooLarge(w http.ResponseWriter) {
	limit := s.cfg.MaxAttachmentBytes
	message := fmt.Sprintf("The file is larger than %d bytes.", limit)
	if limit >= 1<<20 {
		message = fmt.Sprintf("The file is larger than %d MB.", limit>>20)
	}
	web.Error(w, http.StatusRequestEntityTooLarge, "too_large", message)
}

// fileName is what a user called a file, made safe to show and to send back.
func fileName(name string) string {
	// Windows writes a path with backslashes; a name is only its last part.
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "file"
	}
	if utf8.RuneCountInString(name) > maxFileName {
		runes := []rune(name)
		name = string(runes[:maxFileName])
	}
	return name
}

// maxFileName is how much of the name of a file is kept.
const maxFileName = 120

var mediaType = regexp.MustCompile(`^[a-z0-9][a-z0-9!#$&^_.+-]*/[a-z0-9][a-z0-9!#$&^_.+-]*$`)

// contentType names the type of a file as it is stored and sent back.
func contentType(detected, declared string) string {
	if typ := plainType(detected); typ != "" && typ != "application/octet-stream" {
		return typ
	}
	if typ := plainType(declared); typ != "" {
		return typ
	}
	return "application/octet-stream"
}

// plainType is a content type without its parameters, in lower case; "" when
// it is not one.
func plainType(value string) string {
	typ, _, _ := strings.Cut(value, ";")
	typ = strings.ToLower(strings.TrimSpace(typ))
	if len(typ) > 100 || !mediaType.MatchString(typ) {
		return ""
	}
	return typ
}

// downloadAttachment answers a stored file. It is seen by those who see its card.
func (s *Server) downloadAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	attachment, err := s.store.AttachmentByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		notFound(w)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if _, ok := s.visibleCard(w, r, attachment.CardID); !ok {
		return
	}
	file, err := s.files.Open(attachment.StoredName)
	if errors.Is(err, fs.ErrNotExist) {
		notFound(w)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer file.Close()

	disposition := "attachment"
	if inline[attachment.MimeType] {
		disposition = "inline"
	}
	var modtime time.Time
	if info, err := file.Stat(); err == nil {
		modtime = info.ModTime()
	}
	w.Header().Set("Content-Type", attachment.MimeType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": attachment.FileName}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// A stored file never changes under its name.
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeContent(w, r, "", modtime, file)
}

// deleteAttachment takes a file off its card.
func (s *Server) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	attachment, err := s.store.AttachmentByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		notFound(w)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if _, ok := s.visibleCard(w, r, attachment.CardID); !ok {
		return
	}
	if err := s.store.DeleteAttachment(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.removeFiles(attachment.StoredName)
	w.WriteHeader(http.StatusNoContent)
}

// removeFiles deletes stored files nobody needs any more, after the database
// has let them go. One that cannot be deleted is logged: nothing refers to
// it any longer.
func (s *Server) removeFiles(names ...string) {
	if err := s.files.Remove(names...); err != nil {
		s.log.Error("could not remove an attachment file", "err", err)
	}
}
