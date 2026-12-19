package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var ErrDisabled = errors.New("llm is not configured")

type Client struct {
	baseURL     string
	apiKey      string
	textModel   string
	visionModel string
	http        *http.Client
}

func New(baseURL, apiKey, textModel, visionModel string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &Client{
		baseURL:     strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		apiKey:      strings.TrimSpace(apiKey),
		textModel:   strings.TrimSpace(textModel),
		visionModel: strings.TrimSpace(visionModel),
		http:        &http.Client{Timeout: timeout},
	}
}

func (c *Client) Enabled() bool {
	return c != nil && c.baseURL != "" && c.textModel != ""
}

func (c *Client) VisionEnabled() bool {
	return c != nil && c.baseURL != "" && c.visionModel != ""
}

type chatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type imageURL struct {
	URL string `json:"url"`
}

type contentPart struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
}

func (c *Client) chat(ctx context.Context, model string, messages []chatMessage) (string, error) {
	if c == nil || c.baseURL == "" {
		return "", ErrDisabled
	}
	if strings.TrimSpace(model) == "" {
		return "", ErrDisabled
	}
	endpoint := c.baseURL
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}
	body, err := json.Marshal(chatRequest{Model: model, Messages: messages, Temperature: 0})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("llm request: %w", err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", fmt.Errorf("llm read: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		snippet := strings.TrimSpace(string(payload))
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return "", fmt.Errorf("llm status %d: %s", resp.StatusCode, snippet)
	}
	var decoded struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return "", fmt.Errorf("llm response: %w", err)
	}
	if len(decoded.Choices) == 0 {
		return "", errors.New("llm returned no choices")
	}
	text, err := contentText(decoded.Choices[0].Message.Content)
	if err != nil {
		return "", err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("llm returned empty content")
	}
	return text, nil
}

func contentText(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, nil
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err == nil {
		var b strings.Builder
		for _, p := range parts {
			if p.Text != "" {
				b.WriteString(p.Text)
			}
		}
		return b.String(), nil
	}
	return "", errors.New("unsupported llm content shape")
}

func (c *Client) ExtractText(ctx context.Context, image []byte, mime string, today string) (string, error) {
	if !c.VisionEnabled() {
		return "", ErrDisabled
	}
	prompt := "Extract all readable text from this image exactly as written. Preserve line breaks. " +
		"Return plain text only, with no commentary. Today's date is " + today + "."
	parts := []contentPart{
		{Type: "text", Text: prompt},
		{Type: "image_url", ImageURL: &imageURL{URL: "data:" + mime + ";base64," + encodeBase64(image)}},
	}
	return c.chat(ctx, c.visionModel, []chatMessage{{Role: "user", Content: parts}})
}

func (c *Client) ExtractTransactions(ctx context.Context, text, today string, categories []string) (string, error) {
	if !c.Enabled() {
		return "", ErrDisabled
	}
	catList := strings.Join(categories, ", ")
	if catList == "" {
		catList = "Etc"
	}
	prompt := `You extract personal finance transactions from Indonesian or English text.
Return ONLY valid JSON, with no markdown fences and no commentary, using exactly this shape:
{"transactions":[{"date":"YYYY-MM-DD","description":"short description","amount":25000,"direction":"out","category":"Food","confidence":0.9}]}

Rules:
- "amount" is a positive integer in Indonesian rupiah, never a string and never with decimals.
- "direction" is "out" for spending and "in" for income.
- "date" must be YYYY-MM-DD. Resolve relative dates against today.
- "category" must be one of these existing names when possible: ` + catList + `
- If unsure, use "Etc" and lower the confidence.
- One row per transaction. Do not invent transactions that are not in the text.
- Today is ` + today + `.

Text:
` + text
	return c.chat(ctx, c.textModel, []chatMessage{
		{Role: "system", Content: "You extract structured financial data. Output strict JSON only."},
		{Role: "user", Content: prompt},
	})
}

func encodeBase64(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}
