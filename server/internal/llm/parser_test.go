package llm

import (
	"testing"
	"time"
)

func testToday() time.Time {
	return time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
}

func TestParseIndonesianSingleLines(t *testing.T) {
	today := testToday()
	cases := []struct {
		text     string
		amount   int64
		category string
		dir      string
	}{
		{"makan gorengan 20K", 20000, "Food", "out"},
		{"kopi 15rb", 15000, "Food", "out"},
		{"gaji 12jt", 12000000, "Gaji", "in"},
		{"transfer 100k", 100000, "Etc", "out"},
		{"beli bensin 50.000", 50000, "Transport", "out"},
		{"bonus 1,5jt", 1500000, "Bonus", "in"},
		{"bayar listrik 250rb", 250000, "PLN", "out"},
		{"nonton bioskop 75k", 75000, "Entertain", "out"},
	}
	for _, tc := range cases {
		rows := ParseIndonesian(tc.text, today)
		if len(rows) != 1 {
			t.Fatalf("%q: expected 1 row, got %d (%+v)", tc.text, len(rows), rows)
		}
		row := rows[0]
		if row.Amount != tc.amount {
			t.Errorf("%q: amount = %d, want %d", tc.text, row.Amount, tc.amount)
		}
		if row.Category != tc.category {
			t.Errorf("%q: category = %q, want %q", tc.text, row.Category, tc.category)
		}
		if row.Direction != tc.dir {
			t.Errorf("%q: direction = %q, want %q", tc.text, row.Direction, tc.dir)
		}
		if row.Date != "2026-11-02" {
			t.Errorf("%q: date = %q, want 2026-11-02", tc.text, row.Date)
		}
		if row.Confidence <= 0 || row.Confidence > 1 {
			t.Errorf("%q: confidence = %v", tc.text, row.Confidence)
		}
	}
}

func TestParseIndonesianMultipleLinesAndRelativeDates(t *testing.T) {
	rows := ParseIndonesian("kemarin\nmakan siang 35rb\nkopi 18k\nhari ini\nparkir 5rb", testToday())
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows, got %d: %+v", len(rows), rows)
	}
	if rows[0].Date != "2026-11-01" || rows[1].Date != "2026-11-01" {
		t.Errorf("yesterday rows have wrong dates: %+v", rows[:2])
	}
	if rows[2].Date != "2026-11-02" {
		t.Errorf("today row date = %q", rows[2].Date)
	}
	if rows[2].Category != "Transport" {
		t.Errorf("parkir category = %q, want Transport", rows[2].Category)
	}
}

func TestParseIndonesianExplicitDate(t *testing.T) {
	rows := ParseIndonesian("02/11/2026 makan malam 60rb", testToday())
	if len(rows) != 1 || rows[0].Date != "2026-11-02" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
}

func TestParseAmountString(t *testing.T) {
	cases := map[string]int64{
		"20K":       20000,
		"15rb":      15000,
		"12jt":      12000000,
		"Rp 25.000": 25000,
		"1,5jt":     1500000,
		"IDR 1.250": 1250,
		"250000":    250000,
		"Rp100.000": 100000,
		"2 juta":    2000000,
		"100 ribu":  100000,
	}
	for input, want := range cases {
		got, err := ParseAmountString(input)
		if err != nil {
			t.Errorf("%q: unexpected error %v", input, err)
			continue
		}
		if got != want {
			t.Errorf("%q: got %d, want %d", input, got, want)
		}
	}
	if _, err := ParseAmountString("abc"); err == nil {
		t.Error("expected error for non-numeric amount")
	}
	if _, err := ParseAmountString("0"); err == nil {
		t.Error("expected error for zero amount")
	}
}

func TestNormalizeDate(t *testing.T) {
	today := testToday()
	cases := map[string]string{
		"":                "2026-11-02",
		"hari ini":        "2026-11-02",
		"kemarin":         "2026-11-01",
		"2026-10-31":      "2026-10-31",
		"31/10/2026":      "2026-10-31",
		"31 Oktober 2026": "2026-10-31",
		"Oct 31, 2026":    "2026-10-31",
		"garbage":         "2026-11-02",
	}
	for input, want := range cases {
		if got := NormalizeDate(input, today); got != want {
			t.Errorf("NormalizeDate(%q) = %q, want %q", input, got, want)
		}
	}
}
