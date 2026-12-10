package files

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
)

func TestExtensionTakesThePlainOnes(t *testing.T) {
	for name, want := range map[string]string{
		"photo.JPG":      "jpg",
		"report.pdf":     "pdf",
		"archive.tar.gz": "gz",
		"README":         "",
		"weird.$$$":      "",
		"name.abcdefghi": "",
		".hidden":        "",
	} {
		if got := Extension(name); got != want {
			t.Errorf("Extension(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestNamesAreFreshAndDistinct(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		name := Name("jpg")
		if !plain.MatchString(name) || !strings.HasSuffix(name, ".jpg") {
			t.Fatalf("a name with an extension is %q", name)
		}
		if seen[name] {
			t.Fatalf("the name %q came twice", name)
		}
		seen[name] = true
	}
	if !plain.MatchString(Name("")) {
		t.Errorf("a name without an extension does not match the pattern")
	}
}

func TestCreateOpenAndRemove(t *testing.T) {
	dir := Dir(t.TempDir())
	name := Name("txt")

	size, err := dir.Create(name, strings.NewReader("hello"))
	if err != nil || size != 5 {
		t.Fatalf("Create = %d, %v; want 5, <nil>", size, err)
	}
	// An existing file is never written over.
	if _, err := dir.Create(name, strings.NewReader("other")); !errors.Is(err, fs.ErrExist) {
		t.Errorf("creating a file that exists gives %v", err)
	}

	file, err := dir.Open(name)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	buf := make([]byte, 5)
	if _, err := file.Read(buf); err != nil || string(buf) != "hello" {
		t.Errorf("the file holds %q, %v", buf, err)
	}
	file.Close()

	if err := dir.Remove(name, Name("")); err != nil {
		t.Errorf("Remove of a file and of one that is gone: %v", err)
	}
	if _, err := dir.Open(name); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the removed file opens with %v", err)
	}
}

func TestOpenRefusesNamesThatAreNotOurs(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/cards.db", []byte("the database"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := Dir(root)
	for _, name := range []string{"cards.db", "../cards.db", "", "0123456789abcdef0123456789abcdef.exe.bat", "0123456789abcdef0123456789ABCDEF"} {
		if file, err := dir.Open(name); !errors.Is(err, fs.ErrNotExist) {
			file.Close()
			t.Errorf("Open(%q) = %v", name, err)
		}
	}
}

func TestRemoveReportsAFailureAfterTryingEveryFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("directory permissions do not stop root")
	}
	root := t.TempDir()
	if err := os.WriteFile(root+"/0123456789abcdef0123456789abcdef", []byte("x"), 0o400); err != nil {
		t.Fatal(err)
	}
	// The directory denies removal, as one with the wrong owner would.
	if err := os.Chmod(root, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(root, 0o700) })
	dir := Dir(root)
	if err := dir.Remove("0123456789abcdef0123456789abcdef"); err == nil {
		t.Error("removing a file from a directory that cannot be written to is not an error")
	}
}
