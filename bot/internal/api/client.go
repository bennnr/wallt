package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const responseLimit = 8 << 20

type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

func NewClient(baseURL, token string) *Client {
	return &Client{
		baseURL: baseURL,
		token:   token,
		http:    &http.Client{Timeout: 90 * time.Second},
	}
}

type RowPatch struct {
	CategoryID *int64 `json:"category_id,omitempty"`
	Date       string `json:"date,omitempty"`
	Amount     *int64 `json:"amount,omitempty"`
	Direction  string `json:"direction,omitempty"`
	Selected   *bool  `json:"selected,omitempty"`
}

type interpretRequest struct {
	TelegramUserID int64  `json:"telegram_user_id"`
	ChatID         int64  `json:"chat_id"`
	Text           string `json:"text,omitempty"`
	ImageBase64    string `json:"image_base64,omitempty"`
	Mime           string `json:"mime,omitempty"`
	OCRText        string `json:"ocr_text,omitempty"`
	Caption        string `json:"caption,omitempty"`
}

func (c *Client) Link(ctx context.Context, telegramID, chatID int64, username, code string) (*LinkResult, error) {
	body := struct {
		Code           string `json:"code"`
		TelegramUserID int64  `json:"telegram_user_id"`
		ChatID         int64  `json:"chat_id"`
		Username       string `json:"username"`
	}{
		Code:           code,
		TelegramUserID: telegramID,
		ChatID:         chatID,
		Username:       username,
	}
	var result LinkResult
	if err := c.do(ctx, http.MethodPost, "/api/bot/link", telegramID, chatID, body, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) LinkStatus(ctx context.Context, telegramID, chatID int64) (*LinkStatus, error) {
	query := url.Values{}
	query.Set("telegram_user_id", strconv.FormatInt(telegramID, 10))
	path := "/api/bot/link-status?" + query.Encode()
	var result LinkStatus
	if err := c.do(ctx, http.MethodGet, path, telegramID, chatID, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) InterpretText(ctx context.Context, telegramID, chatID int64, text string) (*InterpretResult, error) {
	body := interpretRequest{
		TelegramUserID: telegramID,
		ChatID:         chatID,
		Text:           text,
	}
	return c.interpret(ctx, telegramID, chatID, body)
}

func (c *Client) InterpretImage(ctx context.Context, telegramID, chatID int64, imageBase64, mime, caption, ocrText string) (*InterpretResult, error) {
	body := interpretRequest{
		TelegramUserID: telegramID,
		ChatID:         chatID,
		ImageBase64:    imageBase64,
		Mime:           mime,
		Caption:        caption,
		OCRText:        ocrText,
	}
	return c.interpret(ctx, telegramID, chatID, body)
}

func (c *Client) interpret(ctx context.Context, telegramID, chatID int64, body interpretRequest) (*InterpretResult, error) {
	var result InterpretResult
	if err := c.do(ctx, http.MethodPost, "/api/bot/interpret", telegramID, chatID, body, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) Ask(ctx context.Context, telegramID, chatID int64, text string, history []AskTurn, force bool) (*AskResult, error) {
	body := struct {
		Text    string    `json:"text"`
		History []AskTurn `json:"history,omitempty"`
		Force   bool      `json:"force,omitempty"`
	}{Text: text, History: history, Force: force}
	var result AskResult
	if err := c.do(ctx, http.MethodPost, "/api/bot/ask", telegramID, chatID, body, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) Drafts(ctx context.Context, telegramID, chatID int64) ([]Draft, error) {
	path := "/api/bot/drafts?status=pending"
	var drafts []Draft
	if err := c.do(ctx, http.MethodGet, path, telegramID, chatID, nil, &drafts); err != nil {
		return nil, err
	}
	return drafts, nil
}

func (c *Client) Approve(ctx context.Context, telegramID, chatID, draftID int64, accountID *int64) (*ApproveResult, error) {
	body := struct {
		RowIDs    []int64 `json:"row_ids,omitempty"`
		AccountID *int64  `json:"account_id,omitempty"`
	}{AccountID: accountID}
	path := "/api/bot/drafts/" + strconv.FormatInt(draftID, 10) + "/approve"
	var result ApproveResult
	if err := c.do(ctx, http.MethodPost, path, telegramID, chatID, body, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) Reject(ctx context.Context, telegramID, chatID, draftID int64) (*Draft, error) {
	path := "/api/bot/drafts/" + strconv.FormatInt(draftID, 10) + "/reject"
	var result struct {
		Draft Draft `json:"draft"`
	}
	if err := c.do(ctx, http.MethodPost, path, telegramID, chatID, struct{}{}, &result); err != nil {
		return nil, err
	}
	return &result.Draft, nil
}

func (c *Client) SetRow(ctx context.Context, telegramID, chatID, draftID, rowID int64, patch RowPatch) (*DraftRow, error) {
	path := "/api/bot/drafts/" + strconv.FormatInt(draftID, 10) + "/rows/" + strconv.FormatInt(rowID, 10)
	var result SetRowResult
	if err := c.do(ctx, http.MethodPatch, path, telegramID, chatID, patch, &result); err != nil {
		return nil, err
	}
	return &result.Row, nil
}

func (c *Client) Today(ctx context.Context, telegramID, chatID int64) (*Today, error) {
	var result Today
	if err := c.do(ctx, http.MethodGet, "/api/bot/today", telegramID, chatID, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) Summary(ctx context.Context, telegramID, chatID int64, month string) (*SummaryResponse, error) {
	query := url.Values{}
	if month != "" {
		query.Set("month", month)
	}
	path := "/api/bot/summary"
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var result SummaryResponse
	if err := c.do(ctx, http.MethodGet, path, telegramID, chatID, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) Accounts(ctx context.Context, telegramID, chatID int64) ([]Account, error) {
	var result []Account
	if err := c.do(ctx, http.MethodGet, "/api/bot/accounts", telegramID, chatID, nil, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func (c *Client) Categories(ctx context.Context, telegramID, chatID int64, kind string) ([]Category, error) {
	path := "/api/bot/categories"
	if kind != "" {
		query := url.Values{}
		query.Set("kind", kind)
		path += "?" + query.Encode()
	}
	var result []Category
	if err := c.do(ctx, http.MethodGet, path, telegramID, chatID, nil, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func (c *Client) do(ctx context.Context, method, path string, telegramID, chatID int64, body, out any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("api request encoding failed: %w", err)
		}
		reader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("api request is invalid: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Bot-Token", c.token)
	req.Header.Set("X-Telegram-Id", strconv.FormatInt(telegramID, 10))
	if chatID != 0 {
		req.Header.Set("X-Telegram-Chat-Id", strconv.FormatInt(chatID, 10))
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return &TransportError{cause: err}
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, responseLimit))
	if err != nil {
		return &TransportError{cause: err}
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if out == nil || len(raw) == 0 {
			return nil
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("api response decoding failed: %w", err)
		}
		return nil
	}

	var envelope struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Field   string `json:"field"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &envelope)
	message := envelope.Error.Message
	if message == "" {
		message = http.StatusText(resp.StatusCode)
	}
	return &Error{
		StatusCode: resp.StatusCode,
		Code:       envelope.Error.Code,
		Message:    message,
		Field:      envelope.Error.Field,
	}
}

type TransportError struct {
	cause error
}

func (e *TransportError) Error() string {
	return "api transport error: " + e.cause.Error()
}

func (e *TransportError) Unwrap() error {
	return e.cause
}
