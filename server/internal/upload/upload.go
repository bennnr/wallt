package upload

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxSize int64 = 10 << 20

var (
	ErrUnsupportedType = errors.New("unsupported file type")
	ErrMIMEConflict    = errors.New("declared content type does not match file content")
	ErrTooLarge        = errors.New("file too large")
)

var storedNameRe = regexp.MustCompile(`^[a-f0-9]{32}\.(jpg|png|webp|heic|pdf)$`)

type Saved struct {
	StoredName   string
	OriginalName string
	MIME         string
	Size         int64
}

func Detect(data []byte) (string, string, bool) {
	if len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return "image/jpeg", ".jpg", true
	}
	if len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n" {
		return "image/png", ".png", true
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "image/webp", ".webp", true
	}
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		brand := string(data[8:12])
		switch brand {
		case "heic", "heix", "hevc", "hevx", "heim", "heis", "mif1", "msf1":
			return "image/heic", ".heic", true
		}
	}
	if len(data) >= 5 && string(data[:5]) == "%PDF-" {
		return "application/pdf", ".pdf", true
	}
	return "", "", false
}

func Save(dir, originalName string, data []byte, mime string) (Saved, error) {
	if int64(len(data)) == 0 {
		return Saved{}, errors.New("empty file")
	}
	if int64(len(data)) > MaxSize {
		return Saved{}, ErrTooLarge
	}
	detectedMIME, ext, ok := Detect(data)
	if !ok {
		return Saved{}, ErrUnsupportedType
	}
	mime = strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
	if mime == "image/jpg" {
		mime = "image/jpeg"
	}
	if mime == "application/octet-stream" {
		mime = ""
	}
	if mime != "" && mime != detectedMIME {
		return Saved{}, ErrMIMEConflict
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return Saved{}, fmt.Errorf("create upload dir: %w", err)
	}
	randBytes := make([]byte, 16)
	if _, err := rand.Read(randBytes); err != nil {
		return Saved{}, fmt.Errorf("random name: %w", err)
	}
	stored := hex.EncodeToString(randBytes) + ext
	path := filepath.Join(dir, stored)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Saved{}, fmt.Errorf("create upload: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(path)
		return Saved{}, fmt.Errorf("write upload: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return Saved{}, fmt.Errorf("close upload: %w", err)
	}
	return Saved{
		StoredName:   stored,
		OriginalName: SanitizeName(originalName, ext),
		MIME:         detectedMIME,
		Size:         int64(len(data)),
	}, nil
}

func SaveBytes(dir, originalName string, data []byte, mime string) (Saved, error) {
	return Save(dir, originalName, data, mime)
}

func SanitizeName(name, ext string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	name = strings.Trim(name, ".")
	if name == "" || name == ext {
		name = "upload" + ext
	}
	if utf8.RuneCountInString(name) > 180 {
		runes := []rune(name)
		name = string(runes[:180])
	}
	return name
}

func ValidStoredName(name string) bool {
	return storedNameRe.MatchString(name)
}

func Remove(dir, storedName string) error {
	if !ValidStoredName(storedName) {
		return errors.New("invalid stored name")
	}
	err := os.Remove(filepath.Join(dir, storedName))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
