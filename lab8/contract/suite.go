package contract

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"testing"
	"time"
)

type Provider struct {
	BaseURL   string
	ShopID    string
	SecretKey string
}

type credentials int

const (
	validCredentials credentials = iota
	wrongCredentials
	noCredentials
)

const unknownPaymentID = "2f000000-000f-5000-9000-000000000000"

type response struct {
	Status      int
	ContentType string
	Body        map[string]any
}

func (p Provider) do(t *testing.T, method, path, key string, body any, creds credentials) response {
	t.Helper()
	var payload io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		payload = bytes.NewReader(data)
	}
	rq, err := http.NewRequest(method, p.BaseURL+path, payload)
	if err != nil {
		t.Fatal(err)
	}
	switch creds {
	case validCredentials:
		rq.SetBasicAuth(p.ShopID, p.SecretKey)
	case wrongCredentials:
		rq.SetBasicAuth(p.ShopID, "wrong_"+p.SecretKey)
	case noCredentials:
	}
	if body != nil {
		rq.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		rq.Header.Set("Idempotence-Key", key)
	}
	client := http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(rq)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	var decoded map[string]any
	raw, _ := io.ReadAll(resp.Body)
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("%s %s: HTTP %d, body is not JSON: %s", method, path, resp.StatusCode, raw)
	}
	t.Logf("%s %s -> %d", method, path, resp.StatusCode)
	return response{Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), Body: decoded}
}

func NewKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func PaymentBody(value string) map[string]any {
	return map[string]any{
		"amount":       map[string]any{"value": value, "currency": "RUB"},
		"capture":      true,
		"confirmation": map[string]any{"type": "redirect", "return_url": "https://vitaline.example/payments"},
		"description":  "Контрактный тест VitaLine",
		"metadata":     map[string]any{"suite": "lab8-contract"},
	}
}

func Run(t *testing.T, p Provider) {
	var created map[string]any
	key := NewKey()

	t.Run("create payment returns pending payment with redirect", func(t *testing.T) {
		r := p.do(t, http.MethodPost, "/payments", key, PaymentBody("1500.00"), validCredentials)
		expectStatus(t, r, http.StatusOK)
		created = r.Body
		checkPayment(t, created, "pending")
		if paid, _ := created["paid"].(bool); paid {
			t.Error("pending payment must not be paid")
		}
		confirmation, _ := created["confirmation"].(map[string]any)
		if confirmation["type"] != "redirect" || !absoluteURL(confirmation["confirmation_url"]) {
			t.Errorf("confirmation: %v", confirmation)
		}
		amount, _ := created["amount"].(map[string]any)
		if amount["value"] != "1500.00" || amount["currency"] != "RUB" {
			t.Errorf("amount: %v", amount)
		}
		metadata, _ := created["metadata"].(map[string]any)
		if metadata["suite"] != "lab8-contract" {
			t.Errorf("metadata is not echoed: %v", created["metadata"])
		}
	})
	if created == nil {
		t.Fatal("payment was not created, the rest of the suite depends on it")
	}
	id, _ := created["id"].(string)

	t.Run("repeated request with the same idempotence key returns the same payment", func(t *testing.T) {
		r := p.do(t, http.MethodPost, "/payments", key, PaymentBody("1500.00"), validCredentials)
		expectStatus(t, r, http.StatusOK)
		if r.Body["id"] != id {
			t.Errorf("id %v, want %s", r.Body["id"], id)
		}
	})

	t.Run("get payment by id", func(t *testing.T) {
		r := p.do(t, http.MethodGet, "/payments/"+url.PathEscape(id), "", nil, validCredentials)
		expectStatus(t, r, http.StatusOK)
		checkPayment(t, r.Body, "pending")
		if r.Body["id"] != id {
			t.Errorf("id %v, want %s", r.Body["id"], id)
		}
	})

	t.Run("missing idempotence key is invalid_request", func(t *testing.T) {
		r := p.do(t, http.MethodPost, "/payments", "", PaymentBody("1500.00"), validCredentials)
		expectError(t, r, http.StatusBadRequest, "invalid_request")
	})

	t.Run("invalid amount is invalid_request", func(t *testing.T) {
		r := p.do(t, http.MethodPost, "/payments", NewKey(), PaymentBody("-1"), validCredentials)
		expectError(t, r, http.StatusBadRequest, "invalid_request")
	})

	t.Run("wrong secret key for an existing payment is invalid_credentials", func(t *testing.T) {
		r := p.do(t, http.MethodGet, "/payments/"+url.PathEscape(id), "", nil, wrongCredentials)
		expectError(t, r, http.StatusUnauthorized, "invalid_credentials")
	})

	t.Run("unknown payment is not_found", func(t *testing.T) {
		r := p.do(t, http.MethodGet, "/payments/"+unknownPaymentID, "", nil, validCredentials)
		expectError(t, r, http.StatusNotFound, "not_found")
	})

	runPublic(t, p)
}

func RunPublic(t *testing.T, p Provider) {
	if p.ShopID == "" {
		p.ShopID = "000000"
	}
	if p.SecretKey == "" {
		p.SecretKey = "test_invalid"
	}
	runPublic(t, p)
}

func runPublic(t *testing.T, p Provider) {
	t.Run("request without authorization is invalid_credentials", func(t *testing.T) {
		r := p.do(t, http.MethodGet, "/payments/"+unknownPaymentID, "", nil, noCredentials)
		expectError(t, r, http.StatusUnauthorized, "invalid_credentials")
	})

	t.Run("create payment with wrong credentials is invalid_credentials", func(t *testing.T) {
		r := p.do(t, http.MethodPost, "/payments", NewKey(), PaymentBody("1500.00"), wrongCredentials)
		expectError(t, r, http.StatusUnauthorized, "invalid_credentials")
	})

	t.Run("get payment with wrong credentials is invalid_credentials", func(t *testing.T) {
		r := p.do(t, http.MethodGet, "/payments/"+unknownPaymentID, "", nil, wrongCredentials)
		expectError(t, r, http.StatusUnauthorized, "invalid_credentials")
	})
}

func checkPayment(t *testing.T, body map[string]any, status string) {
	t.Helper()
	if id, _ := body["id"].(string); id == "" {
		t.Errorf("payment without id: %v", body)
	}
	if body["status"] != status {
		t.Errorf("status %v, want %s", body["status"], status)
	}
	created, _ := body["created_at"].(string)
	if _, err := time.Parse(time.RFC3339, created); err != nil {
		t.Errorf("created_at %q is not RFC 3339: %v", created, err)
	}
	if test, _ := body["test"].(bool); !test {
		t.Error("payments of a test shop must have test=true")
	}
	if _, ok := body["recipient"].(map[string]any); !ok {
		t.Errorf("recipient is missing: %v", body)
	}
}

func expectStatus(t *testing.T, r response, status int) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("HTTP %d, want %d: %v", r.Status, status, r.Body)
	}
}

func expectError(t *testing.T, r response, status int, code string) {
	t.Helper()
	expectStatus(t, r, status)
	if media, _, err := mime.ParseMediaType(r.ContentType); err != nil || media != "application/json" {
		t.Errorf("Content-Type %q, want application/json", r.ContentType)
	}
	if r.Body["type"] != "error" {
		t.Errorf("type %v, want error", r.Body["type"])
	}
	if got, _ := r.Body["code"].(string); got == "" || (code != "" && got != code) {
		t.Errorf("code %q, want %q", got, code)
	}
	if id, _ := r.Body["id"].(string); id == "" {
		t.Error("error without id")
	}
}

func absoluteURL(value any) bool {
	s, _ := value.(string)
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}
