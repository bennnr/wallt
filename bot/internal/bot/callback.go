package bot

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	cbApprove = "approve"
	cbReject  = "reject"
	cbRows    = "rows"
	cbSetCat  = "setcat"
	cbPage    = "catpage"
	cbSkip    = "skip"

	maxCallbackBytes = 64
)

type CallbackData struct {
	Action     string
	DraftID    int64
	RowID      int64
	CategoryID int64
	Page       int
}

func ParseCallback(data string) (CallbackData, error) {
	parts := strings.Split(data, ":")
	if len(parts) < 2 || parts[0] == "" {
		return CallbackData{}, errors.New("callback data is empty")
	}
	action := parts[0]
	base := 10
	if strings.HasPrefix(action, "x") && len(action) > 1 {
		action = action[1:]
		base = 36
	}
	result := CallbackData{Action: action}

	parseID := func(value string) (int64, error) {
		if value == "" {
			return 0, errors.New("callback id is empty")
		}
		id, err := strconv.ParseInt(value, base, 64)
		if err != nil || id <= 0 {
			return 0, fmt.Errorf("callback id %q is invalid", value)
		}
		return id, nil
	}

	switch result.Action {
	case cbApprove, cbReject, cbRows:
		if len(parts) != 2 {
			return CallbackData{}, errors.New("callback expects one id")
		}
		id, err := parseID(parts[1])
		if err != nil {
			return CallbackData{}, err
		}
		result.DraftID = id
	case cbSetCat:
		if len(parts) != 4 {
			return CallbackData{}, errors.New("setcat expects three ids")
		}
		draftID, err := parseID(parts[1])
		if err != nil {
			return CallbackData{}, err
		}
		rowID, err := parseID(parts[2])
		if err != nil {
			return CallbackData{}, err
		}
		categoryID, err := parseID(parts[3])
		if err != nil {
			return CallbackData{}, err
		}
		result.DraftID = draftID
		result.RowID = rowID
		result.CategoryID = categoryID
	case cbPage:
		if len(parts) != 4 {
			return CallbackData{}, errors.New("catpage expects three numbers")
		}
		draftID, err := parseID(parts[1])
		if err != nil {
			return CallbackData{}, err
		}
		rowID, err := parseID(parts[2])
		if err != nil {
			return CallbackData{}, err
		}
		pageValue, err := strconv.ParseInt(parts[3], base, 32)
		if err != nil || pageValue < 0 {
			return CallbackData{}, errors.New("category page is invalid")
		}
		page := int(pageValue)
		result.DraftID = draftID
		result.RowID = rowID
		result.Page = page
	case cbSkip:
		if len(parts) != 3 {
			return CallbackData{}, errors.New("skip expects two ids")
		}
		draftID, err := parseID(parts[1])
		if err != nil {
			return CallbackData{}, err
		}
		rowID, err := parseID(parts[2])
		if err != nil {
			return CallbackData{}, err
		}
		result.DraftID = draftID
		result.RowID = rowID
	default:
		return CallbackData{}, fmt.Errorf("unknown callback action %q", result.Action)
	}
	return result, nil
}

func encodeCallback(action string, ids ...int64) string {
	var builder strings.Builder
	builder.WriteString(action)
	for _, id := range ids {
		builder.WriteByte(':')
		builder.WriteString(strconv.FormatInt(id, 10))
	}
	encoded := builder.String()
	if len(encoded) <= maxCallbackBytes {
		return encoded
	}

	builder.Reset()
	builder.WriteByte('x')
	builder.WriteString(action)
	for _, id := range ids {
		builder.WriteByte(':')
		builder.WriteString(strconv.FormatInt(id, 36))
	}
	return builder.String()
}
