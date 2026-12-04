package mock

import (
	"html/template"
	"net/http"
	"strings"
)

const (
	testCardSuccess      = "5555555555554477"
	testCardInsufficient = "4000000000000002"
)

var checkoutTemplate = template.Must(template.New("checkout").Parse(`<!doctype html>
<html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>ЮKassa mock — оплата</title>
<style>
body{font-family:system-ui,sans-serif;background:#f4f4f6;margin:0;padding:16px;color:#1d1d1f}
main{max-width:420px;margin:40px auto;background:#fff;border-radius:12px;padding:24px;box-shadow:0 2px 12px #0001}
.badge{display:inline-block;background:#ffd400;border-radius:6px;padding:2px 8px;font-size:12px;font-weight:600}
.amount{font-size:32px;font-weight:700;margin:12px 0 4px}
label{display:block;margin:16px 0 4px;font-size:14px;color:#555}
input{width:100%;box-sizing:border-box;font-size:18px;padding:10px;border:1px solid #ccc;border-radius:8px}
button{width:100%;margin-top:12px;padding:12px;font-size:16px;border:0;border-radius:8px;cursor:pointer}
.pay{background:#000;color:#fff}.cancel{background:#eee}
.hint{font-size:13px;color:#666;margin-top:16px;line-height:1.5}.err{color:#c00}
</style></head><body><main>
<span class="badge">ТЕСТОВЫЙ ПЛАТЁЖ · MOCK</span>
<div class="amount">{{.Amount.Value}} {{.Amount.Currency}}</div>
<div>{{.Description}}</div>
{{if eq .Status "pending"}}
<form method="post">
<label for="card">Номер карты</label>
<input id="card" name="card" value="5555 5555 5555 4477" inputmode="numeric" autocomplete="off">
{{if .Error}}<p class="err">{{.Error}}</p>{{end}}
<button class="pay" name="action" value="pay">Заплатить</button>
<button class="cancel" name="action" value="cancel">Отказаться от оплаты</button>
</form>
<p class="hint">5555 5555 5555 4477 — успешная оплата<br>4000 0000 0000 0002 — отказ: недостаточно средств</p>
{{else}}
<p>Платёж уже обработан: <b>{{.Status}}</b>.</p>
{{if .ReturnURL}}<p><a href="{{.ReturnURL}}">Вернуться в магазин</a></p>{{end}}
{{end}}
<p class="hint">Платёж {{.ID}}</p>
</main></body></html>`))

type checkoutView struct {
	Payment
	ReturnURL string
	Error     string
}

func (s *Server) checkoutPage(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	p, ok := s.payments[r.PathValue("id")]
	var view checkoutView
	if ok {
		s.expire(p)
		view = checkoutView{Payment: p.clone(), ReturnURL: p.returnURL}
	}
	s.mu.Unlock()
	if !ok {
		http.Error(w, "Платёж не найден", http.StatusNotFound)
		return
	}
	renderCheckout(w, http.StatusOK, view)
}

func (s *Server) checkoutSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	p, ok := s.payments[r.PathValue("id")]
	if !ok {
		s.mu.Unlock()
		http.Error(w, "Платёж не найден", http.StatusNotFound)
		return
	}
	s.expire(p)
	view, done := s.applyCheckout(p, r.PostForm.Get("action"), r.PostForm.Get("card"))
	s.mu.Unlock()

	if !done {
		renderCheckout(w, http.StatusUnprocessableEntity, view)
		return
	}
	http.Redirect(w, r, view.ReturnURL, http.StatusSeeOther)
}

func (s *Server) applyCheckout(p *Payment, action, rawCard string) (checkoutView, bool) {
	view := checkoutView{Payment: p.clone(), ReturnURL: p.returnURL}
	if p.Status != StatusPending {
		return view, true
	}
	card := strings.NewReplacer(" ", "", "-", "").Replace(rawCard)
	switch {
	case action == "cancel":
		s.cancel(p, "yoo_money", "expired_on_confirmation")
	case len(card) != 16 || !luhn(card):
		view.Error = "Неверный номер карты"
		return view, false
	case card == testCardInsufficient:
		s.cancel(p, "payment_network", "insufficient_funds")
	default:
		s.succeed(p, card)
	}
	return view, true
}

func renderCheckout(w http.ResponseWriter, status int, view checkoutView) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = checkoutTemplate.Execute(w, view)
}

func luhn(number string) bool {
	sum := 0
	double := false
	for i := len(number) - 1; i >= 0; i-- {
		d := int(number[i] - '0')
		if d < 0 || d > 9 {
			return false
		}
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}
