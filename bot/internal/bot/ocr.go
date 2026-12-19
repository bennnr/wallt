package bot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"wallt/bot/internal/api"
)

func shouldOCR(err error, enabled bool) bool {
	if !enabled || err == nil {
		return false
	}
	return api.IsImageUnreadable(err)
}

func (a *App) runOCR(ctx context.Context, path string) (string, error) {
	ocrContext, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	command := exec.CommandContext(ocrContext, "tesseract", path, "stdout", "-l", "ind+eng")
	command.Dir = os.TempDir()
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		if errors.Is(ocrContext.Err(), context.DeadlineExceeded) {
			return "", errors.New("tesseract timeout")
		}
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return "", fmt.Errorf("tesseract failed: %s", message)
	}
	text := strings.TrimSpace(string(output))
	if text == "" {
		return "", errors.New("tesseract returned empty text")
	}
	return text, nil
}

func downloadExtension(mime, filePath string) string {
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/heic", "image/heif":
		return ".heic"
	}
	lowerPath := strings.ToLower(filePath)
	for _, extension := range []string{".jpg", ".jpeg", ".png", ".webp", ".heic", ".heif"} {
		if strings.HasSuffix(lowerPath, extension) {
			return extension
		}
	}
	return ".img"
}

func removeQuietly(path string) {
	if path != "" {
		_ = os.Remove(path)
	}
}
