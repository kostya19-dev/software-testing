package mock

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"lab8/contract"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	mock := New(Config{ShopID: "100500", SecretKey: "secret"})
	server := httptest.NewServer(mock)
	t.Cleanup(server.Close)
	mock.cfg.PublicURL = server.URL
	return mock, server
}

func TestMockFollowsContract(t *testing.T) {
	_, server := newTestServer(t)
	contract.Run(t, contract.Provider{BaseURL: server.URL + "/v3", ShopID: "100500", SecretKey: "secret"})
}

func TestMockFollowsPublicContract(t *testing.T) {
	_, server := newTestServer(t)
	contract.RunPublic(t, contract.Provider{BaseURL: server.URL + "/v3"})
}

func createPayment(t *testing.T, base, key, value string) map[string]any {
	t.Helper()
	body, _ := json.Marshal(contract.PaymentBody(value))
	rq, _ := http.NewRequest(http.MethodPost, base+"/v3/payments", strings.NewReader(string(body)))
	rq.SetBasicAuth("100500", "secret")
	rq.Header.Set("Idempotence-Key", key)
	resp, err := http.DefaultClient.Do(rq)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var p map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&p)
	p["http_status"] = float64(resp.StatusCode)
	return p
}

func TestSameKeyDifferentBodyIsRejected(t *testing.T) {
	_, server := newTestServer(t)
	createPayment(t, server.URL, "k1", "100.00")

	p := createPayment(t, server.URL, "k1", "200.00")
	if p["http_status"] != float64(400) || p["code"] != "invalid_request" {
		t.Fatalf("got %v", p)
	}
}

func TestCheckoutPaysAndRedirects(t *testing.T) {
	mock, server := newTestServer(t)
	p := createPayment(t, server.URL, contract.NewKey(), "1500.00")
	checkout := p["confirmation"].(map[string]any)["confirmation_url"].(string)

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.PostForm(checkout, url.Values{"action": {"pay"}, "card": {"5555 5555 5555 4477"}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "https://vitaline.example/payments" {
		t.Fatalf("checkout answered %d to %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	stored := mock.payments[p["id"].(string)]
	if stored.Status != StatusSucceeded || !stored.Paid || stored.Confirmation != nil || stored.PaymentMethod.Card.Last4 != "4477" {
		t.Fatalf("payment after checkout: %+v", stored)
	}
}

func TestCheckoutDeclineCard(t *testing.T) {
	mock, server := newTestServer(t)
	p := createPayment(t, server.URL, contract.NewKey(), "1500.00")
	view, done := mock.applyCheckout(mock.payments[p["id"].(string)], "pay", testCardInsufficient)
	if !done || mock.payments[view.ID].CancellationDetails.Reason != "insufficient_funds" {
		t.Fatalf("decline: %+v", mock.payments[view.ID])
	}
}

func TestInvalidCardKeepsPaymentPending(t *testing.T) {
	mock, server := newTestServer(t)
	p := createPayment(t, server.URL, contract.NewKey(), "1500.00")
	view, done := mock.applyCheckout(mock.payments[p["id"].(string)], "pay", "1234 5678 9012 3456")
	if done || view.Error == "" || mock.payments[view.ID].Status != StatusPending {
		t.Fatalf("invalid card must be rejected inline: %+v", view)
	}
}

func TestFaultsAreAppliedInOrder(t *testing.T) {
	mock, server := newTestServer(t)
	mock.faults = []Fault{{Status: 500, Count: 2}}

	for i, want := range []float64{500, 500, 200} {
		if got := createPayment(t, server.URL, contract.NewKey(), "1.00")["http_status"]; got != want {
			t.Fatalf("request %d: %v, want %v", i, got, want)
		}
	}
}

func TestDelayOnlyFaultSlowsDownButAnswersNormally(t *testing.T) {
	mock, server := newTestServer(t)
	mock.faults = []Fault{{DelayMs: 150, Count: 1}}

	start := time.Now()
	p := createPayment(t, server.URL, contract.NewKey(), "1.00")
	if elapsed := time.Since(start); elapsed < 150*time.Millisecond {
		t.Fatalf("answered in %v, want at least 150ms", elapsed)
	}
	if p["http_status"] != float64(200) || p["status"] != StatusPending {
		t.Fatalf("slow provider must still create the payment: %v", p)
	}
}

func TestPendingPaymentExpires(t *testing.T) {
	mock, server := newTestServer(t)
	p := createPayment(t, server.URL, contract.NewKey(), "1.00")
	stored := mock.payments[p["id"].(string)]

	mock.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	mock.expire(stored)
	if stored.Status != StatusCanceled || stored.CancellationDetails.Reason != "expired_on_confirmation" {
		t.Fatalf("payment after TTL: %+v", stored)
	}
}

func TestJournalRecordsRequests(t *testing.T) {
	mock, server := newTestServer(t)
	createPayment(t, server.URL, "journal-key", "1.00")

	entries := mock.journal.last(10)
	if len(entries) != 1 || entries[0].IdempotenceKey != "journal-key" || !entries[0].Authorized || entries[0].ShopID != "100500" {
		t.Fatalf("journal: %+v", entries)
	}
}
