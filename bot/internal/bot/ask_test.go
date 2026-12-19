package bot

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"wallt/bot/internal/api"
	"wallt/bot/internal/config"
	"wallt/bot/internal/telegram"
)

type fakeTelegram struct {
	mu   sync.Mutex
	sent []string
}

func (f *fakeTelegram) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		ChatID    int64  `json:"chat_id"`
		Text      string `json:"text"`
		ParseMode string `json:"parse_mode"`
	}
	_ = json.NewDecoder(r.Body).Decode(&payload)
	if strings.HasSuffix(r.URL.Path, "/sendMessage") {
		f.mu.Lock()
		f.sent = append(f.sent, payload.Text)
		f.mu.Unlock()
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":     true,
		"result": map[string]any{"message_id": 1, "chat": map[string]any{"id": payload.ChatID}},
	})
}

func (f *fakeTelegram) messages() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.sent...)
}

type askRecord struct {
	Text    string        `json:"text"`
	History []api.AskTurn `json:"history"`
	Force   bool          `json:"force"`
}

type fakeAPI struct {
	mu         sync.Mutex
	asks       []askRecord
	interprets []string
	askStatus  int
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/api/bot/ask":
		var rec askRecord
		_ = json.NewDecoder(r.Body).Decode(&rec)
		f.mu.Lock()
		f.asks = append(f.asks, rec)
		status := f.askStatus
		f.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "internal_error", "message": "boom"}})
			return
		}
		if strings.Contains(rec.Text, "?") || rec.Force {
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "answer", "answer": "Pengeluaran hari ini Rp125.000 <harian & tagihan>", "used_llm": false})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "not_question"})
	case "/api/bot/interpret":
		var body struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.interprets = append(f.interprets, body.Text)
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"draft": map[string]any{"id": 7, "status": "pending", "rows": []map[string]any{{
				"id": 1, "date": "2026-12-17", "description": "makan siang", "amount": 25000, "direction": "out", "selected": true,
			}}},
			"reply": "Draft dibuat",
		})
	default:
		http.NotFound(w, r)
	}
}

func newAskTestApp(t *testing.T) (*App, *fakeAPI, *fakeTelegram) {
	t.Helper()
	tg := &fakeTelegram{}
	tgSrv := httptest.NewServer(tg)
	t.Cleanup(tgSrv.Close)
	backend := &fakeAPI{}
	apiSrv := httptest.NewServer(backend)
	t.Cleanup(apiSrv.Close)
	logger := log.New(io.Discard, "", 0)
	app := New(config.Config{PublicBaseURL: "https://wallt.example.com", Location: time.UTC},
		api.NewClient(apiSrv.URL, "bot-test-token"),
		telegram.NewClient("TEST", logger).WithBaseURL(tgSrv.URL),
		logger)
	return app, backend, tg
}

func textUpdate(text string) telegram.Update {
	return telegram.Update{Message: &telegram.Message{
		From: &telegram.User{ID: 42},
		Chat: telegram.Chat{ID: 99},
		Text: text,
	}}
}

func TestQuestionIsAnsweredAndTransactionFallsThrough(t *testing.T) {
	app, backend, tg := newAskTestApp(t)
	ctx := context.Background()

	app.handleUpdate(ctx, textUpdate("berapa pengeluaran hari ini?"))
	sent := tg.messages()
	if len(sent) != 1 || sent[0] != "Pengeluaran hari ini Rp125.000 &lt;harian &amp; tagihan&gt;" {
		t.Fatalf("answer messages = %q", sent)
	}
	if len(backend.interprets) != 0 {
		t.Fatalf("question must not be interpreted: %q", backend.interprets)
	}

	app.handleUpdate(ctx, textUpdate("makan siang 25rb"))
	if len(backend.interprets) != 1 || backend.interprets[0] != "makan siang 25rb" {
		t.Fatalf("interpret calls = %q", backend.interprets)
	}
	sent = tg.messages()
	if len(sent) != 2 || !strings.Contains(sent[1], "Draft #7") {
		t.Fatalf("draft messages = %q", sent)
	}

	app.handleUpdate(ctx, textUpdate("kalau minggu lalu?"))
	if len(backend.asks) != 3 {
		t.Fatalf("ask calls = %d", len(backend.asks))
	}
	history := backend.asks[2].History
	if len(history) != 2 || history[0].Role != "user" || history[0].Text != "berapa pengeluaran hari ini?" || history[1].Role != "assistant" {
		t.Errorf("history sent = %+v", history)
	}
	if len(backend.asks[1].History) != 2 {
		t.Errorf("transaction ask should carry existing history: %+v", backend.asks[1].History)
	}
}

func TestAskErrorFallsBackToInterpret(t *testing.T) {
	app, backend, tg := newAskTestApp(t)
	backend.askStatus = http.StatusInternalServerError

	app.handleUpdate(context.Background(), textUpdate("bensin 50k kemarin"))
	if len(backend.interprets) != 1 {
		t.Fatalf("interpret calls = %q", backend.interprets)
	}
	if sent := tg.messages(); len(sent) != 1 || !strings.Contains(sent[0], "Draft #7") {
		t.Fatalf("messages = %q", sent)
	}
}

func TestAskCommandForcesQuestion(t *testing.T) {
	app, backend, tg := newAskTestApp(t)

	app.handleUpdate(context.Background(), textUpdate("/ask total pengeluaran"))
	if len(backend.asks) != 1 || !backend.asks[0].Force || backend.asks[0].Text != "total pengeluaran" {
		t.Fatalf("asks = %+v", backend.asks)
	}
	if len(backend.interprets) != 0 {
		t.Fatalf("/ask must not interpret: %q", backend.interprets)
	}
	if sent := tg.messages(); len(sent) != 1 || !strings.Contains(sent[0], "Rp125.000") {
		t.Fatalf("messages = %q", sent)
	}
}

func TestChatHistoryKeepsLastTurnsAndExpires(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	h := newChatHistory(func() time.Time { return now })
	for i := 0; i < 5; i++ {
		h.add(1, api.AskTurn{Role: "user", Text: strings.Repeat("q", 500)}, api.AskTurn{Role: "assistant", Text: "a"})
	}
	turns := h.get(1)
	if len(turns) != historyTurns || turns[0].Role != "user" || len([]rune(turns[0].Text)) != historyTurnRunes {
		t.Fatalf("turns = %d %+v", len(turns), turns[0])
	}
	if h.get(2) != nil {
		t.Error("unknown chat must have no history")
	}
	now = now.Add(historyTTL + time.Minute)
	if h.get(1) != nil {
		t.Error("history must expire after idle timeout")
	}
}
