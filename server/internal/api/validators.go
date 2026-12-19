package api

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const maxAmount int64 = 1_000_000_000_000
const maxBalance int64 = 1_000_000_000_000_000

var colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func validAccountType(v string) bool {
	switch v {
	case "bank", "ewallet", "cash", "savings", "credit":
		return true
	}
	return false
}

func validTransactionType(v string) bool {
	switch v {
	case "expense", "income", "transfer", "saving", "bill":
		return true
	}
	return false
}

func validCategoryKind(v string) bool {
	switch v {
	case "expense", "income", "saving":
		return true
	}
	return false
}

func validDirection(v string) bool {
	return v == "in" || v == "out"
}

func validRecurrence(v string) bool {
	switch v {
	case "monthly", "weekly", "yearly", "once":
		return true
	}
	return false
}

func validAmount(v int64) bool {
	return v > 0 && v <= maxAmount
}

func validColor(v string) bool {
	return v == "" || colorRe.MatchString(v)
}

func trimString(v string, max int) (string, bool) {
	v = strings.TrimSpace(v)
	if utf8.RuneCountInString(v) > max {
		return "", false
	}
	return v, true
}
