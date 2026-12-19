package bot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"wallt/bot/internal/telegram"
)

const (
	maxAudioBytes   = 10 << 20
	maxAudioSeconds = 180
)

func (a *App) handleVoice(ctx context.Context, message *telegram.Message, fileID, mime string, size int64, duration int) {
	if !a.cfg.STT {
		a.reply(ctx, message.Chat.ID, "Voice note belum diaktifkan. Kirim teks atau foto, atau aktifkan STT di server.")
		return
	}
	if fileID == "" {
		a.reply(ctx, message.Chat.ID, "Voice note tidak valid.")
		return
	}
	if size > maxAudioBytes {
		a.reply(ctx, message.Chat.ID, "Audio terlalu besar. Maksimal 10 MB.")
		return
	}
	if duration > maxAudioSeconds {
		a.reply(ctx, message.Chat.ID, "Voice note terlalu panjang. Maksimal 3 menit.")
		return
	}

	transcript, err := a.transcribe(ctx, fileID, mime)
	if err != nil {
		a.log.Printf("voice transcription failed chat=%d: %v", message.Chat.ID, err)
		a.reply(ctx, message.Chat.ID, "Voice note belum bisa ditranskrip. Coba lagi atau kirim teks.")
		return
	}
	transcript = strings.TrimSpace(transcript)
	if transcript == "" {
		a.reply(ctx, message.Chat.ID, "Tidak ada ucapan yang terbaca dari voice note.")
		return
	}
	text := transcript
	if caption := strings.TrimSpace(message.Caption); caption != "" {
		text += "\n" + caption
	}
	a.reply(ctx, message.Chat.ID, "Transkrip: "+escape(cleanText(transcript, 600)))

	result, err := a.api.InterpretText(ctx, message.From.ID, message.Chat.ID, text)
	if err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	a.sendDraftResult(ctx, message.Chat.ID, result)
}

func (a *App) transcribe(ctx context.Context, fileID, mime string) (string, error) {
	if _, err := os.Stat(a.cfg.WhisperModel); err != nil {
		return "", fmt.Errorf("whisper model unavailable: %w", err)
	}
	dir, err := os.MkdirTemp("", "wallt-stt-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)

	input := filepath.Join(dir, "input"+audioExtension(mime))
	file, err := os.Create(input)
	if err != nil {
		return "", err
	}
	if err := a.tg.DownloadFile(ctx, fileID, file); err != nil {
		_ = file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	info, err := os.Stat(input)
	if err != nil {
		return "", err
	}
	if info.Size() > maxAudioBytes {
		return "", errors.New("audio is too large")
	}

	wav := filepath.Join(dir, "audio.wav")
	ffmpegContext, ffmpegCancel := context.WithTimeout(ctx, 60*time.Second)
	defer ffmpegCancel()
	ffmpeg := exec.CommandContext(ffmpegContext, a.cfg.FFmpegBin,
		"-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-i", input, "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le", wav)
	var ffmpegErr bytes.Buffer
	ffmpeg.Stderr = &ffmpegErr
	if err := ffmpeg.Run(); err != nil {
		if errors.Is(ffmpegContext.Err(), context.DeadlineExceeded) {
			return "", errors.New("ffmpeg timeout")
		}
		message := strings.TrimSpace(ffmpegErr.String())
		if message == "" {
			message = err.Error()
		}
		return "", fmt.Errorf("ffmpeg failed: %s", message)
	}

	outPrefix := filepath.Join(dir, "transcript")
	whisperContext, whisperCancel := context.WithTimeout(ctx, 180*time.Second)
	defer whisperCancel()
	whisper := exec.CommandContext(whisperContext, a.cfg.WhisperBin,
		"-m", a.cfg.WhisperModel,
		"-f", wav,
		"-l", "id",
		"-t", "2",
		"-otxt",
		"-of", outPrefix,
		"-np",
	)
	whisper.Dir = dir
	var whisperErr bytes.Buffer
	whisper.Stderr = &whisperErr
	if err := whisper.Run(); err != nil {
		if errors.Is(whisperContext.Err(), context.DeadlineExceeded) {
			return "", errors.New("whisper timeout")
		}
		message := strings.TrimSpace(whisperErr.String())
		if message == "" {
			message = err.Error()
		}
		return "", fmt.Errorf("whisper failed: %s", message)
	}

	data, err := os.ReadFile(outPrefix + ".txt")
	if err != nil {
		return "", fmt.Errorf("whisper transcript missing: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

func audioExtension(mime string) string {
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case "audio/mpeg", "audio/mp3":
		return ".mp3"
	case "audio/mp4", "audio/m4a", "audio/x-m4a", "video/mp4":
		return ".mp4"
	case "audio/wav", "audio/x-wav":
		return ".wav"
	case "audio/webm", "video/webm":
		return ".webm"
	default:
		return ".oga"
	}
}
