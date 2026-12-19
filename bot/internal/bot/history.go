package bot

import (
	"sync"
	"time"

	"wallt/bot/internal/api"
)

const (
	historyTurns     = 6
	historyTTL       = 30 * time.Minute
	historyTurnRunes = 400
)

type chatHistory struct {
	mu    sync.Mutex
	now   func() time.Time
	chats map[int64]*chatLog
}

type chatLog struct {
	turns   []api.AskTurn
	updated time.Time
}

func newChatHistory(now func() time.Time) *chatHistory {
	return &chatHistory{now: now, chats: make(map[int64]*chatLog)}
}

func (h *chatHistory) get(chatID int64) []api.AskTurn {
	h.mu.Lock()
	defer h.mu.Unlock()
	log, ok := h.chats[chatID]
	if !ok {
		return nil
	}
	if h.now().Sub(log.updated) > historyTTL {
		delete(h.chats, chatID)
		return nil
	}
	return append([]api.AskTurn(nil), log.turns...)
}

func (h *chatHistory) add(chatID int64, turns ...api.AskTurn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	for id, log := range h.chats {
		if now.Sub(log.updated) > historyTTL {
			delete(h.chats, id)
		}
	}
	log := h.chats[chatID]
	if log == nil {
		log = &chatLog{}
		h.chats[chatID] = log
	}
	for _, turn := range turns {
		turn.Text = truncateRunes(turn.Text, historyTurnRunes)
		log.turns = append(log.turns, turn)
	}
	if len(log.turns) > historyTurns {
		log.turns = append([]api.AskTurn(nil), log.turns[len(log.turns)-historyTurns:]...)
	}
	log.updated = now
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
