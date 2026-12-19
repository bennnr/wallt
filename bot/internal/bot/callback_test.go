package bot

import (
	"errors"
	"math"
	"strings"
	"testing"

	"wallt/bot/internal/api"
)

func TestParseCallback(t *testing.T) {
	tests := []struct {
		data       string
		action     string
		draftID    int64
		rowID      int64
		categoryID int64
		page       int
	}{
		{data: "approve:12", action: cbApprove, draftID: 12},
		{data: "reject:9", action: cbReject, draftID: 9},
		{data: "rows:7", action: cbRows, draftID: 7},
		{data: "setcat:12:34:56", action: cbSetCat, draftID: 12, rowID: 34, categoryID: 56},
		{data: "catpage:12:34:2", action: cbPage, draftID: 12, rowID: 34, page: 2},
		{data: "skip:12:34", action: cbSkip, draftID: 12, rowID: 34},
	}
	for _, test := range tests {
		t.Run(test.data, func(t *testing.T) {
			parsed, err := ParseCallback(test.data)
			if err != nil {
				t.Fatalf("ParseCallback() error = %v", err)
			}
			if parsed.Action != test.action || parsed.DraftID != test.draftID ||
				parsed.RowID != test.rowID || parsed.CategoryID != test.categoryID || parsed.Page != test.page {
				t.Fatalf("ParseCallback() = %+v", parsed)
			}
		})
	}
}

func TestParseCallbackRejectsInvalidData(t *testing.T) {
	invalid := []string{
		"",
		"approve",
		"approve:0",
		"approve:abc",
		"approve:1:2",
		"setcat:1:2",
		"setcat:1:0:3",
		"catpage:1:2:-1",
		"catpage:1:2:x",
		"skip:1",
		"unknown:1",
	}
	for _, data := range invalid {
		t.Run(data, func(t *testing.T) {
			if _, err := ParseCallback(data); err == nil {
				t.Fatalf("ParseCallback(%q) expected error", data)
			}
		})
	}
}

func TestCallbackDataStaysUnderLimit(t *testing.T) {
	data := setCategoryData(999999999, 999999999, 999999999)
	if len(data) > maxCallbackBytes {
		t.Fatalf("setcat callback length = %d, want <= %d", len(data), maxCallbackBytes)
	}
	for _, value := range []string{
		approveData(999999999),
		rejectData(999999999),
		rowsData(999999999),
		categoryPageData(999999999, 999999999, 99),
		skipRowData(999999999, 999999999),
	} {
		if len(value) > maxCallbackBytes {
			t.Fatalf("callback %q length = %d, want <= %d", value, len(value), maxCallbackBytes)
		}
	}
}

func TestCallbackDataFallsBackToBase36ForHugeIDs(t *testing.T) {
	data := setCategoryData(math.MaxInt64, math.MaxInt64, math.MaxInt64)
	if len(data) > maxCallbackBytes {
		t.Fatalf("fallback callback length = %d, want <= %d", len(data), maxCallbackBytes)
	}
	parsed, err := ParseCallback(data)
	if err != nil {
		t.Fatalf("ParseCallback(%q) error = %v", data, err)
	}
	if parsed.DraftID != math.MaxInt64 || parsed.RowID != math.MaxInt64 || parsed.CategoryID != math.MaxInt64 {
		t.Fatalf("parsed fallback callback = %+v", parsed)
	}
}

func TestBuildCategoryKeyboard(t *testing.T) {
	categories := make([]api.Category, 0, 10)
	for index := int64(1); index <= 10; index++ {
		categories = append(categories, api.Category{ID: index, Name: "Kategori " + strings.Repeat("x", int(index)), Kind: "expense"})
	}
	categories = append(categories, api.Category{ID: 99, Name: "Arsip", Archived: true})

	markup := buildCategoryKeyboard(12, 34, categories, 0)
	if markup == nil || len(markup.InlineKeyboard) == 0 {
		t.Fatal("keyboard is empty")
	}

	seen := map[int64]bool{}
	skipFound := false
	for rowIndex, row := range markup.InlineKeyboard {
		if len(row) > 2 {
			t.Fatalf("row %d has %d buttons, want at most 2", rowIndex, len(row))
		}
		for _, button := range row {
			if len(button.CallbackData) > maxCallbackBytes {
				t.Fatalf("callback %q is too long", button.CallbackData)
			}
			if strings.HasPrefix(button.CallbackData, "setcat:") {
				parsed, err := ParseCallback(button.CallbackData)
				if err != nil {
					t.Fatalf("button callback %q does not parse: %v", button.CallbackData, err)
				}
				seen[parsed.CategoryID] = true
			}
			if strings.HasPrefix(button.CallbackData, "skip:") {
				skipFound = true
			}
		}
	}
	if len(seen) != categoryPageSize {
		t.Fatalf("first page has %d categories, want %d", len(seen), categoryPageSize)
	}
	if seen[99] {
		t.Fatal("archived category should not be rendered")
	}
	if !skipFound {
		t.Fatal("skip button is missing")
	}

	pageTwo := buildCategoryKeyboard(12, 34, categories, 1)
	pageTwoCategories := 0
	previousFound := false
	for _, row := range pageTwo.InlineKeyboard {
		for _, button := range row {
			if strings.HasPrefix(button.CallbackData, "setcat:") {
				pageTwoCategories++
			}
			if strings.HasPrefix(button.Text, "<") {
				previousFound = true
			}
		}
	}
	if pageTwoCategories != 2 {
		t.Fatalf("second page has %d categories, want 2", pageTwoCategories)
	}
	if !previousFound {
		t.Fatal("previous page button is missing")
	}
}

func TestShouldOCR(t *testing.T) {
	unreadable := &api.Error{StatusCode: 422, Code: "image_unreadable", Message: "cannot read"}
	validation := &api.Error{StatusCode: 400, Code: "validation_error", Message: "bad"}
	if shouldOCR(nil, true) {
		t.Fatal("nil error must not trigger OCR")
	}
	if shouldOCR(errors.New("network"), true) {
		t.Fatal("transport error must not trigger OCR")
	}
	if shouldOCR(validation, true) {
		t.Fatal("validation error must not trigger OCR")
	}
	if !shouldOCR(unreadable, true) {
		t.Fatal("image_unreadable with OCR enabled must trigger OCR")
	}
	if shouldOCR(unreadable, false) {
		t.Fatal("image_unreadable with OCR disabled must not trigger OCR")
	}
}

func TestParseAmount(t *testing.T) {
	valid := map[string]int64{
		"25000":       25000,
		"25.000":      25000,
		"Rp 25.000":   25000,
		"25rb":        25000,
		"25ribu":      25000,
		"2.5k":        2500,
		"12jt":        12000000,
		"1,5juta":     1500000,
		"Rp1.234.567": 1234567,
	}
	for input, want := range valid {
		got, err := parseAmount(input)
		if err != nil || got != want {
			t.Fatalf("parseAmount(%q) = %d, %v; want %d", input, got, err, want)
		}
	}
	for _, input := range []string{"", "abc", "0", "-5"} {
		if _, err := parseAmount(input); err == nil {
			t.Fatalf("parseAmount(%q) expected error", input)
		}
	}
}

func TestParseCommand(t *testing.T) {
	cmd, ok := parseCommand("/month@wallt_bot 2026-11")
	if !ok || cmd.Name != "month" || len(cmd.Args) != 1 || cmd.Args[0] != "2026-11" {
		t.Fatalf("parseCommand() = %+v, %v", cmd, ok)
	}
	if _, ok := parseCommand("hello"); ok {
		t.Fatal("plain text must not parse as command")
	}
}

func TestCategoryKind(t *testing.T) {
	if categoryKind("in") != "income" {
		t.Fatal("incoming rows must use income categories")
	}
	if categoryKind("out") != "expense" {
		t.Fatal("outgoing rows must use expense categories")
	}
}
