package bot

import (
	"strings"
	"testing"

	"wallt/bot/internal/api"
)

func TestFormatRupiah(t *testing.T) {
	tests := map[int64]string{
		0:          "Rp0",
		1234:       "Rp1.234",
		1234567:    "Rp1.234.567",
		1000000000: "Rp1.000.000.000",
		-1234:      "-Rp1.234",
		-1:         "-Rp1",
	}
	for input, want := range tests {
		if got := formatRupiah(input); got != want {
			t.Fatalf("formatRupiah(%d) = %q, want %q", input, got, want)
		}
	}
}

func TestSplitMessage(t *testing.T) {
	text := strings.Repeat("baris pendek\n", 60)
	chunks := splitMessage(text, 100)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
	for index, chunk := range chunks {
		if runeLen(chunk) > 100 {
			t.Fatalf("chunk %d has %d runes", index, runeLen(chunk))
		}
	}
	rejoined := strings.ReplaceAll(strings.Join(chunks, "\n"), "\n", "")
	original := strings.ReplaceAll(text, "\n", "")
	if rejoined != original {
		t.Fatal("splitMessage lost content")
	}

	longLine := strings.Repeat("x", 250)
	longChunks := splitMessage(longLine, 50)
	if len(longChunks) < 5 {
		t.Fatalf("long line split into %d chunks", len(longChunks))
	}
	for index, chunk := range longChunks {
		if runeLen(chunk) > 50 {
			t.Fatalf("long chunk %d has %d runes", index, runeLen(chunk))
		}
	}
	if strings.Join(longChunks, "") != longLine {
		t.Fatal("long line content changed")
	}

	emojiChunks := splitMessage(strings.Repeat("😀", 30), 20)
	for index, chunk := range emojiChunks {
		if messageUnits(chunk) > 20 {
			t.Fatalf("emoji chunk %d has %d UTF-16 units", index, messageUnits(chunk))
		}
	}
	if strings.Join(emojiChunks, "") != strings.Repeat("😀", 30) {
		t.Fatal("emoji line content changed")
	}
}

func TestFormatDraft(t *testing.T) {
	category := &api.Category{ID: 3, Name: "Food <utama>"}
	draft := api.Draft{
		ID:         12,
		Status:     "pending",
		Confidence: 0.92,
		Rows: []api.DraftRow{
			{ID: 1, Date: "2026-11-02", Description: "makan <script>", Amount: 25000, Direction: "out", Category: category, Confidence: 0.95, Selected: true},
			{ID: 2, Date: "2026-11-02", Description: "gaji", Amount: 1000000, Direction: "in", Selected: false},
		},
	}
	text := formatDraft(draft)
	for _, want := range []string{"Draft #12", "2 baris", "keyakinan 92%", "Rp25.000", "Rp1.025.000", "Food &lt;utama&gt;", "&lt;script&gt;", "masuk", "tidak dipilih"} {
		if !strings.Contains(text, want) {
			t.Fatalf("formatDraft() missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "<script>") {
		t.Fatal("draft description was not escaped")
	}
}

func TestFormatSummary(t *testing.T) {
	summary := api.Summary{
		Income:      1000000,
		Expense:     25000,
		Bills:       500000,
		Saving:      100000,
		SafeToSpend: 375000,
	}
	categories := []api.CategoryLine{
		{Name: "Food", Spent: 25000, Budget: 100000, Pct: 25},
		{Name: "Transport", Spent: 50000, Budget: 0, Pct: 0},
	}
	recent := []api.Transaction{
		{Date: "2026-11-02", Note: "makan <siang>", Amount: 25000},
	}
	text := formatSummary("Ringkasan bulan", "2026-11", summary, categories, recent, "catatan <harian>")
	for _, want := range []string{"November 2026", "Rp1.000.000", "Rp375.000", "Kategori teratas", "Transport", "Transaksi terbaru", "makan &lt;siang&gt;", "catatan &lt;harian&gt;"} {
		if !strings.Contains(text, want) {
			t.Fatalf("formatSummary() missing %q:\n%s", want, text)
		}
	}
	if strings.Index(text, "Transport") > strings.Index(text, "Food") {
		t.Fatal("top categories are not sorted by spend")
	}
	if strings.Contains(text, "<siang>") || strings.Contains(text, "<harian>") {
		t.Fatal("summary text was not escaped")
	}
}

func TestFormatDraftListAndAccounts(t *testing.T) {
	drafts := []api.Draft{
		{ID: 1, CreatedAt: "2026-11-01T10:00:00Z", Rows: []api.DraftRow{{Amount: 1000}}},
		{ID: 2, CreatedAt: "2026-11-02T10:00:00Z", Rows: []api.DraftRow{{Amount: 2000}, {Amount: 3000}}},
	}
	text := formatDraftList(drafts)
	if !strings.Contains(text, "Draft pending (2)") || !strings.Contains(text, "#2") {
		t.Fatalf("formatDraftList() = %s", text)
	}
	if strings.Index(text, "#2") > strings.Index(text, "#1") {
		t.Fatal("draft list is not newest first")
	}

	accounts := []api.Account{
		{ID: 1, Name: "Utama", Type: "bank", Balance: 1500000},
		{ID: 2, Name: "Arsip", Type: "cash", Archived: true},
	}
	accountsText := formatAccounts(accounts, 1)
	if !strings.Contains(accountsText, "#1 Utama") || strings.Contains(accountsText, "Arsip") {
		t.Fatalf("formatAccounts() = %s", accountsText)
	}
	if !strings.Contains(accountsText, "dipilih") {
		t.Fatal("selected account is not marked")
	}
}

func TestCategoriesFromTransactions(t *testing.T) {
	food := &api.Category{ID: 3, Name: "Food"}
	transport := &api.Category{ID: 4, Name: "Transport"}
	transactions := []api.Transaction{
		{Amount: 25000, Type: "expense", Category: food},
		{Amount: 5000, Type: "bill", Category: food},
		{Amount: 10000, Type: "expense", Category: transport},
		{Amount: 1000000, Type: "income", Category: &api.Category{ID: 9, Name: "Gaji"}},
		{Amount: 7000, Type: "expense"},
	}
	categories := categoriesFromTransactions(transactions)
	if len(categories) != 2 {
		t.Fatalf("categoriesFromTransactions() = %+v", categories)
	}
	top := topCategories(categories, 5)
	if len(top) != 2 || top[0].Name != "Food" || top[0].Spent != 30000 || top[1].Name != "Transport" {
		t.Fatalf("topCategories() = %+v", top)
	}
}

func TestCleanText(t *testing.T) {
	got := cleanText("  halo\n\tdunia\x00  ", 20)
	if got != "halo dunia" {
		t.Fatalf("cleanText() = %q", got)
	}
	long := cleanText(strings.Repeat("a", 30), 10)
	if runeLen(long) != 11 || !strings.HasSuffix(long, "…") {
		t.Fatalf("cleanText() truncation = %q", long)
	}
}
