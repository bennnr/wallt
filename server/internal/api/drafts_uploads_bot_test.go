package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"testing"
)

func TestDraftApproveCreatesTransactionsAndRollbackDeletes(t *testing.T) {
	env := newTestEnv(t)
	bank := env.createAccount(t, "Utama", "bank", 0)
	env.createCategory(t, "Food", "expense", "Living")

	status, body := env.request(t, http.MethodPost, "/api/drafts", map[string]any{
		"text": "makan gorengan 20K\nkopi 15rb",
	})
	expectStatus(t, status, http.StatusCreated, body)
	draft := object(t, decodeMap(t, body), "draft")
	draftID := number(t, draft, "id")
	if draft["status"] != "pending" {
		t.Errorf("new draft status = %v", draft["status"])
	}
	rows := draft["rows"].([]any)
	if len(rows) != 2 {
		t.Fatalf("draft rows = %v", rows)
	}
	firstRow := rows[0].(map[string]any)
	secondRow := rows[1].(map[string]any)
	if int64(firstRow["amount"].(float64)) != 20000 || int64(secondRow["amount"].(float64)) != 15000 {
		t.Errorf("draft amounts = %v / %v", firstRow["amount"], secondRow["amount"])
	}
	if firstRow["direction"] != "out" || firstRow["category"] == nil {
		t.Errorf("draft row = %v", firstRow)
	}

	var txCount int
	if err := env.db.QueryRow("SELECT COUNT(*) FROM transactions").Scan(&txCount); err != nil {
		t.Fatal(err)
	}
	if txCount != 0 {
		t.Fatal("draft creation must not auto-approve")
	}

	status, body = env.request(t, http.MethodPost, "/api/drafts/"+itoa(draftID)+"/approve", map[string]any{
		"account_id": bank,
	})
	expectStatus(t, status, http.StatusOK, body)
	approved := decodeMap(t, body)
	approvedDraft := object(t, approved, "draft")
	if approvedDraft["status"] != "approved" || approvedDraft["batch_id"] == nil {
		t.Errorf("approved draft = %v", approvedDraft)
	}
	transactions := approved["transactions"].([]any)
	if len(transactions) != 2 {
		t.Fatalf("approved transactions = %v", transactions)
	}
	var total int64
	for _, item := range transactions {
		tx := item.(map[string]any)
		total += int64(tx["amount"].(float64))
		if tx["type"] != "expense" || tx["account_id"].(float64) != float64(bank) {
			t.Errorf("unexpected approved transaction: %v", tx)
		}
	}
	if total != 35000 {
		t.Errorf("approved total = %d, want 35000", total)
	}

	firstTxID := number(t, transactions[0].(map[string]any), "id")
	status, body = env.request(t, http.MethodDelete, "/api/transactions/"+itoa(firstTxID), nil)
	expectStatus(t, status, http.StatusOK, body)
	if err := env.db.QueryRow("SELECT COUNT(*) FROM transactions").Scan(&txCount); err != nil {
		t.Fatal(err)
	}
	if txCount != 1 {
		t.Fatalf("deleting one approved row left %d transactions, want 1", txCount)
	}

	status, body = env.request(t, http.MethodPost, "/api/drafts/"+itoa(draftID)+"/approve", map[string]any{"account_id": bank})
	expectStatus(t, status, http.StatusConflict, body)

	status, body = env.request(t, http.MethodPost, "/api/drafts/"+itoa(draftID)+"/rollback", nil)
	expectStatus(t, status, http.StatusOK, body)
	rolled := object(t, decodeMap(t, body), "draft")
	if rolled["status"] != "rolled_back" {
		t.Errorf("rolled back draft = %v", rolled)
	}
	if err := env.db.QueryRow("SELECT COUNT(*) FROM transactions").Scan(&txCount); err != nil {
		t.Fatal(err)
	}
	if txCount != 0 {
		t.Fatalf("rollback left %d transactions", txCount)
	}
	status, body = env.request(t, http.MethodPost, "/api/drafts/"+itoa(draftID)+"/rollback", nil)
	expectStatus(t, status, http.StatusConflict, body)

	status, body = env.request(t, http.MethodPost, "/api/drafts", map[string]any{"text": "parkir 5rb"})
	expectStatus(t, status, http.StatusCreated, body)
	secondDraft := number(t, object(t, decodeMap(t, body), "draft"), "id")
	status, body = env.request(t, http.MethodPost, "/api/drafts/"+itoa(secondDraft)+"/reject", nil)
	expectStatus(t, status, http.StatusOK, body)
	if object(t, decodeMap(t, body), "draft")["status"] != "rejected" {
		t.Errorf("reject failed: %s", body)
	}
	status, body = env.request(t, http.MethodPost, "/api/drafts/"+itoa(secondDraft)+"/approve", map[string]any{"account_id": bank})
	expectStatus(t, status, http.StatusConflict, body)
}

func TestDraftPatchRowsAndSelectedApproval(t *testing.T) {
	env := newTestEnv(t)
	bank := env.createAccount(t, "Utama", "bank", 0)
	food := env.createCategory(t, "Food", "expense", "Living")
	transport := env.createCategory(t, "Transport", "expense", "Living")

	status, body := env.request(t, http.MethodPost, "/api/drafts", map[string]any{
		"text": "makan 20k\nparkir 5k",
	})
	expectStatus(t, status, http.StatusCreated, body)
	draft := object(t, decodeMap(t, body), "draft")
	draftID := number(t, draft, "id")
	rows := draft["rows"].([]any)
	firstID := int64(rows[0].(map[string]any)["id"].(float64))
	secondID := int64(rows[1].(map[string]any)["id"].(float64))

	status, body = env.request(t, http.MethodPatch, "/api/drafts/"+itoa(draftID), map[string]any{
		"rows": []map[string]any{
			{"id": firstID, "amount": 30000, "category_id": food, "description": "makan besar"},
			{"id": secondID, "selected": false, "category_id": transport},
		},
	})
	expectStatus(t, status, http.StatusOK, body)
	patched := object(t, decodeMap(t, body), "draft")
	if int64(patched["rows"].([]any)[0].(map[string]any)["amount"].(float64)) != 30000 {
		t.Errorf("patch did not change amount: %s", body)
	}

	status, body = env.request(t, http.MethodPost, "/api/drafts/"+itoa(draftID)+"/approve", map[string]any{
		"account_id": bank,
	})
	expectStatus(t, status, http.StatusOK, body)
	transactions := decodeMap(t, body)["transactions"].([]any)
	if len(transactions) != 1 || int64(transactions[0].(map[string]any)["amount"].(float64)) != 30000 {
		t.Fatalf("selected approval = %v", transactions)
	}
}

func TestAttachmentUploadServingAndRejection(t *testing.T) {
	env := newTestEnv(t)

	status, body := env.upload(t, "/api/attachments", "notes.txt", []byte("hello"))
	expectStatus(t, status, http.StatusUnprocessableEntity, body)
	if decodeMap(t, body)["error"].(map[string]any)["code"] != "unsupported_file_type" {
		t.Errorf("unexpected rejection: %s", body)
	}

	status, body = env.upload(t, "/api/attachments", "receipt.png", pngBytes)
	expectStatus(t, status, http.StatusCreated, body)
	attachment := decodeMap(t, body)
	attachmentID := number(t, attachment, "id")
	urlPath, _ := attachment["url"].(string)
	if attachment["mime"] != "image/png" || attachment["original_name"] != "receipt.png" || len(urlPath) == 0 {
		t.Fatalf("attachment = %v", attachment)
	}

	status, body = env.request(t, http.MethodGet, urlPath, nil)
	expectStatus(t, status, http.StatusOK, body)
	if !bytes.Equal(body, pngBytes) {
		t.Errorf("served bytes differ: %d vs %d", len(body), len(pngBytes))
	}

	saved := env.cookie
	env.cookie = nil
	status, body = env.request(t, http.MethodGet, urlPath, nil)
	expectStatus(t, status, http.StatusUnauthorized, body)
	env.cookie = saved

	status, body = env.request(t, http.MethodDelete, "/api/attachments/"+itoa(attachmentID), nil)
	expectStatus(t, status, http.StatusOK, body)
	status, body = env.request(t, http.MethodGet, urlPath, nil)
	expectStatus(t, status, http.StatusNotFound, body)
}

func TestDraftMultipartUploadWithCaptionFallback(t *testing.T) {
	env := newTestEnv(t)
	env.createAccount(t, "Utama", "bank", 0)
	env.createCategory(t, "Food", "expense", "Living")

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", "nota.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(pngBytes); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("caption", "makan gorengan 20K"); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, env.srv.URL+"/api/drafts", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.AddCookie(env.cookie)
	resp, err := env.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var decoded map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d: %v", resp.StatusCode, decoded)
	}
	draft := object(t, decoded, "draft")
	if draft["attachment"] == nil {
		t.Error("draft attachment missing")
	}
	if len(draft["rows"].([]any)) != 1 {
		t.Errorf("draft rows = %v", draft["rows"])
	}
}

func TestBotLinkInterpretPatchAndAuth(t *testing.T) {
	env := newTestEnv(t)
	bank := env.createAccount(t, "Utama", "bank", 0)
	env.createCategory(t, "Food", "expense", "Living")

	status, body := env.request(t, http.MethodPost, "/api/telegram/link-code", nil)
	expectStatus(t, status, http.StatusCreated, body)
	codeMap := decodeMap(t, body)
	code, _ := codeMap["code"].(string)
	if len(code) != 8 || codeMap["deep_link"] == nil {
		t.Fatalf("link code = %v", codeMap)
	}

	status, body = env.requestWithHeaders(t, http.MethodPost, "/api/bot/link", map[string]any{
		"code": code, "telegram_user_id": 12345, "chat_id": 999, "username": "tester",
	}, env.botHeaders(""))
	expectStatus(t, status, http.StatusOK, body)
	if decodeMap(t, body)["linked"] != true {
		t.Errorf("bot link = %s", body)
	}

	status, body = env.requestWithHeaders(t, http.MethodGet, "/api/bot/link-status?telegram_user_id=12345", nil, env.botHeaders(""))
	expectStatus(t, status, http.StatusOK, body)
	if decodeMap(t, body)["linked"] != true {
		t.Errorf("link status = %s", body)
	}

	status, body = env.requestWithHeaders(t, http.MethodPost, "/api/bot/interpret", map[string]any{
		"telegram_user_id": 12345, "text": "kopi 15rb",
	}, env.botHeaders("12345"))
	expectStatus(t, status, http.StatusOK, body)
	interpreted := decodeMap(t, body)
	draft := object(t, interpreted, "draft")
	draftID := number(t, draft, "id")
	if draft["status"] != "pending" || len(draft["rows"].([]any)) != 1 {
		t.Errorf("interpreted draft = %v", draft)
	}
	if reply, _ := interpreted["reply"].(string); reply == "" {
		t.Error("bot reply is empty")
	}

	status, body = env.requestWithHeaders(t, http.MethodGet, "/api/bot/drafts", nil, env.botHeaders("12345"))
	expectStatus(t, status, http.StatusOK, body)
	if len(decodeArray(t, body)) != 1 {
		t.Errorf("bot drafts = %s", body)
	}

	rowID := int64(draft["rows"].([]any)[0].(map[string]any)["id"].(float64))
	status, body = env.requestWithHeaders(t, http.MethodPatch, "/api/bot/drafts/"+itoa(draftID)+"/rows/"+itoa(rowID), map[string]any{
		"amount": 25000, "selected": true,
	}, env.botHeaders("12345"))
	expectStatus(t, status, http.StatusOK, body)
	if int64(object(t, decodeMap(t, body), "row")["amount"].(float64)) != 25000 {
		t.Errorf("bot row patch = %s", body)
	}

	status, body = env.requestWithHeaders(t, http.MethodPost, "/api/bot/drafts/"+itoa(draftID)+"/approve", map[string]any{
		"account_id": bank,
	}, env.botHeaders("12345"))
	expectStatus(t, status, http.StatusOK, body)
	if len(decodeMap(t, body)["transactions"].([]any)) != 1 {
		t.Errorf("bot approve = %s", body)
	}

	status, body = env.requestWithHeaders(t, http.MethodPost, "/api/bot/interpret", nil, env.botHeaders("99999"))
	expectStatus(t, status, http.StatusForbidden, body)
	if decodeMap(t, body)["error"].(map[string]any)["code"] != "not_linked" {
		t.Errorf("expected not_linked: %s", body)
	}

	status, body = env.requestWithHeaders(t, http.MethodGet, "/api/bot/accounts", nil, map[string]string{"X-Bot-Token": "wrong", "X-Telegram-Id": "12345"})
	expectStatus(t, status, http.StatusUnauthorized, body)

	status, body = env.requestWithHeaders(t, http.MethodGet, "/api/bot/today", nil, env.botHeaders("12345"))
	expectStatus(t, status, http.StatusOK, body)
	status, body = env.requestWithHeaders(t, http.MethodGet, "/api/bot/summary?month=2026-11", nil, env.botHeaders("12345"))
	expectStatus(t, status, http.StatusOK, body)
	status, body = env.requestWithHeaders(t, http.MethodGet, "/api/bot/accounts", nil, env.botHeaders("12345"))
	expectStatus(t, status, http.StatusOK, body)
	status, body = env.requestWithHeaders(t, http.MethodGet, "/api/bot/categories?kind=expense", nil, env.botHeaders("12345"))
	expectStatus(t, status, http.StatusOK, body)
}

func TestBotInterpretImageWithOCRText(t *testing.T) {
	env := newTestEnv(t)
	env.createAccount(t, "Utama", "bank", 0)
	env.createCategory(t, "Food", "expense", "Living")

	status, body := env.request(t, http.MethodPost, "/api/telegram/link-code", nil)
	expectStatus(t, status, http.StatusCreated, body)
	code := decodeMap(t, body)["code"].(string)
	status, body = env.requestWithHeaders(t, http.MethodPost, "/api/bot/link", map[string]any{
		"code": code, "telegram_user_id": 777, "chat_id": 888,
	}, env.botHeaders(""))
	expectStatus(t, status, http.StatusOK, body)

	status, body = env.requestWithHeaders(t, http.MethodPost, "/api/bot/interpret", map[string]any{
		"telegram_user_id": 777,
		"image_base64":     base64.StdEncoding.EncodeToString(pngBytes),
		"mime":             "image/png",
		"ocr_text":         "makan gorengan 20K",
	}, env.botHeaders("777"))
	expectStatus(t, status, http.StatusOK, body)
	draft := object(t, decodeMap(t, body), "draft")
	if draft["attachment"] == nil || draft["source"] != "bot:image" {
		t.Errorf("image draft = %v", draft)
	}
	if len(draft["rows"].([]any)) != 1 {
		t.Errorf("image draft rows = %v", draft["rows"])
	}

	status, body = env.requestWithHeaders(t, http.MethodPost, "/api/bot/interpret", map[string]any{
		"telegram_user_id": 777,
		"image_base64":     base64.StdEncoding.EncodeToString(pngBytes),
	}, env.botHeaders("777"))
	expectStatus(t, status, http.StatusUnprocessableEntity, body)
	if decodeMap(t, body)["error"].(map[string]any)["code"] != "image_unreadable" {
		t.Errorf("expected image_unreadable: %s", body)
	}
}
