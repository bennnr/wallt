package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

const testToken = "bot-service-secret"

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return NewClient(server.URL, testToken)
}

func assertHeaders(t *testing.T, request *http.Request, telegramID, chatID string) {
	t.Helper()
	if got := request.Header.Get("X-Bot-Token"); got != testToken {
		t.Errorf("X-Bot-Token = %q", got)
	}
	if got := request.Header.Get("X-Telegram-Id"); got != telegramID {
		t.Errorf("X-Telegram-Id = %q, want %q", got, telegramID)
	}
	if chatID != "" {
		if got := request.Header.Get("X-Telegram-Chat-Id"); got != chatID {
			t.Errorf("X-Telegram-Chat-Id = %q, want %q", got, chatID)
		}
	}
}

func writeJSON(t *testing.T, writer http.ResponseWriter, status int, value any) {
	t.Helper()
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		t.Errorf("encode response: %v", err)
	}
}

func TestLink(t *testing.T) {
	client := testClient(t, func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/api/bot/link" {
			t.Errorf("unexpected request %s %s", request.Method, request.URL.Path)
		}
		assertHeaders(t, request, "42", "99")
		var body struct {
			Code           string `json:"code"`
			TelegramUserID int64  `json:"telegram_user_id"`
			ChatID         int64  `json:"chat_id"`
			Username       string `json:"username"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body.Code != "ABC123" || body.TelegramUserID != 42 || body.ChatID != 99 || body.Username != "owner" {
			t.Errorf("link body = %+v", body)
		}
		writeJSON(t, writer, http.StatusOK, map[string]any{
			"linked": true,
			"user":   map[string]any{"id": 1, "name": "Owner", "email": "owner@example.test"},
		})
	})

	result, err := client.Link(context.Background(), 42, 99, "owner", "ABC123")
	if err != nil {
		t.Fatalf("Link() error = %v", err)
	}
	if !result.Linked || result.User == nil || result.User.Name != "Owner" {
		t.Fatalf("Link() = %+v", result)
	}
}

func TestInterpretTextAndImage(t *testing.T) {
	requests := 0
	client := testClient(t, func(writer http.ResponseWriter, request *http.Request) {
		requests++
		if request.Method != http.MethodPost || request.URL.Path != "/api/bot/interpret" {
			t.Errorf("unexpected request %s %s", request.Method, request.URL.Path)
		}
		assertHeaders(t, request, "42", "99")
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body["telegram_user_id"] != float64(42) || body["chat_id"] != float64(99) {
			t.Errorf("interpret ids = %+v", body)
		}
		if requests == 1 {
			if body["text"] != "makan 25rb" {
				t.Errorf("text = %v", body["text"])
			}
		} else {
			if body["image_base64"] != "aW1hZ2U=" || body["mime"] != "image/jpeg" ||
				body["caption"] != "struk" || body["ocr_text"] != "TOTAL 25000" {
				t.Errorf("image body = %+v", body)
			}
		}
		writeJSON(t, writer, http.StatusOK, map[string]any{
			"draft": map[string]any{
				"id":     7,
				"status": "pending",
				"rows": []any{
					map[string]any{
						"id": 11, "date": "2026-11-02", "description": "makan", "amount": 25000,
						"direction": "out", "category": map[string]any{"id": 3, "name": "Food"}, "selected": true,
					},
				},
			},
			"reply": "draft dibuat",
		})
	})

	textResult, err := client.InterpretText(context.Background(), 42, 99, "makan 25rb")
	if err != nil {
		t.Fatalf("InterpretText() error = %v", err)
	}
	if textResult.Draft.ID != 7 || len(textResult.Draft.Rows) != 1 || textResult.Draft.Rows[0].Amount != 25000 {
		t.Fatalf("InterpretText() = %+v", textResult)
	}

	imageResult, err := client.InterpretImage(context.Background(), 42, 99, "aW1hZ2U=", "image/jpeg", "struk", "TOTAL 25000")
	if err != nil {
		t.Fatalf("InterpretImage() error = %v", err)
	}
	if imageResult.Reply != "draft dibuat" {
		t.Fatalf("InterpretImage() = %+v", imageResult)
	}
}

func TestApproveAndSetRow(t *testing.T) {
	requests := 0
	client := testClient(t, func(writer http.ResponseWriter, request *http.Request) {
		requests++
		assertHeaders(t, request, "42", "99")
		switch requests {
		case 1:
			if request.Method != http.MethodPost || request.URL.Path != "/api/bot/drafts/7/approve" {
				t.Errorf("unexpected approve request %s %s", request.Method, request.URL.Path)
			}
			var body struct {
				AccountID *int64 `json:"account_id"`
			}
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Errorf("decode approve body: %v", err)
			}
			if body.AccountID == nil || *body.AccountID != 2 {
				t.Errorf("account_id = %v", body.AccountID)
			}
			writeJSON(t, writer, http.StatusOK, map[string]any{
				"draft": map[string]any{"id": 7, "status": "approved"},
				"transactions": []any{
					map[string]any{"id": 1, "amount": 25000},
					map[string]any{"id": 2, "amount": 5000},
				},
			})
		case 2:
			if request.Method != http.MethodPatch || request.URL.Path != "/api/bot/drafts/7/rows/11" {
				t.Errorf("unexpected row request %s %s", request.Method, request.URL.Path)
			}
			var body map[string]any
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Errorf("decode row body: %v", err)
			}
			if body["category_id"] != float64(3) {
				t.Errorf("category_id = %v", body["category_id"])
			}
			writeJSON(t, writer, http.StatusOK, map[string]any{
				"row": map[string]any{
					"id": 11, "date": "2026-11-02", "amount": 25000, "direction": "out",
					"category_id": 3, "category": map[string]any{"id": 3, "name": "Food", "kind": "expense"},
				},
			})
		default:
			t.Errorf("unexpected request %d", requests)
		}
	})

	accountID := int64(2)
	approved, err := client.Approve(context.Background(), 42, 99, 7, &accountID)
	if err != nil {
		t.Fatalf("Approve() error = %v", err)
	}
	if len(approved.Transactions) != 2 {
		t.Fatalf("Approve() = %+v", approved)
	}

	categoryID := int64(3)
	row, err := client.SetRow(context.Background(), 42, 99, 7, 11, RowPatch{CategoryID: &categoryID})
	if err != nil {
		t.Fatalf("SetRow() error = %v", err)
	}
	if row.ID != 11 || row.Category == nil || row.Category.Name != "Food" {
		t.Fatalf("SetRow() = %+v", row)
	}
}

func TestNotLinkedError(t *testing.T) {
	client := testClient(t, func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(t, writer, http.StatusForbidden, map[string]any{
			"error": map[string]any{"code": "not_linked", "message": "telegram chat is not linked"},
		})
	})
	_, err := client.Drafts(context.Background(), 42, 99)
	if err == nil {
		t.Fatal("Drafts() expected error")
	}
	if !IsNotLinked(err) {
		t.Fatalf("IsNotLinked(%v) = false", err)
	}
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusForbidden || apiErr.Message != "telegram chat is not linked" {
		t.Fatalf("error = %#v", err)
	}
}

func TestAccountsCategoriesLinkStatusAndReject(t *testing.T) {
	client := testClient(t, func(writer http.ResponseWriter, request *http.Request) {
		assertHeaders(t, request, "42", "99")
		switch request.URL.Path {
		case "/api/bot/accounts":
			writeJSON(t, writer, http.StatusOK, []any{
				map[string]any{"id": 1, "name": "Utama", "type": "bank", "balance": 1000},
			})
		case "/api/bot/categories":
			if request.URL.Query().Get("kind") != "income" {
				t.Errorf("kind = %q", request.URL.Query().Get("kind"))
			}
			writeJSON(t, writer, http.StatusOK, []any{
				map[string]any{"id": 9, "name": "Gaji", "kind": "income"},
			})
		case "/api/bot/link-status":
			if request.URL.Query().Get("telegram_user_id") != "42" {
				t.Errorf("telegram_user_id = %q", request.URL.Query().Get("telegram_user_id"))
			}
			writeJSON(t, writer, http.StatusOK, map[string]any{"linked": false})
		case "/api/bot/drafts/7/reject":
			if request.Method != http.MethodPost {
				t.Errorf("reject method = %s", request.Method)
			}
			writeJSON(t, writer, http.StatusOK, map[string]any{
				"draft": map[string]any{"id": 7, "status": "rejected"},
			})
		case "/api/bot/drafts":
			if request.URL.Query().Get("status") != "pending" {
				t.Errorf("draft status = %q", request.URL.Query().Get("status"))
			}
			writeJSON(t, writer, http.StatusOK, []any{
				map[string]any{"id": 7, "status": "pending", "rows": []any{}},
			})
		default:
			t.Errorf("unexpected path %s", request.URL.Path)
		}
	})

	accounts, err := client.Accounts(context.Background(), 42, 99)
	if err != nil || len(accounts) != 1 || accounts[0].Name != "Utama" {
		t.Fatalf("Accounts() = %+v, %v", accounts, err)
	}
	categories, err := client.Categories(context.Background(), 42, 99, "income")
	if err != nil || len(categories) != 1 || categories[0].Kind != "income" {
		t.Fatalf("Categories() = %+v, %v", categories, err)
	}
	status, err := client.LinkStatus(context.Background(), 42, 99)
	if err != nil || status.Linked {
		t.Fatalf("LinkStatus() = %+v, %v", status, err)
	}
	drafts, err := client.Drafts(context.Background(), 42, 99)
	if err != nil || len(drafts) != 1 || drafts[0].ID != 7 {
		t.Fatalf("Drafts() = %+v, %v", drafts, err)
	}
	rejected, err := client.Reject(context.Background(), 42, 99, 7)
	if err != nil || rejected.Status != "rejected" {
		t.Fatalf("Reject() = %+v, %v", rejected, err)
	}
}

func TestSummaryShapesAndToday(t *testing.T) {
	client := testClient(t, func(writer http.ResponseWriter, request *http.Request) {
		assertHeaders(t, request, "42", "99")
		switch request.URL.Path {
		case "/api/bot/summary":
			if request.URL.Query().Get("month") != "2026-11" {
				t.Errorf("month = %q", request.URL.Query().Get("month"))
			}
			writeJSON(t, writer, http.StatusOK, map[string]any{
				"month":   "2026-11",
				"summary": map[string]any{"income": 100, "expense": 25, "safe_to_spend": 75},
				"categories": []any{
					map[string]any{"category_id": 3, "name": "Food", "spent": 25},
				},
				"recent": []any{
					map[string]any{"id": 1, "date": "2026-11-02", "amount": 25, "note": "makan"},
				},
			})
		case "/api/bot/today":
			writeJSON(t, writer, http.StatusOK, map[string]any{
				"date":    "2026-11-02",
				"summary": map[string]any{"income": 0, "expense": 25},
				"transactions": []any{
					map[string]any{"id": 1, "amount": 25},
				},
				"day_note": "catatan hari ini",
			})
		default:
			t.Errorf("unexpected path %s", request.URL.Path)
		}
	})

	summary, err := client.Summary(context.Background(), 42, 99, "2026-11")
	if err != nil {
		t.Fatalf("Summary() error = %v", err)
	}
	if summary.Summary.Income != 100 || len(summary.Categories) != 1 || len(summary.Recent) != 1 {
		t.Fatalf("Summary() = %+v", summary)
	}

	today, err := client.Today(context.Background(), 42, 99)
	if err != nil {
		t.Fatalf("Today() error = %v", err)
	}
	if today.DayNote.Note != "catatan hari ini" || len(today.Transactions) != 1 {
		t.Fatalf("Today() = %+v", today)
	}
}

func TestSummaryFlatShape(t *testing.T) {
	client := testClient(t, func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(t, writer, http.StatusOK, map[string]any{
			"income": 10, "expense": 5, "safe_to_spend": 5,
		})
	})
	summary, err := client.Summary(context.Background(), 42, 99, "2026-11")
	if err != nil {
		t.Fatalf("Summary() error = %v", err)
	}
	if summary.Summary.Income != 10 || summary.Summary.Expense != 5 {
		t.Fatalf("Summary() = %+v", summary)
	}
}

func TestAsk(t *testing.T) {
	client := testClient(t, func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/api/bot/ask" {
			t.Errorf("unexpected request %s %s", request.Method, request.URL.Path)
		}
		assertHeaders(t, request, "42", "99")
		var body struct {
			Text    string    `json:"text"`
			History []AskTurn `json:"history"`
			Force   bool      `json:"force"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body.Text != "berapa pengeluaran hari ini?" || len(body.History) != 1 || body.History[0].Role != "user" || body.Force {
			t.Errorf("body = %+v", body)
		}
		writeJSON(t, writer, http.StatusOK, map[string]any{"kind": "answer", "answer": "Rp125.000", "used_llm": true})
	})
	result, err := client.Ask(context.Background(), 42, 99, "berapa pengeluaran hari ini?", []AskTurn{{Role: "user", Text: "halo"}}, false)
	if err != nil {
		t.Fatalf("Ask() error = %v", err)
	}
	if !result.IsAnswer() || result.Answer != "Rp125.000" || !result.UsedLLM {
		t.Fatalf("Ask() = %+v", result)
	}
	if (&AskResult{Kind: "not_question"}).IsAnswer() {
		t.Error("not_question must not be an answer")
	}
}
