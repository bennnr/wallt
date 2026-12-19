package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	apiBaseURL   = "https://api.telegram.org"
	maxDownload  = 20 << 20
	requestLimit = 8 << 20
)

type Error struct {
	Code        int
	Description string
	RetryAfter  int
}

func (e *Error) Error() string {
	if e.Description == "" {
		return fmt.Sprintf("telegram api error %d", e.Code)
	}
	return fmt.Sprintf("telegram api error %d: %s", e.Code, e.Description)
}

type TransportError struct {
	cause error
}

func (e *TransportError) Error() string {
	return "telegram transport error: " + e.cause.Error()
}

func (e *TransportError) Unwrap() error {
	return e.cause
}

type Client struct {
	token  string
	base   string
	http   *http.Client
	logger *log.Logger
}

func NewClient(token string, logger *log.Logger) *Client {
	return &Client{
		token:  token,
		base:   apiBaseURL,
		http:   &http.Client{Timeout: 60 * time.Second},
		logger: logger,
	}
}

func (c *Client) WithBaseURL(base string) *Client {
	c.base = strings.TrimRight(base, "/")
	return c
}

func (c *Client) GetUpdates(ctx context.Context, offset int64, timeoutSeconds int) ([]Update, error) {
	payload := map[string]any{
		"offset":          offset,
		"timeout":         timeoutSeconds,
		"allowed_updates": []string{"message", "callback_query"},
	}
	var updates []Update
	if err := c.call(ctx, "getUpdates", payload, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

func (c *Client) SendMessage(ctx context.Context, chatID int64, text, parseMode string, markup *InlineKeyboardMarkup) (Message, error) {
	payload := struct {
		ChatID                int64                 `json:"chat_id"`
		Text                  string                `json:"text"`
		ParseMode             string                `json:"parse_mode,omitempty"`
		ReplyMarkup           *InlineKeyboardMarkup `json:"reply_markup,omitempty"`
		DisableWebPagePreview bool                  `json:"disable_web_page_preview,omitempty"`
	}{
		ChatID:                chatID,
		Text:                  text,
		ParseMode:             parseMode,
		ReplyMarkup:           markup,
		DisableWebPagePreview: true,
	}
	var message Message
	if err := c.call(ctx, "sendMessage", payload, &message); err != nil {
		return Message{}, err
	}
	return message, nil
}

func (c *Client) EditMessageText(ctx context.Context, chatID int64, messageID int, text, parseMode string, markup *InlineKeyboardMarkup) error {
	payload := struct {
		ChatID                int64                 `json:"chat_id"`
		MessageID             int                   `json:"message_id"`
		Text                  string                `json:"text"`
		ParseMode             string                `json:"parse_mode,omitempty"`
		ReplyMarkup           *InlineKeyboardMarkup `json:"reply_markup,omitempty"`
		DisableWebPagePreview bool                  `json:"disable_web_page_preview,omitempty"`
	}{
		ChatID:                chatID,
		MessageID:             messageID,
		Text:                  text,
		ParseMode:             parseMode,
		ReplyMarkup:           markup,
		DisableWebPagePreview: true,
	}
	var ignored json.RawMessage
	return c.call(ctx, "editMessageText", payload, &ignored)
}

func (c *Client) AnswerCallbackQuery(ctx context.Context, callbackID, text string, showAlert bool) error {
	payload := struct {
		CallbackQueryID string `json:"callback_query_id"`
		Text            string `json:"text,omitempty"`
		ShowAlert       bool   `json:"show_alert,omitempty"`
	}{
		CallbackQueryID: callbackID,
		Text:            text,
		ShowAlert:       showAlert,
	}
	var ignored json.RawMessage
	return c.call(ctx, "answerCallbackQuery", payload, &ignored)
}

func (c *Client) DownloadFile(ctx context.Context, fileID string, dst io.Writer) error {
	var file File
	if err := c.call(ctx, "getFile", map[string]string{"file_id": fileID}, &file); err != nil {
		return err
	}
	if file.FilePath == "" {
		return errors.New("telegram file path is empty")
	}

	endpoint := c.base + "/file/bot" + c.token + "/" + file.FilePath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return errors.New("telegram file request is invalid")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return &TransportError{cause: transportCause(err)}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("telegram file download status %d", resp.StatusCode)
	}
	written, err := io.Copy(dst, io.LimitReader(resp.Body, maxDownload+1))
	if err != nil {
		return &TransportError{cause: transportCause(err)}
	}
	if written > maxDownload {
		return errors.New("telegram file is too large")
	}
	return nil
}

func (c *Client) call(ctx context.Context, method string, payload, out any) error {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		err := c.callOnce(ctx, method, payload, out)
		if err == nil {
			return nil
		}
		last = err
		delay, retry := retryDelay(err, attempt)
		if !retry || ctx.Err() != nil {
			return err
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return err
		case <-timer.C:
		}
	}
	return last
}

func (c *Client) callOnce(ctx context.Context, method string, payload, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("telegram request encoding failed: %w", err)
	}
	endpoint := c.base + "/bot" + c.token + "/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("telegram request is invalid")
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return &TransportError{cause: transportCause(err)}
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, requestLimit))
	if err != nil {
		return &TransportError{cause: transportCause(err)}
	}

	var envelope struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Description string          `json:"description"`
		ErrorCode   int             `json:"error_code"`
		Parameters  struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("telegram returned an invalid response (status %d)", resp.StatusCode)
	}
	if !envelope.OK {
		code := envelope.ErrorCode
		if code == 0 {
			code = resp.StatusCode
		}
		return &Error{
			Code:        code,
			Description: envelope.Description,
			RetryAfter:  envelope.Parameters.RetryAfter,
		}
	}
	if out == nil {
		return nil
	}
	if len(envelope.Result) == 0 {
		return errors.New("telegram response has no result")
	}
	if err := json.Unmarshal(envelope.Result, out); err != nil {
		return fmt.Errorf("telegram response decoding failed: %w", err)
	}
	return nil
}

func retryDelay(err error, attempt int) (time.Duration, bool) {
	var apiErr *Error
	if errors.As(err, &apiErr) {
		if apiErr.Code == http.StatusTooManyRequests {
			delay := time.Duration(apiErr.RetryAfter) * time.Second
			if delay <= 0 {
				delay = time.Second
			}
			if delay > 30*time.Second {
				delay = 30 * time.Second
			}
			return delay, true
		}
		if apiErr.Code >= 500 {
			return backoff(attempt), true
		}
		return 0, false
	}
	var transportErr *TransportError
	if errors.As(err, &transportErr) {
		return backoff(attempt), true
	}
	return 0, false
}

func backoff(attempt int) time.Duration {
	delay := time.Second << attempt
	if delay > 8*time.Second {
		delay = 8 * time.Second
	}
	return delay
}

func transportCause(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		return urlErr.Err
	}
	return err
}
