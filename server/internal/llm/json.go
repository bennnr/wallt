package llm

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type rawRow struct {
	Date        string          `json:"date"`
	Description string          `json:"description"`
	Amount      json.RawMessage `json:"amount"`
	Direction   string          `json:"direction"`
	Category    string          `json:"category"`
	Confidence  *float64        `json:"confidence"`
}

func ParseLLMTransactions(content string, today time.Time) ([]Row, error) {
	if today.IsZero() {
		today = time.Now()
	}
	content = stripCodeFence(content)
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, errors.New("empty llm content")
	}
	payload := content
	if strings.HasPrefix(content, "[") {
		if j := strings.LastIndex(content, "]"); j > 0 {
			payload = content[:j+1]
		}
	} else if i := strings.Index(content, "{"); i >= 0 {
		if j := strings.LastIndex(content, "}"); j > i {
			payload = content[i : j+1]
		}
	}

	var envelope struct {
		Transactions []rawRow `json:"transactions"`
	}
	if err := json.Unmarshal([]byte(payload), &envelope); err != nil {
		var direct []rawRow
		if err2 := json.Unmarshal([]byte(payload), &direct); err2 != nil {
			return nil, fmt.Errorf("invalid llm json: %w", err)
		}
		envelope.Transactions = direct
	}
	if len(envelope.Transactions) == 0 {
		return nil, errors.New("llm json has no transactions")
	}
	out := make([]Row, 0, len(envelope.Transactions))
	for _, r := range envelope.Transactions {
		amount, err := parseRawAmount(r.Amount)
		if err != nil || amount <= 0 {
			continue
		}
		description := cleanDescription(r.Description)
		direction := strings.ToLower(strings.TrimSpace(r.Direction))
		switch direction {
		case "in", "income", "masuk", "pemasukan", "credit", "kredit":
			direction = "in"
		default:
			direction = "out"
		}
		category := strings.TrimSpace(r.Category)
		if category == "" {
			category = "Etc"
		}
		if len(category) > 100 {
			category = category[:100]
		}
		confidence := 0.5
		if r.Confidence != nil {
			confidence = *r.Confidence
			if confidence > 1 {
				if confidence <= 100 {
					confidence /= 100
				} else {
					confidence = 1
				}
			}
			if confidence < 0 {
				confidence = 0
			}
		}
		out = append(out, Row{
			Date:        NormalizeDate(r.Date, today),
			Description: description,
			Amount:      amount,
			Direction:   direction,
			Category:    category,
			Confidence:  confidence,
		})
		if len(out) >= 200 {
			break
		}
	}
	if len(out) == 0 {
		return nil, errors.New("llm json has no valid transactions")
	}
	return out, nil
}

func parseRawAmount(raw json.RawMessage) (int64, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, errors.New("missing amount")
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return ParseAmountString(s)
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		if v, err := n.Int64(); err == nil {
			if v <= 0 || v > 1_000_000_000_000_000 {
				return 0, errors.New("amount out of range")
			}
			return v, nil
		}
		f, err := n.Float64()
		if err != nil || f <= 0 || f > 1_000_000_000_000_000 {
			return 0, errors.New("amount out of range")
		}
		if f != float64(int64(f)) {
			return 0, errors.New("amount must be an integer")
		}
		return int64(f), nil
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		if f <= 0 || f > 1_000_000_000_000_000 || f != float64(int64(f)) {
			return 0, errors.New("amount out of range")
		}
		return int64(f), nil
	}
	return 0, errors.New("invalid amount")
}

func stripCodeFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```")
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.LastIndex(s, "```"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func ExtractJSONObject(content string) (string, error) {
	content = stripCodeFence(content)
	i := strings.Index(content, "{")
	j := strings.LastIndex(content, "}")
	if i < 0 || j <= i {
		return "", errors.New("llm content has no json object")
	}
	return content[i : j+1], nil
}
