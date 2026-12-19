package upload

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

var (
	jpeg = []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F'}
	png  = []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52}
	webp = []byte("RIFF\x00\x00\x00\x00WEBPVP8 ")
	heic = append([]byte{0x00, 0x00, 0x00, 0x18}, []byte("ftypheic\x00\x00\x00\x00")...)
	pdf  = []byte("%PDF-1.7\n")
)

func TestDetect(t *testing.T) {
	cases := []struct {
		data []byte
		mime string
		ext  string
		ok   bool
	}{
		{jpeg, "image/jpeg", ".jpg", true},
		{png, "image/png", ".png", true},
		{webp, "image/webp", ".webp", true},
		{heic, "image/heic", ".heic", true},
		{pdf, "application/pdf", ".pdf", true},
		{[]byte("hello"), "", "", false},
		{nil, "", "", false},
	}
	for _, tc := range cases {
		mime, ext, ok := Detect(tc.data)
		if ok != tc.ok || mime != tc.mime || ext != tc.ext {
			t.Errorf("Detect(%x) = %q, %q, %v; want %q, %q, %v", tc.data, mime, ext, ok, tc.mime, tc.ext, tc.ok)
		}
	}
}

func TestSaveAndRemove(t *testing.T) {
	dir := t.TempDir()
	saved, err := Save(dir, `..\..\evil"name.png`, png, "image/png")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !ValidStoredName(saved.StoredName) {
		t.Errorf("stored name is not safe: %q", saved.StoredName)
	}
	if saved.OriginalName != "evilname.png" {
		t.Errorf("original name = %q", saved.OriginalName)
	}
	if saved.MIME != "image/png" || saved.Size != int64(len(png)) {
		t.Errorf("saved = %+v", saved)
	}
	data, err := os.ReadFile(filepath.Join(dir, saved.StoredName))
	if err != nil || !bytes.Equal(data, png) {
		t.Errorf("saved file mismatch: %v", err)
	}
	if err := Remove(dir, saved.StoredName); err != nil {
		t.Errorf("Remove: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, saved.StoredName)); !os.IsNotExist(err) {
		t.Error("file still exists")
	}
	if err := Remove(dir, "../escape.png"); err == nil {
		t.Error("expected invalid stored name error")
	}
}

func TestSaveRejectsInvalidInput(t *testing.T) {
	dir := t.TempDir()
	if _, err := Save(dir, "x.txt", []byte("hello"), ""); err != ErrUnsupportedType {
		t.Errorf("unsupported type error = %v", err)
	}
	if _, err := Save(dir, "x.png", png, "image/jpeg"); err != ErrMIMEConflict {
		t.Errorf("mime conflict error = %v", err)
	}
	large := make([]byte, MaxSize+1)
	copy(large, png)
	if _, err := Save(dir, "x.png", large, "image/png"); err != ErrTooLarge {
		t.Errorf("too large error = %v", err)
	}
	if _, err := Save(dir, "x.png", nil, "image/png"); err == nil {
		t.Error("expected error for empty file")
	}
}

func TestSanitizeName(t *testing.T) {
	cases := map[string]string{
		"":                    "upload.png",
		`C:\temp\receipt.png`: "receipt.png",
		"../../etc/passwd":    "passwd",
		"line\nbreak.png":     "linebreak.png",
	}
	for input, want := range cases {
		if got := SanitizeName(input, ".png"); got != want {
			t.Errorf("SanitizeName(%q) = %q, want %q", input, got, want)
		}
	}
	if !ValidStoredName("0123456789abcdef0123456789abcdef.png") {
		t.Error("valid name rejected")
	}
	if ValidStoredName("short.png") || ValidStoredName("0123456789abcdef0123456789abcdef.exe") {
		t.Error("invalid name accepted")
	}
}
