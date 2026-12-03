package mock

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Config struct {
	ShopID     string
	SecretKey  string
	PublicURL  string
	Latency    time.Duration
	Jitter     time.Duration
	PaymentTTL time.Duration
	Logger     *slog.Logger
}

type idempotent struct {
	hash   [32]byte
	status int
	body   []byte
}

type Server struct {
	cfg Config
	mux *http.ServeMux

	mu       sync.Mutex
	payments map[string]*Payment
	keys     map[string]idempotent
	faults   []Fault
	journal  *journal
	now      func() time.Time
}

func New(cfg Config) *Server {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if cfg.PaymentTTL <= 0 {
		cfg.PaymentTTL = time.Hour
	}
	cfg.PublicURL = strings.TrimRight(cfg.PublicURL, "/")
	s := &Server{
		cfg:      cfg,
		mux:      http.NewServeMux(),
		payments: map[string]*Payment{},
		keys:     map[string]idempotent{},
		journal:  newJournal(2000),
		now:      time.Now,
	}
	s.mux.HandleFunc("POST /v3/payments", s.api(s.createPayment))
	s.mux.HandleFunc("GET /v3/payments/{id}", s.api(s.getPayment))
	s.mux.HandleFunc("/v3/", s.api(func(w http.ResponseWriter, _ *http.Request, _ []byte) {
		writeError(w, http.StatusNotFound, "not_found", "Not found", "")
	}))
	s.mux.HandleFunc("GET /checkout/{id}", s.checkoutPage)
	s.mux.HandleFunc("POST /checkout/{id}", s.checkoutSubmit)
	s.registerControl()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

type apiHandler func(w http.ResponseWriter, r *http.Request, body []byte)

func (s *Server) api(next apiHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := s.now()
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		recorder := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		user, _, _ := r.BasicAuth()
		authorized := s.authorized(r)
		defer func() {
			s.journal.add(Entry{
				Time: start.UTC(), Method: r.Method, Path: r.URL.Path, IdempotenceKey: r.Header.Get("Idempotence-Key"),
				ShopID: user, Authorized: authorized, Status: recorder.status,
				DurationMs: float64(s.now().Sub(start).Microseconds()) / 1000, Body: string(body),
			})
		}()
		s.sleep()
		if fault, ok := s.takeFault(r.URL.Path); ok && fault.apply(recorder) {
			return
		}
		if !authorized {
			writeError(recorder, http.StatusUnauthorized, "invalid_credentials", "Basic authentication failed: wrong shopId or secret key", "")
			return
		}
		next(recorder, r, body)
	}
}

func (s *Server) authorized(r *http.Request) bool {
	user, pass, ok := r.BasicAuth()
	return ok &&
		subtle.ConstantTimeCompare([]byte(user), []byte(s.cfg.ShopID)) == 1 &&
		subtle.ConstantTimeCompare([]byte(pass), []byte(s.cfg.SecretKey)) == 1
}

func (s *Server) sleep() {
	delay := s.cfg.Latency
	if s.cfg.Jitter > 0 {
		delay += rand.N(s.cfg.Jitter)
	}
	if delay > 0 {
		time.Sleep(delay)
	}
}

var amountPattern = regexp.MustCompile(`^\d{1,9}(\.\d{1,2})?$`)

func (s *Server) createPayment(w http.ResponseWriter, r *http.Request, body []byte) {
	key := r.Header.Get("Idempotence-Key")
	if key == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Idempotence key is missing. Specify the Idempotence-Key header", "Idempotence-Key")
		return
	}
	if len(key) > 64 {
		writeError(w, http.StatusBadRequest, "invalid_request", "Idempotence key is too long. Maximum length is 64 characters", "Idempotence-Key")
		return
	}
	hash := sha256.Sum256(body)

	s.mu.Lock()
	defer s.mu.Unlock()
	if previous, ok := s.keys[key]; ok {
		if previous.hash != hash {
			writeError(w, http.StatusBadRequest, "invalid_request", "Idempotence key duplicated: request parameters differ from the previous request with this key", "Idempotence-Key")
			return
		}
		writeRaw(w, previous.status, previous.body)
		return
	}

	status, response := s.newPayment(body)
	s.keys[key] = idempotent{hash: hash, status: status, body: response}
	writeRaw(w, status, response)
}

func (s *Server) newPayment(body []byte) (int, []byte) {
	var rq CreatePaymentRequest
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := decoder.Decode(&rq); err != nil {
		return errorBody(http.StatusBadRequest, "invalid_request", "Request body is not a valid JSON", "")
	}
	if field, problem := validateCreate(rq); field != "" {
		return errorBody(http.StatusBadRequest, "invalid_request", problem, field)
	}

	now := s.now()
	p := &Payment{
		ID:          newPaymentID(),
		Status:      StatusPending,
		Amount:      *rq.Amount,
		CreatedAt:   timestamp(now),
		ExpiresAt:   timestamp(now.Add(s.cfg.PaymentTTL)),
		Description: rq.Description,
		Metadata:    rq.Metadata,
		Recipient:   Recipient{AccountID: s.cfg.ShopID, GatewayID: "100" + s.cfg.ShopID},
		Test:        true,
		returnURL:   rq.Confirmation.ReturnURL,
		capture:     rq.Capture,
		expiresAt:   now.Add(s.cfg.PaymentTTL),
	}
	if p.Metadata == nil {
		p.Metadata = map[string]string{}
	}
	p.Confirmation = &Confirmation{Type: "redirect", ReturnURL: p.returnURL, ConfirmationURL: s.cfg.PublicURL + "/checkout/" + p.ID}
	s.payments[p.ID] = p
	s.cfg.Logger.Info("payment created", "id", p.ID, "amount", p.Amount.Value, "metadata", p.Metadata)
	data, _ := json.Marshal(p.clone())
	return http.StatusOK, data
}

func validateCreate(rq CreatePaymentRequest) (field, problem string) {
	switch {
	case rq.Amount == nil:
		return "amount", "Amount is required"
	case !amountPattern.MatchString(rq.Amount.Value) || strings.Trim(rq.Amount.Value, "0.") == "":
		return "amount.value", "Invalid amount value. Use a positive number with up to 2 decimal places"
	case rq.Amount.Currency != "RUB":
		return "amount.currency", "Unsupported currency for this shop. Only RUB is allowed"
	case rq.Confirmation == nil:
		return "confirmation", "Confirmation is required for this shop"
	case rq.Confirmation.Type != "redirect":
		return "confirmation.type", "Only redirect confirmation is supported by the mock"
	case !strings.HasPrefix(rq.Confirmation.ReturnURL, "http://") && !strings.HasPrefix(rq.Confirmation.ReturnURL, "https://"):
		return "confirmation.return_url", "Invalid return_url. Specify an absolute URL"
	case len([]rune(rq.Description)) > 128:
		return "description", "Description is too long. Maximum length is 128 characters"
	case len(rq.Metadata) > 16:
		return "metadata", "Too many metadata keys. Maximum is 16"
	}
	return "", ""
}

func (s *Server) getPayment(w http.ResponseWriter, r *http.Request, _ []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.payments[r.PathValue("id")]
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Payment doesn't exist or access denied", "payment_id")
		return
	}
	s.expire(p)
	writeJSON(w, http.StatusOK, p.clone())
}

func (s *Server) expire(p *Payment) {
	if p.Status != StatusPending {
		return
	}
	if s.now().After(p.expiresAt) {
		s.cancel(p, "yoo_money", "expired_on_confirmation")
	}
}

func (s *Server) cancel(p *Payment, party, reason string) {
	p.Status = StatusCanceled
	p.Paid = false
	p.Confirmation = nil
	p.CancellationDetails = &CancellationDetails{Party: party, Reason: reason}
	s.cfg.Logger.Info("payment canceled", "id", p.ID, "reason", reason)
}

func (s *Server) succeed(p *Payment, card string) {
	p.Paid = true
	p.Confirmation = nil
	p.PaymentMethod = &PaymentMethod{
		Type: "bank_card", ID: p.ID, Title: "Bank card *" + card[len(card)-4:],
		Card: &Card{First6: card[:6], Last4: card[len(card)-4:], ExpiryMonth: "12", ExpiryYear: "2030", CardType: "MasterCard"},
	}
	if p.capture {
		p.Status = StatusSucceeded
		p.CapturedAt = timestamp(s.now())
		p.Refundable = true
		p.IncomeAmount = &Amount{Value: p.Amount.Value, Currency: p.Amount.Currency}
	} else {
		p.Status = StatusWaitingForCapture
	}
	s.cfg.Logger.Info("payment paid", "id", p.ID, "status", p.Status)
}

func errorBody(status int, code, description, parameter string) (int, []byte) {
	data, _ := json.Marshal(APIError{Type: "error", ID: newErrorID(), Code: code, Description: description, Parameter: parameter})
	return status, data
}

func writeError(w http.ResponseWriter, status int, code, description, parameter string) {
	status, body := errorBody(status, code, description, parameter)
	writeRaw(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	data, _ := json.Marshal(payload)
	writeRaw(w, status, data)
}

func writeRaw(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
