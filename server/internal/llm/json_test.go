package llm

import (
	"testing"
	"time"
)

func TestParseLLMTransactions(t *testing.T) {
	content := "```json\n" + `{
		"transactions": [
			{"date":"02/11/2026","description":"makan siang","amount":"Rp 25.000","direction":"out","category":"food","confidence":0.92},
			{"date":"kemarin","description":"gaji","amount":12000000,"direction":"income","category":"Gaji","confidence":95},
			{"date":"2026-13-99","description":"invalid amount","amount":0,"direction":"out","category":"Etc"}
		]
	}` + "\n```"
	rows, err := ParseLLMTransactions(content, time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("ParseLLMTransactions: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 valid rows, got %d: %+v", len(rows), rows)
	}
	if rows[0].Date != "2026-11-02" || rows[0].Amount != 25000 || rows[0].Direction != "out" || rows[0].Category != "food" {
		t.Errorf("first row = %+v", rows[0])
	}
	if rows[0].Confidence != 0.92 {
		t.Errorf("confidence = %v, want 0.92", rows[0].Confidence)
	}
	if rows[1].Date != "2026-11-01" || rows[1].Amount != 12000000 || rows[1].Direction != "in" || rows[1].Category != "Gaji" {
		t.Errorf("second row = %+v", rows[1])
	}
	if rows[1].Confidence != 0.95 {
		t.Errorf("normalized confidence = %v, want 0.95", rows[1].Confidence)
	}
}

func TestParseLLMTransactionsDirectArray(t *testing.T) {
	content := `[{"date":"2026-11-01","description":"kopi","amount":15000,"direction":"out","category":"Food"}]`
	rows, err := ParseLLMTransactions(content, time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("ParseLLMTransactions: %v", err)
	}
	if len(rows) != 1 || rows[0].Amount != 15000 || rows[0].Confidence != 0.5 {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestParseLLMTransactionsInvalid(t *testing.T) {
	if _, err := ParseLLMTransactions("not json", time.Now()); err == nil {
		t.Error("expected error for invalid json")
	}
	if _, err := ParseLLMTransactions(`{"transactions":[]}`, time.Now()); err == nil {
		t.Error("expected error for empty transactions")
	}
	if _, err := ParseLLMTransactions(`{"transactions":[{"amount":"abc"}]}`, time.Now()); err == nil {
		t.Error("expected error for no valid transactions")
	}
}
