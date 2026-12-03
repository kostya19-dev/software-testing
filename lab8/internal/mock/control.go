package mock

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

func (s *Server) registerControl() {
	s.mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "yookassa-mock"})
	})
	s.mux.HandleFunc("GET /__mock/requests", s.listRequests)
	s.mux.HandleFunc("GET /__mock/stats", s.stats)
	s.mux.HandleFunc("POST /__mock/faults", s.addFaults)
	s.mux.HandleFunc("POST /__mock/payments/{id}/{action}", s.controlPayment)
	s.mux.HandleFunc("POST /__mock/reset", s.reset)
}

type Fault struct {
	Status     int    `json:"status"`
	Count      int    `json:"count"`
	DelayMs    int    `json:"delay_ms"`
	PathPrefix string `json:"path_prefix"`
}

var faultCodes = map[int]string{
	http.StatusAccepted:            "processing",
	http.StatusTooManyRequests:     "too_many_requests",
	http.StatusInternalServerError: "internal_server_error",
	http.StatusBadGateway:          "internal_server_error",
	http.StatusServiceUnavailable:  "internal_server_error",
}

func (f Fault) apply(w http.ResponseWriter) bool {
	if f.DelayMs > 0 {
		time.Sleep(time.Duration(f.DelayMs) * time.Millisecond)
	}
	if f.Status == 0 {
		return false
	}
	code := faultCodes[f.Status]
	if code == "" {
		code = "invalid_request"
	}
	status, body := errorBody(f.Status, code, "Injected fault", "")
	if f.Status == http.StatusAccepted {
		var e APIError
		_ = json.Unmarshal(body, &e)
		e.RetryAfter = 100
		body, _ = json.Marshal(e)
	}
	writeRaw(w, status, body)
	return true
}

func (s *Server) takeFault(path string) (Fault, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.faults {
		f := &s.faults[i]
		if f.Count <= 0 || !strings.HasPrefix(path, f.PathPrefix) {
			continue
		}
		f.Count--
		fault := *f
		if f.Count == 0 {
			s.faults = append(s.faults[:i], s.faults[i+1:]...)
		}
		return fault, true
	}
	return Fault{}, false
}

func (s *Server) addFaults(w http.ResponseWriter, r *http.Request) {
	var f Fault
	if err := json.NewDecoder(r.Body).Decode(&f); err != nil || f.Count <= 0 || f.DelayMs < 0 ||
		(f.Status != 0 && (f.Status < 200 || f.Status > 599)) {
		writeError(w, http.StatusBadRequest, "invalid_request", `expected {"status":500,"count":1,"delay_ms":0,"path_prefix":"/v3/payments"}`, "")
		return
	}
	s.mu.Lock()
	s.faults = append(s.faults, f)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) controlPayment(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.payments[r.PathValue("id")]
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Payment doesn't exist", "payment_id")
		return
	}
	if p.Status != StatusPending {
		writeError(w, http.StatusConflict, "invalid_request", "Payment is in "+p.Status+" status", "")
		return
	}
	switch r.PathValue("action") {
	case "succeed":
		s.succeed(p, testCardSuccess)
	case "cancel":
		reason := r.URL.Query().Get("reason")
		if reason == "" {
			reason = "expired_on_confirmation"
		}
		s.cancel(p, "yoo_money", reason)
	default:
		writeError(w, http.StatusNotFound, "not_found", "unknown action", "action")
		return
	}
	writeJSON(w, http.StatusOK, p.clone())
}

func (s *Server) stats(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	byStatus := map[string]int{}
	for _, p := range s.payments {
		byStatus[p.Status]++
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"payments":         len(s.payments),
		"by_status":        byStatus,
		"idempotence_keys": len(s.keys),
		"requests":         s.journal.total(),
	})
}

func (s *Server) listRequests(w http.ResponseWriter, r *http.Request) {
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit <= 0 {
		limit = 100
	}
	writeJSON(w, http.StatusOK, s.journal.last(limit))
}

func (s *Server) reset(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	s.payments = map[string]*Payment{}
	s.keys = map[string]idempotent{}
	s.faults = nil
	s.mu.Unlock()
	s.journal.clear()
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset"})
}

type Entry struct {
	Time           time.Time `json:"time"`
	Method         string    `json:"method"`
	Path           string    `json:"path"`
	IdempotenceKey string    `json:"idempotence_key,omitempty"`
	ShopID         string    `json:"shop_id,omitempty"`
	Authorized     bool      `json:"authorized"`
	Status         int       `json:"status"`
	DurationMs     float64   `json:"duration_ms"`
	Body           string    `json:"body,omitempty"`
}

type journal struct {
	mu      sync.Mutex
	entries []Entry
	next    int
	count   int
}

func newJournal(size int) *journal { return &journal{entries: make([]Entry, size)} }

func (j *journal) add(e Entry) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.entries[j.next] = e
	j.next = (j.next + 1) % len(j.entries)
	j.count++
}

func (j *journal) last(n int) []Entry {
	j.mu.Lock()
	defer j.mu.Unlock()
	n = min(n, j.count, len(j.entries))
	result := make([]Entry, 0, n)
	for i := 1; i <= n; i++ {
		result = append(result, j.entries[(j.next-i+len(j.entries))%len(j.entries)])
	}
	return result
}

func (j *journal) total() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.count
}

func (j *journal) clear() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.entries = make([]Entry, len(j.entries))
	j.next, j.count = 0, 0
}
