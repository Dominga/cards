package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	pngBytes  = append([]byte("\x89PNG\x0d\x0a\x1a\x0a"), bytes.Repeat([]byte{0}, 40)...)
	pdfBytes  = []byte("%PDF-1.4\n1 0 obj\n<< >>\nendobj\n")
	heicBytes = []byte("\x00\x00\x00\x18\x00ftypheic\x00\x00\x00\x00mif1heic")
)

// formField is one field of a multipart body: a plain one, or a file with a name and a type.
type formField struct {
	name        string
	fileName    string
	contentType string
	content     []byte
}

func multipartBody(t *testing.T, fields ...formField) (contentType string, body *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, f := range fields {
		header := make(textproto.MIMEHeader)
		disposition := `form-data; name="` + f.name + `"`
		if f.fileName != "" {
			disposition += `; filename="` + strings.ReplaceAll(f.fileName, `"`, `\"`) + `"`
		}
		header.Set("Content-Disposition", disposition)
		if f.contentType != "" {
			header.Set("Content-Type", f.contentType)
		}
		part, err := w.CreatePart(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(f.content); err != nil {
			t.Fatal(err)
		}
	}
	w.Close()
	return w.FormDataContentType(), &buf
}

// sendBody sends a body as it is, with the cookies of the client and the
// CSRF token given, and returns the answer with its body still open.
func sendBody(t *testing.T, client *http.Client, method, url, contentType string, body io.Reader, csrf string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if csrf != "" && method != http.MethodGet {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

// readBody returns the status and the bytes of an answer.
func readBody(t *testing.T, res *http.Response) (int, []byte) {
	t.Helper()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, data
}

// readJSON decodes the JSON body of an answer, whatever its content type is.
func readJSON(t *testing.T, res *http.Response) reply {
	t.Helper()
	status, data := readBody(t, res)
	body := map[string]any{}
	if len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &body); err != nil {
			t.Fatalf("%s %s: body is not JSON: %q", res.Request.Method, res.Request.URL, data)
		}
	}
	return reply{status: status, body: body}
}

// upload sends one file to a card the way the browser does.
func upload(t *testing.T, client *http.Client, base, csrf string, card int64, name, contentType string, content []byte) reply {
	t.Helper()
	kind, body := multipartBody(t, formField{name: "file", fileName: name, contentType: contentType, content: content})
	res := sendBody(t, client, http.MethodPost, fmt.Sprintf("%s/api/v1/cards/%d/attachments", base, card), kind, body, csrf)
	return readJSON(t, res)
}

// fetch gets an address with the cookies of the client and returns the whole answer. Reading needs no CSRF token.
func fetch(t *testing.T, client *http.Client, url string) (*http.Response, []byte) {
	t.Helper()
	res := sendBody(t, client, http.MethodGet, url, "", nil, "")
	_, data := readBody(t, res)
	return res, data
}

func attachmentPath(id int64) string { return "/api/v1/attachments/" + fmt.Sprint(id) }

// stored lists the files on disk.
func stored(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	slices.Sort(names)
	return names
}

// Files sit on a card: an image shows in it, anything else is only
// downloaded. They go away with what they were put on.
func TestAttachments(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	board := e.makeBoard("Home", "To do")
	list := idOf(listAt(e.detail(board), 0))
	card := e.addCard(list, "Renew the passports")

	photo := upload(t, e.client, e.srv.URL, e.csrf, card, "photo.png", "image/png", pngBytes).want(e, http.StatusCreated)
	if photo["file_name"] != "photo.png" || photo["mime_type"] != "image/png" || photo["image"] != true ||
		photo["size"] != float64(len(pngBytes)) || photo["card_id"] != float64(card) || photo["created_by"] == float64(0) {
		t.Errorf("the answer about the photo = %v", photo)
	}
	url := photo["url"].(string)
	if !regexp.MustCompile(`^/api/v1/attachments/[0-9]+\?v=[0-9a-f]{32}$`).MatchString(url) {
		t.Errorf("the address of a file is %q", url)
	}
	if names := stored(t, e.files); len(names) != 1 || !strings.HasSuffix(names[0], ".png") {
		t.Errorf("files on disk = %v", names)
	}

	// A name of a file is kept as it is; what the browser calls it stands
	// only when the content tells nothing.
	pdf := upload(t, e.client, e.srv.URL, e.csrf, card, "Отчёт.pdf", "application/pdf", pdfBytes).want(e, http.StatusCreated)
	if pdf["mime_type"] != "application/pdf" || pdf["image"] != false {
		t.Errorf("the answer about the PDF = %v", pdf)
	}
	heic := upload(t, e.client, e.srv.URL, e.csrf, card, "IMG_0001.heic", "image/heic", heicBytes).want(e, http.StatusCreated)
	if heic["mime_type"] != "image/heic" || heic["image"] != false {
		t.Errorf("the answer about a HEIC file = %v", heic)
	}
	odd := upload(t, e.client, e.srv.URL, e.csrf, card, "notes.bin", "not a type", []byte{1, 2, 3}).want(e, http.StatusCreated)
	if odd["mime_type"] != "application/octet-stream" {
		t.Errorf("a file of an unknown type is called %v", odd)
	}
	// A name is only its last part, and none of its control characters.
	passwd := upload(t, e.client, e.srv.URL, e.csrf, card, "..\\..\\etc\\passwd", "", []byte("root:x:0:0")).want(e, http.StatusCreated)
	if passwd["file_name"] != "passwd" || passwd["mime_type"] != "text/plain" {
		t.Errorf("the answer about a name with a path in it = %v", passwd)
	}

	body := e.call("GET", cardPath(card), nil).want(e, http.StatusOK)
	if body["attachment_count"] != float64(5) || len(body["attachments"].([]any)) != 5 {
		t.Errorf("the files of the card = %v", body)
	}
	// The board page counts the files of a card and does not list them.
	onBoard := listAt(e.detail(board), 0)["cards"].([]any)[0].(map[string]any)
	if _, listed := onBoard["attachments"]; listed || onBoard["attachment_count"] != float64(5) {
		t.Errorf("the card on the board page = %v", onBoard)
	}

	// An image is shown inside the card, under its name; anything else is
	// only downloaded, and never run on the origin of the app.
	res, data := fetch(t, e.client, e.srv.URL+url)
	if res.StatusCode != http.StatusOK || !bytes.Equal(data, pngBytes) {
		t.Errorf("the photo comes back as %d, %d bytes", res.StatusCode, len(data))
	}
	if res.Header.Get("Content-Type") != "image/png" || res.Header.Get("Content-Disposition") != `inline; filename=photo.png` {
		t.Errorf("the headers of the photo = %v", res.Header)
	}
	if res.Header.Get("X-Content-Type-Options") != "nosniff" || res.Header.Get("Cache-Control") != "private, max-age=31536000, immutable" {
		t.Errorf("a file is kept by the browser, and never sniffed: %v", res.Header)
	}
	res, data = fetch(t, e.client, e.srv.URL+pdf["url"].(string))
	if res.StatusCode != http.StatusOK || !bytes.Equal(data, pdfBytes) || res.Header.Get("Content-Type") != "application/pdf" {
		t.Errorf("the PDF comes back as %d (%s), %d bytes", res.StatusCode, res.Header.Get("Content-Type"), len(data))
	}
	// A name outside ASCII travels the way the standard asks for.
	if disposition := res.Header.Get("Content-Disposition"); !strings.HasPrefix(disposition, "attachment; filename*=utf-8''") {
		t.Errorf("the disposition of a file with a name outside ASCII is %q", disposition)
	}

	// A file is fetched in parts, as a phone asks for a large one.
	req, err := http.NewRequest(http.MethodGet, e.srv.URL+pdf["url"].(string), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=0-3")
	res, err = e.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	status, data := readBody(t, res)
	if status != http.StatusPartialContent || string(data) != "%PDF" {
		t.Errorf("a part of the PDF comes back as %d, %q", status, data)
	}

	// The id of a removed file can be given to the next one; the address
	// tells them apart for a browser that keeps the files it has seen.
	first := idOf(passwd)
	e.call("DELETE", attachmentPath(first), nil).want(e, http.StatusNoContent)
	e.call("GET", passwd["url"].(string), nil).want(e, http.StatusNotFound)
	e.call("DELETE", attachmentPath(first), nil).want(e, http.StatusNotFound)
	if names := stored(t, e.files); len(names) != 4 {
		t.Errorf("files on disk after removing one = %v", names)
	}
	again := upload(t, e.client, e.srv.URL, e.csrf, card, "photo.png", "image/png", pngBytes).want(e, http.StatusCreated)
	if idOf(again) != first || again["url"] == passwd["url"] {
		t.Errorf("the next file reuses the id %d, but not the address: %v", first, again)
	}

	// A card takes its files with it.
	e.call("DELETE", cardPath(card), nil).want(e, http.StatusNoContent)
	if names := stored(t, e.files); len(names) != 0 {
		t.Errorf("files left on disk after deleting the card = %v", names)
	}
}

// So do a list and a board.
func TestAttachmentsGoWithTheirListAndBoard(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	board := e.makeBoard("Home", "To do", "Later")
	later := idOf(listAt(e.detail(board), 1))

	card := e.addCard(later, "Something")
	upload(t, e.client, e.srv.URL, e.csrf, card, "a.txt", "text/plain", []byte("a")).want(e, http.StatusCreated)
	e.call("DELETE", listPath(later), nil).want(e, http.StatusNoContent)
	if names := stored(t, e.files); len(names) != 0 {
		t.Errorf("files left on disk after deleting the list = %v", names)
	}

	card = e.addCard(idOf(listAt(e.detail(board), 0)), "Something else")
	upload(t, e.client, e.srv.URL, e.csrf, card, "b.txt", "text/plain", []byte("b")).want(e, http.StatusCreated)
	e.call("DELETE", boardPath(board), nil).want(e, http.StatusNoContent)
	if names := stored(t, e.files); len(names) != 0 {
		t.Errorf("files left on disk after deleting the board = %v", names)
	}
}

// A file is seen by those who see its card, and by nobody else.
func TestAttachmentVisibility(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	masha := e.addMember(mashaName, "Маша")
	petya := e.addMember("petya", "Петя")
	board := e.makeBoard("Home", "To do")
	list := idOf(listAt(e.detail(board), 0))
	card := idOf(e.call("POST", listPath(list)+"/cards", map[string]any{
		"title": "A gift", "visibility": "members", "member_ids": []int64{masha.id},
	}).want(e, http.StatusCreated))

	file := upload(t, e.client, e.srv.URL, e.csrf, card, "idea.png", "image/png", pngBytes).want(e, http.StatusCreated)
	url := e.srv.URL + file["url"].(string)
	if res, _ := fetch(t, masha.client, url); res.StatusCode != http.StatusOK {
		t.Errorf("a member of the card gets the file as %d", res.StatusCode)
	}
	if res, _ := fetch(t, petya.client, url); res.StatusCode != http.StatusNotFound {
		t.Errorf("somebody outside the card gets the file as %d", res.StatusCode)
	}
	upload(t, petya.client, e.srv.URL, petya.csrf, card, "x.txt", "text/plain", []byte("x")).want(e, http.StatusNotFound)
	petya.call("DELETE", attachmentPath(idOf(file)), nil).want(e, http.StatusNotFound)
	if names := stored(t, e.files); len(names) != 1 {
		t.Errorf("files on disk = %v", names)
	}

	// Once she is off the card, its files are not hers either.
	e.call("PATCH", cardPath(card), map[string]any{"member_ids": []int64{e.userID(adminName)}}).want(e, http.StatusOK)
	if res, _ := fetch(t, masha.client, url); res.StatusCode != http.StatusNotFound {
		t.Errorf("after leaving the card the file comes as %d", res.StatusCode)
	}
}

// One file is at most as large as the configuration says; a body that is
// not a file is refused.
func TestAttachmentLimits(t *testing.T) {
	e := newEnv(t, 10)
	e.setupAdmin()
	board := e.makeBoard("Home", "To do")
	card := e.addCard(idOf(listAt(e.detail(board), 0)), "Task")
	address := e.srv.URL + cardPath(card) + "/attachments"

	body := upload(t, e.client, e.srv.URL, e.csrf, card, "big.txt", "text/plain", bytes.Repeat([]byte("x"), 11)).
		want(e, http.StatusRequestEntityTooLarge)
	if body["error"] != "too_large" {
		t.Errorf("a file over the limit: %v", body)
	}
	upload(t, e.client, e.srv.URL, e.csrf, card, "small.txt", "text/plain", bytes.Repeat([]byte("x"), 10)).
		want(e, http.StatusCreated)
	upload(t, e.client, e.srv.URL, e.csrf, card, "empty.txt", "text/plain", nil).want(e, http.StatusBadRequest)

	// A body with no file in it, and one that is not a file at all.
	kind, buf := multipartBody(t, formField{name: "note", content: []byte("hi")})
	if res := readJSON(t, sendBody(t, e.client, http.MethodPost, address, kind, buf, e.csrf)); res.status != http.StatusBadRequest {
		t.Errorf("a body without a file comes back as %d: %v", res.status, res.body)
	}
	res := readJSON(t, sendBody(t, e.client, http.MethodPost, address, "application/json", strings.NewReader(`{}`), e.csrf))
	if res.status != http.StatusBadRequest || res.body["error"] != "validation" {
		t.Errorf("a body that is not a file comes back as %d: %v", res.status, res.body)
	}

	// What surrounds the file in the body counts towards the limit too.
	kind, buf = multipartBody(t,
		formField{name: "junk", content: bytes.Repeat([]byte("y"), 70000)},
		formField{name: "file", fileName: "a.txt", content: []byte("ok")},
	)
	res = readJSON(t, sendBody(t, e.client, http.MethodPost, address, kind, buf, e.csrf))
	if res.status != http.StatusRequestEntityTooLarge || res.body["error"] != "too_large" {
		t.Errorf("a file behind a field over the limit: %d %v", res.status, res.body)
	}

	// A change needs the CSRF token, like every change.
	kind, buf = multipartBody(t, formField{name: "file", fileName: "a.txt", content: []byte("ok")})
	res = readJSON(t, sendBody(t, e.client, http.MethodPost, address, kind, buf, ""))
	if res.status != http.StatusForbidden {
		t.Errorf("an upload without the CSRF token comes back as %d", res.status)
	}

	if names := stored(t, e.files); len(names) != 1 {
		t.Errorf("files on disk = %v, want the one that was small enough", names)
	}
	if count := e.call("GET", cardPath(card), nil).want(e, http.StatusOK)["attachment_count"]; count != float64(1) {
		t.Errorf("the card counts %v files", count)
	}
}

func TestFileNamesAndTypes(t *testing.T) {
	for name, want := range map[string]string{
		"photo.jpg":            "photo.jpg",
		"  spaced.txt  ":       "spaced.txt",
		"C:\\Users\\me\\a.txt": "a.txt",
		"../../etc/passwd":     "passwd",
		"..":                   "file",
		".":                    "file",
		"":                     "file",
		"bad\nname\r.txt":      "badname.txt",
	} {
		if got := fileName(name); got != want {
			t.Errorf("fileName(%q) = %q, want %q", name, got, want)
		}
	}
	long := strings.Repeat("я", 200) + ".txt"
	if got := fileName(long); got != strings.Repeat("я", 120) {
		t.Errorf("a long name is cut to %d characters, want 120", len([]rune(got)))
	}

	for _, tc := range []struct{ detected, declared, want string }{
		{"image/jpeg", "application/octet-stream", "image/jpeg"},
		{"text/plain; charset=utf-8", "", "text/plain"},
		{"application/octet-stream", "image/heic", "image/heic"},
		{"application/octet-stream", "APPLICATION/ZIP; x=1", "application/zip"},
		{"application/octet-stream", "not a type", "application/octet-stream"},
		{"application/octet-stream", "text/html><script>", "application/octet-stream"},
		{"", "", "application/octet-stream"},
	} {
		if got := contentType(tc.detected, tc.declared); got != tc.want {
			t.Errorf("contentType(%q, %q) = %q, want %q", tc.detected, tc.declared, got, tc.want)
		}
	}
	// A page of a user is never shown inside the app.
	if inline["image/svg+xml"] || inline["text/html"] || inline["application/pdf"] || !inline["image/jpeg"] {
		t.Errorf("the types shown inside a card = %v", inline)
	}
}
