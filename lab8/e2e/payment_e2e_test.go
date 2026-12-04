package e2e

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

var (
	clinicURL = env("CLINIC_URL", "http://localhost:18080")
	mockURL   = env("MOCK_URL", "http://localhost:19095")
	mode      = os.Getenv("PAYMENTS_MODE")
	client    = &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
)

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

type payment struct {
	ID                 string `json:"id"`
	AppointmentID      string `json:"appointment_id"`
	Amount             string `json:"amount"`
	Currency           string `json:"currency"`
	Status             string `json:"status"`
	Provider           string `json:"provider"`
	ProviderPaymentID  string `json:"provider_payment_id"`
	ConfirmationURL    string `json:"confirmation_url"`
	CancellationReason string `json:"cancellation_reason"`
	Test               bool   `json:"test"`
}

func TestMain(m *testing.M) {
	if mode != "mock" && mode != "real" {
		fmt.Println("PAYMENTS_MODE must be mock or real; e2e tests skipped")
		os.Exit(0)
	}
	if err := waitHealthy(clinicURL+"/health", 90*time.Second); err != nil {
		fmt.Println("clinic is not available:", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func TestPayAppointment(t *testing.T) {
	appointmentID := bookAppointment(t)

	t.Log("Шаг 1. Клиника создаёт платёж у провайдера")
	p := createPayment(t, appointmentID, http.StatusCreated)
	if p.Status != "PENDING" || p.Amount != "1500.00" || p.Currency != "RUB" || !p.Test || p.ProviderPaymentID == "" {
		t.Fatalf("unexpected payment: %+v", p)
	}
	checkProvider(t, p)

	t.Log("Шаг 2. Повторное нажатие «Оплатить» не создаёт второй платёж")
	if again := createPayment(t, appointmentID, http.StatusCreated); again.ID != p.ID {
		t.Fatalf("second payment %s created instead of reusing %s", again.ID, p.ID)
	}
	var list []payment
	call(t, http.MethodGet, "/api/payments?appointment_id="+appointmentID, nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].ID != p.ID {
		t.Fatalf("payments of appointment: %+v", list)
	}

	t.Log("Шаг 3. Пока пациент не оплатил, статус у провайдера — pending")
	if got := refresh(t, p.ID); got.Status != "PENDING" {
		t.Fatalf("status before checkout: %s", got.Status)
	}

	t.Log("Шаг 4. Пациент открывает страницу оплаты провайдера")
	page := get(t, p.ConfirmationURL)
	if mode == "real" {
		if page.StatusCode >= 400 {
			t.Fatalf("checkout page of YooKassa: HTTP %d", page.StatusCode)
		}
		t.Skipf("оплату на странице ЮKassa нужно подтвердить тестовой картой 5555 5555 5555 4477 вручную: %s", p.ConfirmationURL)
	}
	body, _ := io.ReadAll(page.Body)
	page.Body.Close()
	if page.StatusCode != http.StatusOK || !strings.Contains(string(body), "1500.00") {
		t.Fatalf("checkout page: HTTP %d", page.StatusCode)
	}

	t.Log("Шаг 5. Пациент платит тестовой картой и возвращается в клинику")
	submitCheckout(t, p.ConfirmationURL, "5555 5555 5555 4477")

	t.Log("Шаг 6. Клиника узнаёт у провайдера, что платёж прошёл")
	if got := refresh(t, p.ID); got.Status != "SUCCEEDED" {
		t.Fatalf("status after checkout: %+v", got)
	}
	call(t, http.MethodPost, "/api/payments", map[string]string{"appointment_id": appointmentID}, http.StatusConflict, nil)
	var paid []payment
	call(t, http.MethodGet, "/api/payments?status=SUCCEEDED", nil, http.StatusOK, &paid)
	if !containsPayment(paid, p.ID) {
		t.Fatalf("payment %s is not in the list of paid payments (the GUI marks the appointment «Оплачено» by it)", p.ID)
	}

	t.Log("Шаг 7. Провайдер получил запрос по контракту: Basic-авторизация и Idempotence-Key = id платежа клиники")
	var journal []struct {
		Method         string `json:"method"`
		IdempotenceKey string `json:"idempotence_key"`
		ShopID         string `json:"shop_id"`
		Authorized     bool   `json:"authorized"`
		Body           string `json:"body"`
	}
	getJSON(t, mockURL+"/__mock/requests?limit=500", &journal)
	for _, e := range journal {
		if e.Method == http.MethodPost && e.IdempotenceKey == p.ID {
			if !e.Authorized || !strings.Contains(e.Body, `"value":"1500.00"`) || !strings.Contains(e.Body, appointmentID) {
				t.Fatalf("request to provider does not follow the contract: %+v", e)
			}
			return
		}
	}
	t.Fatalf("provider did not receive POST /v3/payments with Idempotence-Key %s", p.ID)
}

func TestCannotPayCancelledAppointment(t *testing.T) {
	appointmentID := bookAppointment(t)
	call(t, http.MethodPost, "/api/appointments/"+appointmentID+"/cancel", nil, http.StatusOK, nil)
	call(t, http.MethodPost, "/api/payments", map[string]string{"appointment_id": appointmentID}, http.StatusConflict, nil)
	call(t, http.MethodPost, "/api/payments", map[string]string{"appointment_id": "00000000-0000-4000-8000-0000000dead0"}, http.StatusNotFound, nil)
}

func TestDeclinedCard(t *testing.T) {
	requireMock(t)
	appointmentID := bookAppointment(t)
	p := createPayment(t, appointmentID, http.StatusCreated)

	submitCheckout(t, p.ConfirmationURL, "4000 0000 0000 0002")
	got := refresh(t, p.ID)
	if got.Status != "CANCELED" || got.CancellationReason != "insufficient_funds" {
		t.Fatalf("declined payment: %+v", got)
	}
	if retry := createPayment(t, appointmentID, http.StatusCreated); retry.ID == p.ID || retry.Status != "PENDING" {
		t.Fatalf("new attempt after decline: %+v", retry)
	}
}

func TestProviderOutage(t *testing.T) {
	requireMock(t)

	t.Log("Два ответа 500 подряд: клиент повторяет запрос с тем же ключом")
	appointmentID := bookAppointment(t)
	injectFault(t, `{"status":500,"count":2,"path_prefix":"/v3/payments"}`)
	p := createPayment(t, appointmentID, http.StatusCreated)
	var journal []struct {
		IdempotenceKey string `json:"idempotence_key"`
		Status         int
	}
	getJSON(t, mockURL+"/__mock/requests?limit=10", &journal)
	attempts := 0
	for _, e := range journal {
		if e.IdempotenceKey == p.ID {
			attempts++
		}
	}
	if attempts != 3 {
		t.Fatalf("attempts with key %s: %d, want 3 (500, 500, 200)", p.ID, attempts)
	}

	t.Log("Провайдер недоступен дольше, чем длятся повторы: 502 и пустой список платежей")
	other := bookAppointment(t)
	injectFault(t, `{"status":503,"count":3,"path_prefix":"/v3/payments"}`)
	call(t, http.MethodPost, "/api/payments", map[string]string{"appointment_id": other}, http.StatusBadGateway, nil)
	var list []payment
	call(t, http.MethodGet, "/api/payments?appointment_id="+other, nil, http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatalf("payment stored after provider failure: %+v", list)
	}
}

func containsPayment(list []payment, id string) bool {
	for _, p := range list {
		if p.ID == id {
			return true
		}
	}
	return false
}

func checkProvider(t *testing.T, p payment) {
	t.Helper()
	checkout, err := url.Parse(p.ConfirmationURL)
	if err != nil {
		t.Fatalf("confirmation_url %q: %v", p.ConfirmationURL, err)
	}
	switch mode {
	case "mock":
		mock, _ := url.Parse(mockURL)
		if p.Provider != "yookassa-mock" || checkout.Host != mock.Host {
			t.Fatalf("payment went not to the mock: provider %s, checkout %s", p.Provider, p.ConfirmationURL)
		}
	case "real":
		if p.Provider != "yookassa" || !strings.HasSuffix(checkout.Hostname(), "yoomoney.ru") {
			t.Fatalf("payment went not to YooKassa: provider %s, checkout %s", p.Provider, p.ConfirmationURL)
		}
	}
}

func requireMock(t *testing.T) {
	t.Helper()
	if mode != "mock" {
		t.Skip("сценарий требует управления провайдером: только с mock-сервером")
	}
}

func bookAppointment(t *testing.T) string {
	t.Helper()
	var patient struct{ ID string }
	call(t, http.MethodPost, "/api/patients", map[string]any{
		"full_name":  "E2E Пациент Оплаты",
		"phone":      "+79001234567",
		"email":      "e2e-" + randomHex(6) + "@lab8.test",
		"birth_date": "1990-01-01T00:00:00Z",
	}, http.StatusCreated, &patient)

	for range 5 {
		day := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 2+randomInt(300))
		at := day.Add(time.Duration(9*60+30*randomInt(16)) * time.Minute)
		var appointment struct{ ID string }
		status := post(t, "/api/appointments", map[string]any{
			"patient_id": patient.ID,
			"doctor_id":  doctors[randomInt(len(doctors))],
			"date":       at.Format(time.RFC3339),
		}, &appointment)
		if status == http.StatusCreated {
			return appointment.ID
		}
		if status != http.StatusConflict {
			t.Fatalf("book appointment: HTTP %d", status)
		}
	}
	t.Fatal("book appointment: every random slot is busy")
	return ""
}

var doctors = []string{
	"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
	"bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb",
	"cccccccc-cccc-cccc-cccc-cccccccccccc",
	"dddddddd-dddd-dddd-dddd-dddddddddddd",
	"eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee",
	"ffffffff-ffff-ffff-ffff-ffffffffffff",
}

func createPayment(t *testing.T, appointmentID string, status int) payment {
	t.Helper()
	var p payment
	call(t, http.MethodPost, "/api/payments", map[string]string{"appointment_id": appointmentID}, status, &p)
	return p
}

func refresh(t *testing.T, id string) payment {
	t.Helper()
	var p payment
	call(t, http.MethodPost, "/api/payments/"+id+"/refresh", nil, http.StatusOK, &p)
	return p
}

func submitCheckout(t *testing.T, checkoutURL, card string) {
	t.Helper()
	resp, err := client.PostForm(checkoutURL, url.Values{"action": {"pay"}, "card": {card}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") == "" {
		t.Fatalf("checkout: HTTP %d, Location %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	t.Logf("провайдер вернул пациента на %s", resp.Header.Get("Location"))
}

func injectFault(t *testing.T, fault string) {
	t.Helper()
	resp, err := client.Post(mockURL+"/__mock/faults", "application/json", strings.NewReader(fault))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("inject fault: HTTP %d", resp.StatusCode)
	}
}

func call(t *testing.T, method, path string, body any, status int, out any) {
	t.Helper()
	got, raw := send(t, method, path, body)
	if got != status {
		t.Fatalf("%s %s: HTTP %d, want %d: %s", method, path, got, status, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
	}
}

func post(t *testing.T, path string, body, out any) int {
	t.Helper()
	status, raw := send(t, http.MethodPost, path, body)
	if status < 300 {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
	}
	return status
}

func send(t *testing.T, method, path string, body any) (int, []byte) {
	t.Helper()
	var payload io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		payload = bytes.NewReader(data)
	}
	rq, err := http.NewRequest(method, clinicURL+path, payload)
	if err != nil {
		t.Fatal(err)
	}
	rq.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(rq)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	t.Logf("%s %s -> %d %s", method, path, resp.StatusCode, truncate(raw))
	return resp.StatusCode, raw
}

func get(t *testing.T, target string) *http.Response {
	t.Helper()
	follow := &http.Client{Timeout: 60 * time.Second}
	resp, err := follow.Get(target)
	if err != nil {
		t.Fatalf("GET %s: %v", target, err)
	}
	return resp
}

func getJSON(t *testing.T, target string, out any) {
	t.Helper()
	resp := get(t, target)
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatalf("decode %s: %v", target, err)
	}
}

func waitHealthy(target string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		resp, err := http.Get(target)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
			err = fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		if time.Now().After(deadline) {
			return err
		}
		time.Sleep(time.Second)
	}
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}

func randomInt(n int) int {
	v, _ := rand.Int(rand.Reader, big.NewInt(int64(n)))
	return int(v.Int64())
}

func truncate(raw []byte) string {
	if len(raw) > 300 {
		return string(raw[:300]) + "…"
	}
	return string(raw)
}
