package bot

import (
	"fmt"
	"html"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"wallt/bot/internal/api"
)

const (
	maxMessageUnits = 3800
	maxTextRunes    = 120
)

var indonesianMonths = [...]string{
	"Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

func escape(value string) string {
	return html.EscapeString(value)
}

func cleanText(value string, limit int) string {
	cleaned := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	if limit > 0 && utf8.RuneCountInString(cleaned) > limit {
		runes := []rune(cleaned)
		cleaned = string(runes[:limit]) + "…"
	}
	return cleaned
}

func runeLen(value string) int {
	return utf8.RuneCountInString(value)
}

func formatRupiah(amount int64) string {
	negative := amount < 0
	var value uint64
	if negative {
		value = uint64(-(amount + 1)) + 1
	} else {
		value = uint64(amount)
	}
	digits := strconv.FormatUint(value, 10)
	var builder strings.Builder
	if negative {
		builder.WriteByte('-')
	}
	builder.WriteString("Rp")
	for index, digit := range digits {
		if index > 0 && (len(digits)-index)%3 == 0 {
			builder.WriteByte('.')
		}
		builder.WriteRune(digit)
	}
	return builder.String()
}

func normalizePercent(value float64) float64 {
	if value > 0 && value <= 1 {
		value *= 100
	}
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}

func formatPercent(value float64) string {
	normalized := normalizePercent(value)
	return strconv.FormatFloat(normalized, 'f', -1, 64) + "%"
}

func formatConfidence(value float64) string {
	normalized := normalizePercent(value)
	if normalized <= 0 {
		return ""
	}
	return strconv.FormatFloat(normalized, 'f', 0, 64) + "%"
}

func directionLabel(direction string) string {
	switch direction {
	case "in":
		return "masuk"
	case "out":
		return "keluar"
	default:
		return cleanText(direction, 20)
	}
}

func shortDate(value string) string {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return cleanText(value, 20)
	}
	return parsed.Format("02/01")
}

func monthLabel(value string) string {
	parsed, err := time.Parse("2006-01", value)
	if err != nil {
		return cleanText(value, 20)
	}
	return indonesianMonths[int(parsed.Month())-1] + " " + strconv.Itoa(parsed.Year())
}

func categoryName(row api.DraftRow) string {
	if row.Category != nil && strings.TrimSpace(row.Category.Name) != "" {
		return cleanText(row.Category.Name, 60)
	}
	if row.CategoryID != nil {
		return "Kategori #" + strconv.FormatInt(*row.CategoryID, 10)
	}
	return "Tanpa kategori"
}

func formatDraft(draft api.Draft) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "<b>Draft #%d</b>\n", draft.ID)
	fmt.Fprintf(&builder, "Status: %s · %d baris", escape(cleanText(draft.Status, 30)), len(draft.Rows))
	if confidence := formatConfidence(draft.Confidence); confidence != "" {
		fmt.Fprintf(&builder, " · keyakinan %s", confidence)
	}
	builder.WriteString("\n")

	if len(draft.Rows) == 0 {
		builder.WriteString("\nTidak ada baris pada draft ini.")
		return builder.String()
	}

	builder.WriteString("\n")
	var total int64
	for index, row := range draft.Rows {
		total += row.Amount
		description := cleanText(row.Description, maxTextRunes)
		if description == "" {
			description = "(tanpa deskripsi)"
		}
		account := ""
		name := row.AccountName
		if row.Account != nil && strings.TrimSpace(row.Account.Name) != "" {
			name = row.Account.Name
		}
		if strings.TrimSpace(name) != "" {
			account = " · " + escape(cleanText(name, 60))
		}
		fmt.Fprintf(&builder, "%d. %s · %s · %s · %s · %s%s",
			index+1,
			escape(cleanText(row.Date, 20)),
			escape(directionLabel(row.Direction)),
			escape(description),
			formatRupiah(row.Amount),
			escape(categoryName(row)),
			account,
		)
		if confidence := formatConfidence(row.Confidence); confidence != "" {
			fmt.Fprintf(&builder, " · %s", confidence)
		}
		if !row.Selected {
			builder.WriteString(" · tidak dipilih")
		}
		builder.WriteString("\n")
	}
	fmt.Fprintf(&builder, "\n<b>Total:</b> %s", formatRupiah(total))
	return builder.String()
}

func formatRowDetail(draftID int64, index, total int, row api.DraftRow) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "<b>Draft #%d · Baris %d/%d</b>\n", draftID, index+1, total)
	description := cleanText(row.Description, maxTextRunes)
	if description == "" {
		description = "(tanpa deskripsi)"
	}
	fmt.Fprintf(&builder, "Tanggal: %s\n", escape(cleanText(row.Date, 20)))
	fmt.Fprintf(&builder, "Deskripsi: %s\n", escape(description))
	fmt.Fprintf(&builder, "Nominal: %s\n", formatRupiah(row.Amount))
	fmt.Fprintf(&builder, "Arah: %s\n", escape(directionLabel(row.Direction)))
	fmt.Fprintf(&builder, "Kategori: %s", escape(categoryName(row)))
	name := row.AccountName
	if row.Account != nil && strings.TrimSpace(row.Account.Name) != "" {
		name = row.Account.Name
	}
	if strings.TrimSpace(name) != "" {
		fmt.Fprintf(&builder, "\nSumber dana: %s", escape(cleanText(name, 60)))
	}
	if confidence := formatConfidence(row.Confidence); confidence != "" {
		fmt.Fprintf(&builder, " · %s", confidence)
	}
	builder.WriteString("\n\nPilih kategori:")
	return builder.String()
}

func topCategories(categories []api.CategoryLine, limit int) []api.CategoryLine {
	filtered := make([]api.CategoryLine, 0, len(categories))
	for _, category := range categories {
		if category.Spent > 0 {
			filtered = append(filtered, category)
		}
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		return filtered[i].Spent > filtered[j].Spent
	})
	if limit > 0 && len(filtered) > limit {
		filtered = filtered[:limit]
	}
	return filtered
}

func categoriesFromTransactions(transactions []api.Transaction) []api.CategoryLine {
	type aggregate struct {
		line api.CategoryLine
	}
	byKey := make(map[string]*aggregate)
	order := make([]string, 0)
	for _, transaction := range transactions {
		if transaction.Category == nil || transaction.Amount <= 0 {
			continue
		}
		switch transaction.Type {
		case "income", "transfer", "saving":
			continue
		}
		key := strconv.FormatInt(transaction.Category.ID, 10)
		if transaction.Category.ID == 0 {
			key = "name:" + strings.ToLower(transaction.Category.Name)
		}
		entry, ok := byKey[key]
		if !ok {
			entry = &aggregate{line: api.CategoryLine{
				CategoryID: transaction.Category.ID,
				Name:       transaction.Category.Name,
				Group:      transaction.Category.Group,
				Color:      transaction.Category.Color,
			}}
			byKey[key] = entry
			order = append(order, key)
		}
		entry.line.Spent += transaction.Amount
	}
	result := make([]api.CategoryLine, 0, len(order))
	for _, key := range order {
		result = append(result, byKey[key].line)
	}
	return result
}

func transactionLabel(transaction api.Transaction) string {
	switch {
	case strings.TrimSpace(transaction.Note) != "":
		return cleanText(transaction.Note, 80)
	case strings.TrimSpace(transaction.Merchant) != "":
		return cleanText(transaction.Merchant, 80)
	case transaction.Category != nil && strings.TrimSpace(transaction.Category.Name) != "":
		return cleanText(transaction.Category.Name, 80)
	case strings.TrimSpace(transaction.Type) != "":
		return cleanText(transaction.Type, 30)
	default:
		return "Transaksi"
	}
}

func formatSummary(title, period string, summary api.Summary, categories []api.CategoryLine, recent []api.Transaction, note string) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "<b>%s</b>\n", escape(title))
	if period != "" {
		label := period
		if len(period) == 7 {
			label = monthLabel(period)
		}
		fmt.Fprintf(&builder, "Periode: <code>%s</code>\n", escape(label))
	}
	builder.WriteString("\n")
	fmt.Fprintf(&builder, "Masuk: %s\n", formatRupiah(summary.Income))
	fmt.Fprintf(&builder, "Keluar: %s\n", formatRupiah(summary.Expense))
	fmt.Fprintf(&builder, "Tagihan: %s\n", formatRupiah(summary.Bills))
	fmt.Fprintf(&builder, "Tabungan: %s\n", formatRupiah(summary.Saving))
	fmt.Fprintf(&builder, "Aman dibelanjakan: <b>%s</b>", formatRupiah(summary.SafeToSpend))

	top := topCategories(categories, 5)
	if len(top) > 0 {
		builder.WriteString("\n\n<b>Kategori teratas</b>")
		for _, category := range top {
			fmt.Fprintf(&builder, "\n- %s: %s", escape(cleanText(category.Name, 60)), formatRupiah(category.Spent))
			if category.Budget > 0 {
				percentage := category.Pct
				if percentage <= 0 {
					percentage = float64(category.Spent) * 100 / float64(category.Budget)
				}
				fmt.Fprintf(&builder, " (%s dari budget)", formatPercent(percentage))
			}
		}
	}

	if len(recent) > 0 {
		if len(recent) > 5 {
			recent = recent[:5]
		}
		builder.WriteString("\n\n<b>Transaksi terbaru</b>")
		for _, transaction := range recent {
			fmt.Fprintf(&builder, "\n- %s · %s · %s",
				escape(shortDate(transaction.Date)),
				escape(transactionLabel(transaction)),
				formatRupiah(transaction.Amount),
			)
		}
	}

	if strings.TrimSpace(note) != "" {
		fmt.Fprintf(&builder, "\n\n<b>Catatan:</b> %s", escape(cleanText(note, 500)))
	}
	return builder.String()
}

func formatDraftList(drafts []api.Draft) string {
	if len(drafts) == 0 {
		return "Tidak ada draft pending."
	}
	sorted := append([]api.Draft(nil), drafts...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ID > sorted[j].ID })

	var builder strings.Builder
	fmt.Fprintf(&builder, "<b>Draft pending (%d)</b>", len(sorted))
	for _, draft := range sorted {
		var total int64
		for _, row := range draft.Rows {
			total += row.Amount
		}
		fmt.Fprintf(&builder, "\n#%d · %d baris · %s · %s",
			draft.ID,
			len(draft.Rows),
			formatRupiah(total),
			escape(cleanText(draft.CreatedAt, 30)),
		)
	}
	builder.WriteString("\n\nApprove: <code>/approve ID</code>\nReject: <code>/reject ID</code>\nValidasi baris lewat tombol pada pesan draft.")
	return builder.String()
}

func activeAccounts(accounts []api.Account) []api.Account {
	result := make([]api.Account, 0, len(accounts))
	for _, account := range accounts {
		if !account.Archived {
			result = append(result, account)
		}
	}
	return result
}

func formatAccounts(accounts []api.Account, selected int64) string {
	active := activeAccounts(accounts)
	if len(active) == 0 {
		return "Belum ada akun aktif."
	}
	var builder strings.Builder
	builder.WriteString("<b>Akun</b>")
	for _, account := range active {
		marker := ""
		if account.ID == selected {
			marker = " · dipilih"
		}
		fmt.Fprintf(&builder, "\n- #%d %s (%s): masuk %s \u00b7 keluar %s%s",
			account.ID,
			escape(cleanText(account.Name, 60)),
			escape(cleanText(account.Type, 20)),
			formatRupiah(account.MonthIncome),
			formatRupiah(account.MonthExpense),
			marker,
		)
	}
	builder.WriteString("\n\nPilih akun approve: <code>/account ID</code>")
	return builder.String()
}

func formatAccountPrompt(accounts []api.Account) string {
	var builder strings.Builder
	builder.WriteString("Ada beberapa akun. Pilih akun untuk approve:\n")
	for _, account := range activeAccounts(accounts) {
		fmt.Fprintf(&builder, "\n- #%d %s (%s): masuk %s \u00b7 keluar %s",
			account.ID,
			escape(cleanText(account.Name, 60)),
			escape(cleanText(account.Type, 20)),
			formatRupiah(account.MonthIncome),
			formatRupiah(account.MonthExpense),
		)
	}
	builder.WriteString("\n\nKirim <code>/account ID</code>, lalu ulangi approve.")
	return builder.String()
}

func formatApproveResult(draftID int64, result *api.ApproveResult) string {
	var total int64
	accountNames := make([]string, 0, 2)
	seen := map[string]bool{}
	for _, transaction := range result.Transactions {
		total += transaction.Amount
		if transaction.Account != nil && strings.TrimSpace(transaction.Account.Name) != "" {
			name := cleanText(transaction.Account.Name, 60)
			if !seen[name] {
				seen[name] = true
				accountNames = append(accountNames, name)
			}
		}
	}
	var builder strings.Builder
	fmt.Fprintf(&builder, "Draft #%d disetujui.\n", draftID)
	fmt.Fprintf(&builder, "Transaksi dibuat: <b>%d</b>\n", len(result.Transactions))
	fmt.Fprintf(&builder, "Total: <b>%s</b>", formatRupiah(total))
	if len(accountNames) > 0 {
		fmt.Fprintf(&builder, "\nSumber dana: %s", escape(strings.Join(accountNames, ", ")))
	}
	return builder.String()
}

func formatLinkSuccess(result *api.LinkResult) string {
	name := ""
	if result != nil && result.User != nil {
		name = cleanText(result.User.Name, 60)
	}
	if name == "" {
		name = "pemilik wallt"
	}
	return fmt.Sprintf("Telegram berhasil terhubung ke akun <b>%s</b>.\nKetik /help untuk daftar perintah.", escape(name))
}

func linkInstructions(publicBaseURL string) string {
	return fmt.Sprintf("<b>Akun Telegram belum terhubung</b>\n"+
		"1. Buka %s\n"+
		"2. Masuk ke Pengaturan &gt; Telegram\n"+
		"3. Buat kode, lalu kirim: <code>/link KODE</code>",
		escape(publicBaseURL),
	)
}

func helpText() string {
	return "<b>Perintah wallt</b>\n" +
		"<code>/start</code> sapaan dan status tautan\n" +
		"<code>/help</code> daftar perintah\n" +
		"<code>/link KODE</code> hubungkan Telegram\n" +
		"<code>/today</code> ringkasan hari ini\n" +
		"<code>/month [YYYY-MM]</code> ringkasan bulan\n" +
		"<code>/drafts</code> draft pending\n" +
		"<code>/accounts</code> daftar akun\n" +
		"<code>/account [ID]</code> pilih akun approve\n" +
		"<code>/add teks</code> catat transaksi dari teks\n" +
		"<code>/ask pertanyaan</code> tanya data keuangan\n" +
		"<code>/cat baris kategori</code> ubah kategori baris draft terbaru\n" +
		"<code>/date baris YYYY-MM-DD</code> ubah tanggal baris\n" +
		"<code>/amount baris nominal</code> ubah nominal baris\n" +
		"<code>/approve [ID]</code> setujui draft\n" +
		"<code>/reject [ID]</code> tolak draft\n" +
		"<code>/rollback [ID]</code> petunjuk rollback lewat web\n" +
		"<code>/cancel</code> batalkan pilihan akun\n\n" +
		"Kirim teks bebas (mis. <i>makan siang 25rb</i>) atau foto struk. " +
		"Semua hasil masuk draft dulu, tidak pernah otomatis disetujui.\n\n" +
		"Tanya langsung tanpa perintah, misalnya:\n" +
		"• <i>berapa pengeluaran hari ini?</i>\n" +
		"• <i>rata-rata pengeluaran minggu ini berapa?</i>\n" +
		"• <i>cek transaksi hari senin</i> atau <i>tanggal 15</i>\n" +
		"• <i>tagihan apa yang belum dibayar?</i>"
}

func startText(linked bool, publicBaseURL string) string {
	if linked {
		return "Halo. Bot wallt siap.\nKetik /help untuk daftar perintah. " +
			"Kirim teks atau foto struk untuk membuat draft.\n\n" +
			"Bisa juga langsung bertanya, misalnya <i>berapa pengeluaran hari ini?</i> " +
			"atau <i>kategori paling boros bulan ini apa?</i>"
	}
	return "Halo. Saya bot wallt.\n\n" + linkInstructions(publicBaseURL)
}

func formatRejectResult(draftID int64) string {
	return fmt.Sprintf("Draft #%d ditolak. Tidak ada transaksi yang dibuat.", draftID)
}

func splitMessage(text string, limit int) []string {
	if limit <= 0 {
		limit = maxMessageUnits
	}
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return []string{""}
	}

	lines := strings.Split(text, "\n")
	chunks := make([]string, 0, 1)
	current := ""

	for _, line := range lines {
		parts := []string{line}
		if messageUnits(line) > limit {
			parts = splitLongLine(line, limit)
		}
		for _, part := range parts {
			if current == "" {
				current = part
				continue
			}
			if messageUnits(current)+1+messageUnits(part) <= limit {
				current += "\n" + part
				continue
			}
			chunks = append(chunks, current)
			current = part
		}
	}
	if current != "" {
		chunks = append(chunks, current)
	}
	if len(chunks) == 0 {
		return []string{""}
	}
	return chunks
}

func splitLongLine(line string, limit int) []string {
	runes := []rune(line)
	var parts []string
	for messageUnitsRunes(runes) > limit {
		cut := safeCut(runes, limit)
		if cut <= 0 {
			cut = 1
		}
		parts = append(parts, string(runes[:cut]))
		runes = runes[cut:]
	}
	if len(runes) > 0 {
		parts = append(parts, string(runes))
	}
	return parts
}

func safeCut(runes []rune, limit int) int {
	if messageUnitsRunes(runes) <= limit {
		return len(runes)
	}
	units := 0
	inTag := false
	inEntity := false
	lastSafe := 0
	for index, r := range runes {
		width := runeUnits(r)
		if units+width > limit {
			break
		}
		units += width
		if inTag {
			if r == '>' {
				inTag = false
				lastSafe = index + 1
			}
			continue
		}
		if inEntity {
			if r == ';' {
				inEntity = false
				lastSafe = index + 1
			}
			continue
		}
		switch r {
		case '<':
			inTag = true
		case '&':
			inEntity = true
		default:
			lastSafe = index + 1
		}
	}
	if lastSafe <= 0 {
		return cutAtUnits(runes, limit)
	}
	return lastSafe
}

func cutAtUnits(runes []rune, limit int) int {
	units := 0
	for index, r := range runes {
		width := runeUnits(r)
		if units+width > limit {
			return index
		}
		units += width
	}
	return len(runes)
}

func messageUnits(value string) int {
	return messageUnitsRunes([]rune(value))
}

func messageUnitsRunes(runes []rune) int {
	units := 0
	for _, r := range runes {
		units += runeUnits(r)
	}
	return units
}

func runeUnits(r rune) int {
	if r > 0xFFFF {
		return 2
	}
	return 1
}
