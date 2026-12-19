package bot

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"wallt/bot/internal/api"
)

type command struct {
	Name string
	Args []string
}

func parseCommand(text string) (command, bool) {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return command{}, false
	}
	name := strings.ToLower(fields[0])
	if index := strings.IndexByte(name, '@'); index >= 0 {
		name = name[:index]
	}
	name = strings.TrimPrefix(name, "/")
	if name == "" {
		return command{}, false
	}
	return command{Name: name, Args: fields[1:]}, true
}

func parseAmount(raw string) (int64, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	value = strings.ReplaceAll(value, "rp", "")
	value = strings.ReplaceAll(value, " ", "")
	value = strings.ReplaceAll(value, "_", "")
	if value == "" {
		return 0, errors.New("nominal kosong")
	}

	multiplier := int64(1)
	switch {
	case strings.HasSuffix(value, "ribu"):
		multiplier = 1_000
		value = strings.TrimSuffix(value, "ribu")
	case strings.HasSuffix(value, "juta"):
		multiplier = 1_000_000
		value = strings.TrimSuffix(value, "juta")
	case strings.HasSuffix(value, "miliar"), strings.HasSuffix(value, "milyar"):
		multiplier = 1_000_000_000
		value = strings.TrimSuffix(strings.TrimSuffix(value, "miliar"), "milyar")
	case strings.HasSuffix(value, "rb"):
		multiplier = 1_000
		value = strings.TrimSuffix(value, "rb")
	case strings.HasSuffix(value, "jt"):
		multiplier = 1_000_000
		value = strings.TrimSuffix(value, "jt")
	case strings.HasSuffix(value, "k"):
		multiplier = 1_000
		value = strings.TrimSuffix(value, "k")
	}
	if value == "" {
		return 0, errors.New("nominal tidak valid")
	}
	for _, r := range value {
		if (r < '0' || r > '9') && r != '.' && r != ',' {
			return 0, errors.New("nominal tidak valid")
		}
	}

	if multiplier > 1 {
		separators := strings.Count(value, ".") + strings.Count(value, ",")
		if separators == 1 {
			index := strings.LastIndexAny(value, ".,")
			fraction := value[index+1:]
			if index > 0 && len(fraction) > 0 && len(fraction) <= 2 {
				wholePart := digitsOnly(value[:index])
				fractionPart := digitsOnly(fraction)
				if wholePart == "" || fractionPart == "" {
					return 0, errors.New("nominal tidak valid")
				}
				whole, err := strconv.ParseInt(wholePart, 10, 64)
				if err != nil {
					return 0, errors.New("nominal terlalu besar")
				}
				fractionValue, err := strconv.ParseInt(fractionPart, 10, 64)
				if err != nil {
					return 0, errors.New("nominal tidak valid")
				}
				divisor := int64(math.Pow10(len(fractionPart)))
				if whole > (math.MaxInt64-fractionValue*multiplier/divisor)/multiplier {
					return 0, errors.New("nominal terlalu besar")
				}
				amount := whole*multiplier + fractionValue*multiplier/divisor
				if amount <= 0 {
					return 0, errors.New("nominal harus lebih dari 0")
				}
				return amount, nil
			}
		}
	}

	value = strings.ReplaceAll(value, ".", "")
	value = strings.ReplaceAll(value, ",", "")
	value = digitsOnly(value)
	if value == "" {
		return 0, errors.New("nominal tidak valid")
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, errors.New("nominal terlalu besar")
	}
	if parsed > math.MaxInt64/multiplier {
		return 0, errors.New("nominal terlalu besar")
	}
	amount := parsed * multiplier
	if amount <= 0 {
		return 0, errors.New("nominal harus lebih dari 0")
	}
	return amount, nil
}

func digitsOnly(value string) string {
	var builder strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

func categoryKind(direction string) string {
	if direction == "in" {
		return "income"
	}
	return "expense"
}

func findCategory(categories []api.Category, raw string) (*api.Category, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil, errors.New("kategori kosong")
	}
	if id, err := strconv.ParseInt(value, 10, 64); err == nil && id > 0 {
		for index := range categories {
			if categories[index].ID == id && !categories[index].Archived {
				return &categories[index], nil
			}
		}
		return nil, fmt.Errorf("kategori #%d tidak ditemukan", id)
	}

	var exact *api.Category
	var matches []api.Category
	for index := range categories {
		category := &categories[index]
		if category.Archived {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(category.Name), value) {
			exact = category
			break
		}
		if strings.Contains(strings.ToLower(category.Name), strings.ToLower(value)) {
			matches = append(matches, *category)
		}
	}
	if exact != nil {
		return exact, nil
	}
	if len(matches) == 1 {
		return &matches[0], nil
	}
	if len(matches) > 1 {
		return nil, fmt.Errorf("kategori %q ambigu", value)
	}
	return nil, fmt.Errorf("kategori %q tidak ditemukan", value)
}

func categoryChoices(categories []api.Category) string {
	names := make([]string, 0, len(categories))
	for _, category := range categories {
		if category.Archived {
			continue
		}
		names = append(names, category.Name)
		if len(names) == 12 {
			break
		}
	}
	if len(names) == 0 {
		return "belum ada kategori"
	}
	return strings.Join(names, ", ")
}
