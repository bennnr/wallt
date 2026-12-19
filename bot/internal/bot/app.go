package bot

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"wallt/bot/internal/api"
	"wallt/bot/internal/config"
	"wallt/bot/internal/telegram"
)

const (
	maxImageBytes  = 10 << 20
	askTimeout     = 75 * time.Second
	maxAnswerRunes = 3500
)

var (
	errNoDrafts      = errors.New("no pending drafts")
	errDraftNotFound = errors.New("draft not found")
	errImageTooLarge = errors.New("image is too large")
)

type App struct {
	cfg             config.Config
	api             *api.Client
	tg              *telegram.Client
	log             *log.Logger
	mu              sync.Mutex
	selectedAccount map[int64]int64
	history         *chatHistory
	now             func() time.Time
}

func New(cfg config.Config, apiClient *api.Client, tgClient *telegram.Client, logger *log.Logger) *App {
	location := cfg.Location
	if location == nil {
		location = time.Local
	}
	return &App{
		cfg:             cfg,
		api:             apiClient,
		tg:              tgClient,
		log:             logger,
		selectedAccount: make(map[int64]int64),
		history:         newChatHistory(time.Now),
		now:             func() time.Time { return time.Now().In(location) },
	}
}

func (a *App) Run(ctx context.Context) error {
	a.log.Printf("health: starting api=%s public=%s ocr=%t stt=%t tz=%s auth=configured",
		a.cfg.APIBaseURL, a.cfg.PublicBaseURL, a.cfg.OCR, a.cfg.STT, a.cfg.Timezone)

	offset := int64(0)
	backoff := time.Second
	polling := false
	for {
		if ctx.Err() != nil {
			a.log.Printf("health: shutdown complete")
			return nil
		}

		updates, err := a.tg.GetUpdates(ctx, offset, 50)
		if err != nil {
			if ctx.Err() != nil {
				a.log.Printf("health: shutdown complete")
				return nil
			}
			a.log.Printf("long poll failed: %v; retrying in %s", err, backoff)
			if !sleepContext(ctx, backoff) {
				a.log.Printf("health: shutdown complete")
				return nil
			}
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
			continue
		}
		if !polling {
			a.log.Printf("health: long polling active")
			polling = true
		}
		backoff = time.Second

		for _, update := range updates {
			if update.UpdateID >= offset {
				offset = update.UpdateID + 1
			}
			a.handleUpdate(ctx, update)
		}
	}
}

func sleepContext(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (a *App) handleUpdate(ctx context.Context, update telegram.Update) {
	defer func() {
		if recovered := recover(); recovered != nil {
			a.log.Printf("update handler panic: %v", recovered)
		}
	}()

	if update.CallbackQuery != nil {
		a.handleCallback(ctx, update.CallbackQuery)
		return
	}
	message := update.Message
	if message == nil || message.From == nil || message.From.IsBot {
		return
	}
	a.handleMessage(ctx, message)
}

func (a *App) handleMessage(ctx context.Context, message *telegram.Message) {
	if cmd, ok := parseCommand(message.Text); ok {
		a.handleCommand(ctx, message, cmd)
		return
	}
	if text := strings.TrimSpace(message.Text); text != "" {
		a.handleTextInput(ctx, message, text)
		return
	}
	if message.Document != nil {
		mime := strings.ToLower(strings.TrimSpace(message.Document.MimeType))
		if strings.HasPrefix(mime, "audio/") || strings.HasPrefix(mime, "video/") {
			a.handleVoice(ctx, message, message.Document.FileID, message.Document.MimeType, message.Document.FileSize, 0)
			return
		}
	}
	if len(message.Photo) > 0 || message.Document != nil {
		a.handleImage(ctx, message)
		return
	}
	if message.Voice != nil {
		a.handleVoice(ctx, message, message.Voice.FileID, message.Voice.MimeType, message.Voice.FileSize, message.Voice.Duration)
		return
	}
	if message.Audio != nil {
		a.handleVoice(ctx, message, message.Audio.FileID, message.Audio.MimeType, message.Audio.FileSize, message.Audio.Duration)
		return
	}
	if message.VideoNote != nil {
		a.handleVoice(ctx, message, message.VideoNote.FileID, "video/mp4", message.VideoNote.FileSize, message.VideoNote.Duration)
		return
	}
	a.reply(ctx, message.Chat.ID, "Kirim teks, voice note, atau foto struk untuk membuat draft, atau tanya soal keuanganmu. Ketik /help untuk bantuan.")
}

func (a *App) sendHTML(ctx context.Context, chatID int64, text string, markup *telegram.InlineKeyboardMarkup) error {
	chunks := splitMessage(text, maxMessageUnits)
	for index, chunk := range chunks {
		var replyMarkup *telegram.InlineKeyboardMarkup
		if index == len(chunks)-1 {
			replyMarkup = markup
		}
		if _, err := a.tg.SendMessage(ctx, chatID, chunk, "HTML", replyMarkup); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) reply(ctx context.Context, chatID int64, text string) {
	if err := a.sendHTML(ctx, chatID, text, nil); err != nil {
		a.log.Printf("send message failed chat=%d: %v", chatID, err)
	}
}

func (a *App) reportError(ctx context.Context, chatID int64, err error) {
	a.log.Printf("request failed chat=%d: %v", chatID, err)
	switch {
	case api.IsNotLinked(err):
		a.reply(ctx, chatID, linkInstructions(a.cfg.PublicBaseURL))
	case errors.Is(err, errNoDrafts):
		a.reply(ctx, chatID, "Tidak ada draft pending.")
	case errors.Is(err, errDraftNotFound):
		a.reply(ctx, chatID, "Draft tidak ditemukan atau sudah diproses.")
	default:
		var apiErr *api.Error
		if errors.As(err, &apiErr) {
			message := strings.TrimSpace(apiErr.Message)
			if apiErr.StatusCode >= 500 {
				message = "Server sedang bermasalah. Coba lagi."
			}
			if message == "" {
				message = "Permintaan gagal."
			}
			a.reply(ctx, chatID, "Gagal: "+escape(cleanText(message, 300)))
			return
		}
		a.reply(ctx, chatID, "Tidak bisa menghubungi server. Coba lagi.")
	}
}

func (a *App) handleTextInput(ctx context.Context, message *telegram.Message, text string) {
	if a.answerQuestion(ctx, message, text, false) {
		return
	}
	result, err := a.api.InterpretText(ctx, message.From.ID, message.Chat.ID, text)
	if err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	a.sendDraftResult(ctx, message.Chat.ID, result)
}

func (a *App) answerQuestion(ctx context.Context, message *telegram.Message, text string, force bool) bool {
	chatID := message.Chat.ID
	askCtx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	result, err := a.api.Ask(askCtx, message.From.ID, chatID, text, a.history.get(chatID), force)
	if err != nil {
		if api.IsNotLinked(err) {
			a.reportError(ctx, chatID, err)
			return true
		}
		a.log.Printf("ask failed chat=%d: %v", chatID, err)
		return false
	}
	if !result.IsAnswer() {
		return false
	}
	answer := strings.TrimSpace(result.Answer)
	a.history.add(chatID, api.AskTurn{Role: "user", Text: text}, api.AskTurn{Role: "assistant", Text: answer})
	a.reply(ctx, chatID, escape(truncateRunes(answer, maxAnswerRunes)))
	return true
}

func (a *App) cmdAsk(ctx context.Context, message *telegram.Message, args []string) {
	text := strings.TrimSpace(strings.Join(args, " "))
	if text == "" {
		a.reply(ctx, message.Chat.ID, "Contoh: <code>/ask berapa pengeluaran minggu ini?</code>")
		return
	}
	if !a.answerQuestion(ctx, message, text, true) {
		a.reply(ctx, message.Chat.ID, "Pertanyaan belum bisa dijawab sekarang. Coba lagi sebentar lagi.")
	}
}

func (a *App) sendDraftResult(ctx context.Context, chatID int64, result *api.InterpretResult) {
	text := formatDraft(result.Draft)
	if len(result.Draft.Rows) == 0 && strings.TrimSpace(result.Reply) != "" {
		text += "\n\n" + escape(cleanText(result.Reply, 1000))
	}
	var markup *telegram.InlineKeyboardMarkup
	if result.Draft.ID > 0 {
		markup = buildDraftKeyboard(result.Draft.ID, a.cfg.PublicBaseURL)
	}
	if err := a.sendHTML(ctx, chatID, text, markup); err != nil {
		a.log.Printf("send draft failed chat=%d draft=%d: %v", chatID, result.Draft.ID, err)
	}
}

type imageSource struct {
	FileID   string
	Mime     string
	FileName string
	Size     int64
}

func pickImage(message *telegram.Message) (imageSource, bool) {
	if len(message.Photo) > 0 {
		largest := message.Photo[0]
		largestArea := largest.Width * largest.Height
		for _, photo := range message.Photo[1:] {
			area := photo.Width * photo.Height
			if area > largestArea || (area == largestArea && photo.FileSize >= largest.FileSize) {
				largest = photo
				largestArea = area
			}
		}
		return imageSource{FileID: largest.FileID, Mime: "image/jpeg", Size: largest.FileSize}, true
	}
	if message.Document == nil {
		return imageSource{}, false
	}
	document := message.Document
	if !isImageDocument(document) {
		return imageSource{}, false
	}
	mime := strings.TrimSpace(document.MimeType)
	if mime == "" {
		mime = mimeFromName(document.FileName)
	}
	if strings.EqualFold(mime, "image/jpg") {
		mime = "image/jpeg"
	}
	return imageSource{
		FileID:   document.FileID,
		Mime:     mime,
		FileName: document.FileName,
		Size:     document.FileSize,
	}, true
}

func isImageDocument(document *telegram.Document) bool {
	if document == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(document.MimeType)) {
	case "image/jpeg", "image/jpg", "image/png", "image/webp", "image/heic", "image/heif":
		return true
	}
	switch strings.ToLower(mimeFromName(document.FileName)) {
	case "image/jpeg", "image/png", "image/webp", "image/heic", "image/heif":
		return true
	}
	return false
}

func mimeFromName(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(lower, ".png"):
		return "image/png"
	case strings.HasSuffix(lower, ".webp"):
		return "image/webp"
	case strings.HasSuffix(lower, ".heic"):
		return "image/heic"
	case strings.HasSuffix(lower, ".heif"):
		return "image/heif"
	default:
		return ""
	}
}

func (a *App) handleImage(ctx context.Context, message *telegram.Message) {
	source, ok := pickImage(message)
	if !ok {
		a.reply(ctx, message.Chat.ID, "Hanya foto atau dokumen gambar (JPEG, PNG, WebP) yang didukung.")
		return
	}
	if source.Size > maxImageBytes {
		a.reply(ctx, message.Chat.ID, "Gambar terlalu besar. Maksimal 10 MB.")
		return
	}

	path, err := a.downloadImage(ctx, source)
	if err != nil {
		if errors.Is(err, errImageTooLarge) {
			a.reply(ctx, message.Chat.ID, "Gambar terlalu besar. Maksimal 10 MB.")
			return
		}
		a.log.Printf("image download failed chat=%d: %v", message.Chat.ID, err)
		a.reply(ctx, message.Chat.ID, "Gagal mengunduh gambar dari Telegram. Coba lagi.")
		return
	}
	defer removeQuietly(path)

	data, err := os.ReadFile(path)
	if err != nil {
		a.log.Printf("image read failed chat=%d: %v", message.Chat.ID, err)
		a.reply(ctx, message.Chat.ID, "Gagal membaca gambar sementara. Coba lagi.")
		return
	}
	if len(data) > maxImageBytes {
		a.reply(ctx, message.Chat.ID, "Gambar terlalu besar. Maksimal 10 MB.")
		return
	}

	encoded := base64.StdEncoding.EncodeToString(data)
	result, err := a.api.InterpretImage(ctx, message.From.ID, message.Chat.ID, encoded, source.Mime, message.Caption, "")
	if err != nil && shouldOCR(err, a.cfg.OCR) {
		a.log.Printf("vision unreadable chat=%d; retrying with local OCR", message.Chat.ID)
		ocrText, ocrErr := a.runOCR(ctx, path)
		if ocrErr != nil {
			a.log.Printf("local OCR failed chat=%d: %v", message.Chat.ID, ocrErr)
			a.reply(ctx, message.Chat.ID, "Gambar tidak terbaca dan OCR lokal gagal. Coba foto lebih jelas atau unggah lewat web.")
			return
		}
		result, err = a.api.InterpretImage(ctx, message.From.ID, message.Chat.ID, encoded, source.Mime, message.Caption, ocrText)
	}
	if err != nil {
		if api.IsImageUnreadable(err) {
			if a.cfg.OCR {
				a.reply(ctx, message.Chat.ID, "Teks pada gambar tetap tidak bisa diproses. Coba foto lebih jelas atau unggah lewat web.")
			} else {
				a.reply(ctx, message.Chat.ID, "Gambar tidak terbaca. OCR lokal nonaktif; coba kirim teks atau unggah lewat web.")
			}
			return
		}
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	a.sendDraftResult(ctx, message.Chat.ID, result)
}

func (a *App) downloadImage(ctx context.Context, source imageSource) (string, error) {
	extension := downloadExtension(source.Mime, source.FileName)
	file, err := os.CreateTemp("", "wallt-image-*"+extension)
	if err != nil {
		return "", err
	}
	path := file.Name()
	if err := a.tg.DownloadFile(ctx, source.FileID, file); err != nil {
		_ = file.Close()
		removeQuietly(path)
		return "", err
	}
	if err := file.Close(); err != nil {
		removeQuietly(path)
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		removeQuietly(path)
		return "", err
	}
	if info.Size() > maxImageBytes {
		removeQuietly(path)
		return "", errImageTooLarge
	}
	return path, nil
}

func (a *App) handleCommand(ctx context.Context, message *telegram.Message, cmd command) {
	switch cmd.Name {
	case "start":
		a.cmdStart(ctx, message)
	case "help":
		a.reply(ctx, message.Chat.ID, helpText())
	case "link":
		a.cmdLink(ctx, message, cmd.Args)
	case "today":
		a.cmdToday(ctx, message)
	case "month":
		a.cmdMonth(ctx, message, cmd.Args)
	case "drafts":
		a.cmdDrafts(ctx, message)
	case "accounts":
		a.cmdAccounts(ctx, message)
	case "account":
		a.cmdAccount(ctx, message, cmd.Args)
	case "add":
		a.cmdAdd(ctx, message, cmd.Args)
	case "ask":
		a.cmdAsk(ctx, message, cmd.Args)
	case "cat":
		a.cmdCategory(ctx, message, cmd.Args)
	case "date":
		a.cmdDate(ctx, message, cmd.Args)
	case "amount":
		a.cmdAmount(ctx, message, cmd.Args)
	case "approve":
		a.cmdApprove(ctx, message, cmd.Args)
	case "reject":
		a.cmdReject(ctx, message, cmd.Args)
	case "rollback":
		a.cmdRollback(ctx, message, cmd.Args)
	case "cancel":
		a.cmdCancel(ctx, message)
	default:
		a.reply(ctx, message.Chat.ID, "Perintah tidak dikenal. Ketik /help untuk daftar perintah.")
	}
}

func (a *App) cmdStart(ctx context.Context, message *telegram.Message) {
	parts := strings.Fields(message.Text)
	if len(parts) > 1 {
		a.cmdLink(ctx, message, parts[1:])
		return
	}
	status, err := a.api.LinkStatus(ctx, message.From.ID, message.Chat.ID)
	if err != nil {
		a.log.Printf("link status failed chat=%d: %v", message.Chat.ID, err)
	}
	linked := err == nil && status != nil && status.Linked
	a.reply(ctx, message.Chat.ID, startText(linked, a.cfg.PublicBaseURL))
}

func (a *App) cmdLink(ctx context.Context, message *telegram.Message, args []string) {
	code := strings.TrimSpace(strings.Join(args, " "))
	if code == "" {
		a.reply(ctx, message.Chat.ID, linkInstructions(a.cfg.PublicBaseURL))
		return
	}
	result, err := a.api.Link(ctx, message.From.ID, message.Chat.ID, message.From.Username, code)
	if err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	if result == nil || !result.Linked {
		a.reply(ctx, message.Chat.ID, "Kode link tidak valid atau sudah kedaluwarsa.")
		return
	}
	a.reply(ctx, message.Chat.ID, formatLinkSuccess(result))
}

func (a *App) cmdToday(ctx context.Context, message *telegram.Message) {
	today, err := a.api.Today(ctx, message.From.ID, message.Chat.ID)
	if err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	month := monthFromDate(today.Date, a.now())
	var categories []api.CategoryLine
	if summary, err := a.api.Summary(ctx, message.From.ID, message.Chat.ID, month); err == nil {
		categories = summary.Categories
	} else {
		a.log.Printf("today summary categories failed chat=%d: %v", message.Chat.ID, err)
	}
	if len(categories) == 0 {
		categories = categoriesFromTransactions(today.Transactions)
	}
	text := formatSummary("Ringkasan hari ini", today.Date, today.Summary, categories, today.Transactions, today.DayNote.Note)
	a.reply(ctx, message.Chat.ID, text)
}

func monthFromDate(date string, fallback time.Time) string {
	if parsed, err := time.Parse("2006-01-02", date); err == nil {
		return parsed.Format("2006-01")
	}
	return fallback.Format("2006-01")
}

func (a *App) cmdMonth(ctx context.Context, message *telegram.Message, args []string) {
	month := a.now().Format("2006-01")
	if len(args) > 0 {
		month = args[0]
	}
	if len(month) != 7 {
		a.reply(ctx, message.Chat.ID, "Format bulan harus YYYY-MM, contoh /month 2026-11.")
		return
	}
	if _, err := time.Parse("2006-01", month); err != nil {
		a.reply(ctx, message.Chat.ID, "Format bulan harus YYYY-MM, contoh /month 2026-11.")
		return
	}
	summary, err := a.api.Summary(ctx, message.From.ID, message.Chat.ID, month)
	if err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	period := summary.Month
	if period == "" {
		period = month
	}
	text := formatSummary("Ringkasan bulan", period, summary.Summary, summary.Categories, summary.Recent, "")
	a.reply(ctx, message.Chat.ID, text)
}

func (a *App) cmdDrafts(ctx context.Context, message *telegram.Message) {
	drafts, err := a.api.Drafts(ctx, message.From.ID, message.Chat.ID)
	if err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	a.reply(ctx, message.Chat.ID, formatDraftList(drafts))
}

func (a *App) cmdAccounts(ctx context.Context, message *telegram.Message) {
	accounts, err := a.api.Accounts(ctx, message.From.ID, message.Chat.ID)
	if err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	selected, _ := a.selectedAccountFor(message.Chat.ID)
	a.reply(ctx, message.Chat.ID, formatAccounts(accounts, selected))
}

func (a *App) cmdAccount(ctx context.Context, message *telegram.Message, args []string) {
	accounts, err := a.api.Accounts(ctx, message.From.ID, message.Chat.ID)
	if err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	active := activeAccounts(accounts)
	if len(args) == 0 {
		selected, _ := a.selectedAccountFor(message.Chat.ID)
		a.reply(ctx, message.Chat.ID, formatAccounts(accounts, selected))
		return
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || id <= 0 {
		a.reply(ctx, message.Chat.ID, "ID akun tidak valid. Lihat /accounts.")
		return
	}
	for _, account := range active {
		if account.ID == id {
			a.mu.Lock()
			a.selectedAccount[message.Chat.ID] = id
			a.mu.Unlock()
			a.reply(ctx, message.Chat.ID, fmt.Sprintf("Akun #%d %s dipilih untuk approve.", id, escape(cleanText(account.Name, 60))))
			return
		}
	}
	a.reply(ctx, message.Chat.ID, "Akun tidak ditemukan. Lihat /accounts.")
}

func (a *App) selectedAccountFor(chatID int64) (int64, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	id, ok := a.selectedAccount[chatID]
	return id, ok
}

func (a *App) cmdAdd(ctx context.Context, message *telegram.Message, args []string) {
	text := strings.TrimSpace(strings.Join(args, " "))
	if text == "" {
		a.reply(ctx, message.Chat.ID, "Contoh: /add makan siang 25rb")
		return
	}
	result, err := a.api.InterpretText(ctx, message.From.ID, message.Chat.ID, text)
	if err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	a.sendDraftResult(ctx, message.Chat.ID, result)
}

func (a *App) cmdCategory(ctx context.Context, message *telegram.Message, args []string) {
	if len(args) < 2 {
		a.reply(ctx, message.Chat.ID, "Format: /cat BARIS KATEGORI\nContoh: /cat 1 Food")
		return
	}
	rowNumber, err := strconv.Atoi(args[0])
	if err != nil || rowNumber <= 0 {
		a.reply(ctx, message.Chat.ID, "Nomor baris tidak valid.")
		return
	}
	draft, ok := a.latestDraftOrReply(ctx, message)
	if !ok {
		return
	}
	index := rowNumber - 1
	if index >= len(draft.Rows) {
		a.reply(ctx, message.Chat.ID, fmt.Sprintf("Draft #%d hanya punya %d baris.", draft.ID, len(draft.Rows)))
		return
	}
	row := draft.Rows[index]
	kind := categoryKind(row.Direction)
	categories, err := a.api.Categories(ctx, message.From.ID, message.Chat.ID, kind)
	if err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	category, err := findCategory(categories, strings.Join(args[1:], " "))
	if err != nil {
		a.reply(ctx, message.Chat.ID, fmt.Sprintf("Kategori tidak ditemukan. Pilihan: %s", escape(categoryChoices(categories))))
		return
	}
	patch := api.RowPatch{CategoryID: &category.ID}
	updated, err := a.api.SetRow(ctx, message.From.ID, message.Chat.ID, draft.ID, row.ID, patch)
	if err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	if updated.Category == nil {
		updated.Category = category
	}
	text := formatRowDetail(draft.ID, index, len(draft.Rows), *updated)
	markup := buildCategoryKeyboard(draft.ID, row.ID, categories, 0)
	if err := a.sendHTML(ctx, message.Chat.ID, text, markup); err != nil {
		a.log.Printf("send row update failed chat=%d: %v", message.Chat.ID, err)
	}
}

func (a *App) cmdDate(ctx context.Context, message *telegram.Message, args []string) {
	if len(args) < 2 {
		a.reply(ctx, message.Chat.ID, "Format: /date BARIS YYYY-MM-DD")
		return
	}
	rowNumber, err := strconv.Atoi(args[0])
	if err != nil || rowNumber <= 0 {
		a.reply(ctx, message.Chat.ID, "Nomor baris tidak valid.")
		return
	}
	date := args[1]
	if _, err := time.Parse("2006-01-02", date); err != nil {
		a.reply(ctx, message.Chat.ID, "Format tanggal harus YYYY-MM-DD.")
		return
	}
	draft, ok := a.latestDraftOrReply(ctx, message)
	if !ok {
		return
	}
	index := rowNumber - 1
	if index >= len(draft.Rows) {
		a.reply(ctx, message.Chat.ID, fmt.Sprintf("Draft #%d hanya punya %d baris.", draft.ID, len(draft.Rows)))
		return
	}
	row := draft.Rows[index]
	updated, err := a.api.SetRow(ctx, message.From.ID, message.Chat.ID, draft.ID, row.ID, api.RowPatch{Date: date})
	if err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	if updated.Category == nil {
		updated.Category = row.Category
	}
	a.reply(ctx, message.Chat.ID, formatRowDetail(draft.ID, index, len(draft.Rows), *updated))
}

func (a *App) cmdAmount(ctx context.Context, message *telegram.Message, args []string) {
	if len(args) < 2 {
		a.reply(ctx, message.Chat.ID, "Format: /amount BARIS NOMINAL\nContoh: /amount 1 25000")
		return
	}
	rowNumber, err := strconv.Atoi(args[0])
	if err != nil || rowNumber <= 0 {
		a.reply(ctx, message.Chat.ID, "Nomor baris tidak valid.")
		return
	}
	amount, err := parseAmount(strings.Join(args[1:], " "))
	if err != nil {
		a.reply(ctx, message.Chat.ID, "Nominal tidak valid. Contoh: 25000 atau 25rb.")
		return
	}
	draft, ok := a.latestDraftOrReply(ctx, message)
	if !ok {
		return
	}
	index := rowNumber - 1
	if index >= len(draft.Rows) {
		a.reply(ctx, message.Chat.ID, fmt.Sprintf("Draft #%d hanya punya %d baris.", draft.ID, len(draft.Rows)))
		return
	}
	row := draft.Rows[index]
	updated, err := a.api.SetRow(ctx, message.From.ID, message.Chat.ID, draft.ID, row.ID, api.RowPatch{Amount: &amount})
	if err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	if updated.Category == nil {
		updated.Category = row.Category
	}
	a.reply(ctx, message.Chat.ID, formatRowDetail(draft.ID, index, len(draft.Rows), *updated))
}

func (a *App) cmdApprove(ctx context.Context, message *telegram.Message, args []string) {
	var draft *api.Draft
	if len(args) > 0 {
		id, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil || id <= 0 {
			a.reply(ctx, message.Chat.ID, "ID draft tidak valid.")
			return
		}
		found, err := a.pendingDraft(ctx, message.From.ID, message.Chat.ID, id)
		if err != nil {
			a.reportError(ctx, message.Chat.ID, err)
			return
		}
		draft = found
	} else {
		found, ok := a.latestDraftOrReply(ctx, message)
		if !ok {
			return
		}
		draft = found
	}
	a.approveDraft(ctx, message.Chat.ID, message.From.ID, draft)
}

func (a *App) approveDraft(ctx context.Context, chatID, telegramID int64, draft *api.Draft) {
	accounts, err := a.api.Accounts(ctx, telegramID, chatID)
	if err != nil {
		a.reportError(ctx, chatID, err)
		return
	}
	accountID, prompt := a.pickAccount(chatID, accounts)
	if prompt != "" {
		a.reply(ctx, chatID, prompt)
		return
	}
	result, err := a.api.Approve(ctx, telegramID, chatID, draft.ID, accountID)
	if err != nil {
		a.reportError(ctx, chatID, err)
		return
	}
	a.reply(ctx, chatID, formatApproveResult(draft.ID, result))
}

func (a *App) pickAccount(chatID int64, accounts []api.Account) (*int64, string) {
	active := activeAccounts(accounts)
	if len(active) == 0 {
		return nil, "Belum ada akun aktif. Tambahkan akun lewat web sebelum approve."
	}
	if selected, ok := a.selectedAccountFor(chatID); ok {
		for _, account := range active {
			if account.ID == selected {
				id := account.ID
				return &id, ""
			}
		}
		a.mu.Lock()
		delete(a.selectedAccount, chatID)
		a.mu.Unlock()
	}
	if len(active) == 1 {
		id := active[0].ID
		return &id, ""
	}
	return nil, formatAccountPrompt(active)
}

func (a *App) cmdReject(ctx context.Context, message *telegram.Message, args []string) {
	var draft *api.Draft
	if len(args) > 0 {
		id, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil || id <= 0 {
			a.reply(ctx, message.Chat.ID, "ID draft tidak valid.")
			return
		}
		found, err := a.pendingDraft(ctx, message.From.ID, message.Chat.ID, id)
		if err != nil {
			a.reportError(ctx, message.Chat.ID, err)
			return
		}
		draft = found
	} else {
		found, ok := a.latestDraftOrReply(ctx, message)
		if !ok {
			return
		}
		draft = found
	}
	if _, err := a.api.Reject(ctx, message.From.ID, message.Chat.ID, draft.ID); err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return
	}
	a.reply(ctx, message.Chat.ID, formatRejectResult(draft.ID))
}

func (a *App) cmdRollback(ctx context.Context, message *telegram.Message, args []string) {
	target := strings.TrimRight(a.cfg.PublicBaseURL, "/") + "/drafts"
	if len(args) > 0 {
		if id, err := strconv.ParseInt(args[0], 10, 64); err == nil && id > 0 {
			target = draftURL(a.cfg.PublicBaseURL, id)
		}
	}
	a.reply(ctx, message.Chat.ID, fmt.Sprintf("Rollback transaksi hasil approve dilakukan lewat web: %s\nBot hanya bisa reject draft yang masih pending.", escape(target)))
}

func (a *App) cmdCancel(ctx context.Context, message *telegram.Message) {
	a.mu.Lock()
	delete(a.selectedAccount, message.Chat.ID)
	a.mu.Unlock()
	a.reply(ctx, message.Chat.ID, "Pilihan akun dibatalkan. Tidak ada perubahan pada draft.")
}

func (a *App) latestDraftOrReply(ctx context.Context, message *telegram.Message) (*api.Draft, bool) {
	draft, err := a.latestDraft(ctx, message.From.ID, message.Chat.ID)
	if err != nil {
		a.reportError(ctx, message.Chat.ID, err)
		return nil, false
	}
	return draft, true
}

func (a *App) latestDraft(ctx context.Context, telegramID, chatID int64) (*api.Draft, error) {
	drafts, err := a.api.Drafts(ctx, telegramID, chatID)
	if err != nil {
		return nil, err
	}
	if len(drafts) == 0 {
		return nil, errNoDrafts
	}
	latest := drafts[0]
	for _, draft := range drafts[1:] {
		if draft.ID > latest.ID {
			latest = draft
		}
	}
	return &latest, nil
}

func (a *App) pendingDraft(ctx context.Context, telegramID, chatID, draftID int64) (*api.Draft, error) {
	drafts, err := a.api.Drafts(ctx, telegramID, chatID)
	if err != nil {
		return nil, err
	}
	for index := range drafts {
		if drafts[index].ID == draftID {
			return &drafts[index], nil
		}
	}
	return nil, errDraftNotFound
}

func (a *App) categoriesForKinds(ctx context.Context, telegramID, chatID int64, kinds map[string]bool) (map[string][]api.Category, error) {
	result := make(map[string][]api.Category, len(kinds))
	for kind := range kinds {
		categories, err := a.api.Categories(ctx, telegramID, chatID, kind)
		if err != nil {
			return nil, err
		}
		result[kind] = categories
	}
	return result, nil
}

func (a *App) sendRowPickers(ctx context.Context, chatID int64, draft *api.Draft, categories map[string][]api.Category) {
	for index, row := range draft.Rows {
		kind := categoryKind(row.Direction)
		text := formatRowDetail(draft.ID, index, len(draft.Rows), row)
		markup := buildCategoryKeyboard(draft.ID, row.ID, categories[kind], 0)
		if err := a.sendHTML(ctx, chatID, text, markup); err != nil {
			a.log.Printf("send row picker failed chat=%d draft=%d: %v", chatID, draft.ID, err)
			return
		}
	}
}

func (a *App) handleCallback(ctx context.Context, callback *telegram.CallbackQuery) {
	if callback.Message == nil {
		a.answerCallback(ctx, callback.ID, "Pesan tidak tersedia.", true)
		return
	}
	parsed, err := ParseCallback(callback.Data)
	if err != nil {
		a.answerCallback(ctx, callback.ID, "Aksi tidak dikenal.", true)
		return
	}
	chatID := callback.Message.Chat.ID
	telegramID := callback.From.ID

	switch parsed.Action {
	case cbApprove:
		a.callbackApprove(ctx, callback, chatID, telegramID, parsed.DraftID)
	case cbReject:
		a.callbackReject(ctx, callback, chatID, telegramID, parsed.DraftID)
	case cbRows:
		a.callbackRows(ctx, callback, chatID, telegramID, parsed.DraftID)
	case cbSetCat:
		a.callbackSetCategory(ctx, callback, chatID, telegramID, parsed)
	case cbPage:
		a.callbackCategoryPage(ctx, callback, chatID, telegramID, parsed)
	case cbSkip:
		a.answerCallback(ctx, callback.ID, "Baris dilewati.", false)
	default:
		a.answerCallback(ctx, callback.ID, "Aksi tidak dikenal.", true)
	}
}

func (a *App) callbackApprove(ctx context.Context, callback *telegram.CallbackQuery, chatID, telegramID, draftID int64) {
	draft, err := a.pendingDraft(ctx, telegramID, chatID, draftID)
	if err != nil {
		a.answerCallback(ctx, callback.ID, callbackErrorMessage(err), true)
		return
	}
	accounts, err := a.api.Accounts(ctx, telegramID, chatID)
	if err != nil {
		a.answerCallback(ctx, callback.ID, callbackErrorMessage(err), true)
		return
	}
	accountID, prompt := a.pickAccount(chatID, accounts)
	if prompt != "" {
		a.reply(ctx, chatID, prompt)
		a.answerCallback(ctx, callback.ID, "Akun belum siap. Lihat pesan.", true)
		return
	}
	result, err := a.api.Approve(ctx, telegramID, chatID, draft.ID, accountID)
	if err != nil {
		a.answerCallback(ctx, callback.ID, callbackErrorMessage(err), true)
		a.log.Printf("callback approve failed chat=%d draft=%d: %v", chatID, draftID, err)
		return
	}
	a.answerCallback(ctx, callback.ID, "Draft disetujui.", false)
	a.editOrSend(ctx, callback, chatID, formatApproveResult(draft.ID, result))
}

func (a *App) callbackReject(ctx context.Context, callback *telegram.CallbackQuery, chatID, telegramID, draftID int64) {
	draft, err := a.pendingDraft(ctx, telegramID, chatID, draftID)
	if err != nil {
		a.answerCallback(ctx, callback.ID, callbackErrorMessage(err), true)
		return
	}
	if _, err := a.api.Reject(ctx, telegramID, chatID, draft.ID); err != nil {
		a.answerCallback(ctx, callback.ID, callbackErrorMessage(err), true)
		a.log.Printf("callback reject failed chat=%d draft=%d: %v", chatID, draftID, err)
		return
	}
	a.answerCallback(ctx, callback.ID, "Draft ditolak.", false)
	a.editOrSend(ctx, callback, chatID, formatRejectResult(draft.ID))
}

func (a *App) callbackRows(ctx context.Context, callback *telegram.CallbackQuery, chatID, telegramID, draftID int64) {
	draft, err := a.pendingDraft(ctx, telegramID, chatID, draftID)
	if err != nil {
		a.answerCallback(ctx, callback.ID, callbackErrorMessage(err), true)
		return
	}
	kinds := map[string]bool{}
	for _, row := range draft.Rows {
		kinds[categoryKind(row.Direction)] = true
	}
	categories, err := a.categoriesForKinds(ctx, telegramID, chatID, kinds)
	if err != nil {
		a.answerCallback(ctx, callback.ID, callbackErrorMessage(err), true)
		return
	}
	a.answerCallback(ctx, callback.ID, "Pilih kategori setiap baris.", false)
	a.sendRowPickers(ctx, chatID, draft, categories)
}

func (a *App) callbackSetCategory(ctx context.Context, callback *telegram.CallbackQuery, chatID, telegramID int64, parsed CallbackData) {
	draft, err := a.pendingDraft(ctx, telegramID, chatID, parsed.DraftID)
	if err != nil {
		a.answerCallback(ctx, callback.ID, callbackErrorMessage(err), true)
		return
	}
	index := -1
	var row api.DraftRow
	for candidate, item := range draft.Rows {
		if item.ID == parsed.RowID {
			index = candidate
			row = item
			break
		}
	}
	if index < 0 {
		a.answerCallback(ctx, callback.ID, "Baris draft tidak ditemukan.", true)
		return
	}
	kind := categoryKind(row.Direction)
	categories, err := a.api.Categories(ctx, telegramID, chatID, kind)
	if err != nil {
		a.answerCallback(ctx, callback.ID, callbackErrorMessage(err), true)
		return
	}
	var category *api.Category
	for candidate := range categories {
		if categories[candidate].ID == parsed.CategoryID && !categories[candidate].Archived {
			category = &categories[candidate]
			break
		}
	}
	if category == nil {
		a.answerCallback(ctx, callback.ID, "Kategori tidak valid untuk baris ini.", true)
		return
	}
	categoryID := category.ID
	updated, err := a.api.SetRow(ctx, telegramID, chatID, draft.ID, row.ID, api.RowPatch{CategoryID: &categoryID})
	if err != nil {
		a.answerCallback(ctx, callback.ID, callbackErrorMessage(err), true)
		a.log.Printf("callback setcat failed chat=%d draft=%d row=%d: %v", chatID, draft.ID, row.ID, err)
		return
	}
	if updated.Category == nil {
		updated.Category = category
	}
	a.answerCallback(ctx, callback.ID, "Kategori diperbarui: "+cleanText(category.Name, 40), false)
	text := formatRowDetail(draft.ID, index, len(draft.Rows), *updated)
	markup := buildCategoryKeyboard(draft.ID, row.ID, categories, 0)
	if callback.Message != nil {
		if err := a.tg.EditMessageText(ctx, chatID, callback.Message.MessageID, text, "HTML", markup); err != nil {
			a.log.Printf("edit row picker failed chat=%d: %v", chatID, err)
		}
	}
}

func (a *App) callbackCategoryPage(ctx context.Context, callback *telegram.CallbackQuery, chatID, telegramID int64, parsed CallbackData) {
	draft, err := a.pendingDraft(ctx, telegramID, chatID, parsed.DraftID)
	if err != nil {
		a.answerCallback(ctx, callback.ID, callbackErrorMessage(err), true)
		return
	}
	index := -1
	var row api.DraftRow
	for candidate, item := range draft.Rows {
		if item.ID == parsed.RowID {
			index = candidate
			row = item
			break
		}
	}
	if index < 0 {
		a.answerCallback(ctx, callback.ID, "Baris draft tidak ditemukan.", true)
		return
	}
	kind := categoryKind(row.Direction)
	categories, err := a.api.Categories(ctx, telegramID, chatID, kind)
	if err != nil {
		a.answerCallback(ctx, callback.ID, callbackErrorMessage(err), true)
		return
	}
	a.answerCallback(ctx, callback.ID, "", false)
	text := formatRowDetail(draft.ID, index, len(draft.Rows), row)
	markup := buildCategoryKeyboard(draft.ID, row.ID, categories, parsed.Page)
	if callback.Message != nil {
		if err := a.tg.EditMessageText(ctx, chatID, callback.Message.MessageID, text, "HTML", markup); err != nil {
			a.log.Printf("edit category page failed chat=%d: %v", chatID, err)
		}
	}
}

func (a *App) answerCallback(ctx context.Context, callbackID, text string, alert bool) {
	if err := a.tg.AnswerCallbackQuery(ctx, callbackID, text, alert); err != nil {
		a.log.Printf("answer callback failed: %v", err)
	}
}

func (a *App) editOrSend(ctx context.Context, callback *telegram.CallbackQuery, chatID int64, text string) {
	if callback.Message != nil {
		if err := a.tg.EditMessageText(ctx, chatID, callback.Message.MessageID, text, "HTML", nil); err == nil {
			return
		}
	}
	a.reply(ctx, chatID, text)
}

func callbackErrorMessage(err error) string {
	if api.IsNotLinked(err) {
		return "Belum terhubung. Kirim /link KODE."
	}
	if errors.Is(err, errDraftNotFound) {
		return "Draft tidak ditemukan atau sudah diproses."
	}
	var apiErr *api.Error
	if errors.As(err, &apiErr) {
		message := strings.TrimSpace(apiErr.Message)
		if apiErr.StatusCode >= 500 || message == "" {
			return "Server bermasalah. Coba lagi."
		}
		return cleanText(message, 180)
	}
	return "Gagal. Coba lagi."
}
