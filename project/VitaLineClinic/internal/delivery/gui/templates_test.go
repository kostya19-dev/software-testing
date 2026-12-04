package gui

import (
	"bytes"
	"strings"
	"testing"
)

func TestEveryPageRenders(t *testing.T) {
	for _, page := range []string{"patients", "appointments", "schedule", "visits", "emergencies", "payments", "payment"} {
		var out bytes.Buffer
		active := page
		if page == "payment" {
			active = "payments"
		}
		vm := ViewModel{AppName: "VitaLine Clinic", Title: page, Active: active, Notice: "Готово", Error: "Ошибка"}
		if err := pages.ExecuteTemplate(&out, page, vm); err != nil {
			t.Fatalf("%s: %v", page, err)
		}
		html := out.String()
		for _, want := range []string{`<main id="main"`, `aria-current="page"`, `role="status"`, `role="alert"`, "</html>"} {
			if want == `aria-current="page"` {
				want = `href="/` + active + `" aria-current="page"`
			}
			if !strings.Contains(html, want) {
				t.Errorf("%s: no %q in the page", page, want)
			}
		}
	}
}

func TestStatusLabels(t *testing.T) {
	cases := map[[2]string]string{
		{"appointment", "CREATED"}: "Запланирована",
		{"payment", "SUCCEEDED"}:   "Оплачен",
		{"offer", "PENDING"}:       "Ждёт решения",
		{"payment", "UNKNOWN"}:     "UNKNOWN",
	}
	for in, want := range cases {
		if got := statusLabel(in[0], in[1]); got != want {
			t.Errorf("status(%s, %s) = %q, want %q", in[0], in[1], got, want)
		}
	}
}

func TestInitialsAndAmount(t *testing.T) {
	if got := initials("Иванов Иван Иванович"); got != "ИИ" {
		t.Errorf("initials = %q", got)
	}
	if got := initials("  "); got != "" {
		t.Errorf("initials of blank = %q", got)
	}
	if got := formatAmount("1500.00", "RUB"); got != "1 500,00 ₽" {
		t.Errorf("formatAmount = %q", got)
	}
	if got := formatAmount("99.90", "USD"); got != "99,90 USD" {
		t.Errorf("formatAmount = %q", got)
	}
}

func TestShortName(t *testing.T) {
	cases := map[string]string{
		"Павлова Елена Сергеевна": "Павлова Е. С.",
		"Смит Джон":               "Смит Д.",
		"Врач":                    "Врач",
		"Один Два Три Четыре":     "Один Два Три Четыре",
	}
	for in, want := range cases {
		if got := shortName(in); got != want {
			t.Errorf("shortName(%q) = %q, want %q", in, got, want)
		}
	}
}
