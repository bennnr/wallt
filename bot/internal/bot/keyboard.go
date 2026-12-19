package bot

import (
	"strconv"
	"strings"

	"wallt/bot/internal/api"
	"wallt/bot/internal/telegram"
)

const categoryPageSize = 8

func draftURL(publicBaseURL string, draftID int64) string {
	return strings.TrimRight(publicBaseURL, "/") + "/drafts/" + strconv.FormatInt(draftID, 10)
}

func buildDraftKeyboard(draftID int64, publicBaseURL string) *telegram.InlineKeyboardMarkup {
	return &telegram.InlineKeyboardMarkup{
		InlineKeyboard: [][]telegram.InlineKeyboardButton{
			{
				{Text: "Approve", CallbackData: approveData(draftID)},
				{Text: "Reject", CallbackData: rejectData(draftID)},
			},
			{
				{Text: "Validasi baris", CallbackData: rowsData(draftID)},
				{Text: "Review web", URL: draftURL(publicBaseURL, draftID)},
			},
		},
	}
}

func buildCategoryKeyboard(draftID, rowID int64, categories []api.Category, page int) *telegram.InlineKeyboardMarkup {
	active := make([]api.Category, 0, len(categories))
	for _, category := range categories {
		if !category.Archived {
			active = append(active, category)
		}
	}

	totalPages := (len(active) + categoryPageSize - 1) / categoryPageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page < 0 {
		page = 0
	}
	if page >= totalPages {
		page = totalPages - 1
	}
	start := page * categoryPageSize
	end := start + categoryPageSize
	if end > len(active) {
		end = len(active)
	}

	rows := make([][]telegram.InlineKeyboardButton, 0, categoryPageSize/2+3)
	current := make([]telegram.InlineKeyboardButton, 0, 2)
	for _, category := range active[start:end] {
		name := cleanText(category.Name, 32)
		if name == "" {
			name = "Kategori #" + strconv.FormatInt(category.ID, 10)
		}
		current = append(current, telegram.InlineKeyboardButton{
			Text:         name,
			CallbackData: setCategoryData(draftID, rowID, category.ID),
		})
		if len(current) == 2 {
			rows = append(rows, current)
			current = make([]telegram.InlineKeyboardButton, 0, 2)
		}
	}
	if len(current) > 0 {
		rows = append(rows, current)
	}

	if totalPages > 1 {
		navigation := make([]telegram.InlineKeyboardButton, 0, 2)
		if page > 0 {
			navigation = append(navigation, telegram.InlineKeyboardButton{
				Text:         "< Sebelumnya",
				CallbackData: categoryPageData(draftID, rowID, page-1),
			})
		}
		if page+1 < totalPages {
			navigation = append(navigation, telegram.InlineKeyboardButton{
				Text:         "Berikutnya >",
				CallbackData: categoryPageData(draftID, rowID, page+1),
			})
		}
		if len(navigation) > 0 {
			rows = append(rows, navigation)
		}
	}

	rows = append(rows, []telegram.InlineKeyboardButton{
		{Text: "Skip", CallbackData: skipRowData(draftID, rowID)},
	})
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func setCategoryData(draftID, rowID, categoryID int64) string {
	return encodeCallback("setcat", draftID, rowID, categoryID)
}

func categoryPageData(draftID, rowID int64, page int) string {
	return encodeCallback("catpage", draftID, rowID, int64(page))
}

func skipRowData(draftID, rowID int64) string {
	return encodeCallback("skip", draftID, rowID)
}

func approveData(draftID int64) string {
	return encodeCallback("approve", draftID)
}

func rejectData(draftID int64) string {
	return encodeCallback("reject", draftID)
}

func rowsData(draftID int64) string {
	return encodeCallback("rows", draftID)
}
