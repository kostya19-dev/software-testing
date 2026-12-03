package gui

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"vitaline-clinic/internal/domain"
	"vitaline-clinic/internal/usecase"
)

const paymentTimeout = 40 * time.Second

type paymentBackend struct {
	api *backendAPI
}

func (c *paymentBackend) Create(ctx context.Context, dto usecase.CreatePaymentDTO) (usecase.PaymentResponseDTO, error) {
	var result usecase.PaymentResponseDTO
	err := c.api.do(ctx, http.MethodPost, "/api/payments", nil, map[string]any{"appointment_id": dto.AppointmentID}, &result)
	return result, err
}

func (c *paymentBackend) GetByID(ctx context.Context, id uuid.UUID) (usecase.PaymentResponseDTO, error) {
	var result usecase.PaymentResponseDTO
	err := c.api.do(ctx, http.MethodGet, "/api/payments/"+id.String(), nil, nil, &result)
	return result, err
}

func (c *paymentBackend) GetByAppointment(ctx context.Context, appointmentID uuid.UUID) ([]usecase.PaymentResponseDTO, error) {
	var result []usecase.PaymentResponseDTO
	query := url.Values{"appointment_id": {appointmentID.String()}}
	err := c.api.do(ctx, http.MethodGet, "/api/payments", query, nil, &result)
	return result, err
}

func (c *paymentBackend) GetByStatus(ctx context.Context, status domain.PaymentStatus) ([]usecase.PaymentResponseDTO, error) {
	var result []usecase.PaymentResponseDTO
	query := url.Values{"status": {string(status)}}
	err := c.api.do(ctx, http.MethodGet, "/api/payments", query, nil, &result)
	return result, err
}

func (c *paymentBackend) Refresh(ctx context.Context, id uuid.UUID) (usecase.PaymentResponseDTO, error) {
	var result usecase.PaymentResponseDTO
	err := c.api.do(ctx, http.MethodPost, "/api/payments/"+id.String()+"/refresh", nil, nil, &result)
	return result, err
}

type PaymentView struct {
	ID                 string
	AppointmentID      string
	Amount             string
	Description        string
	Status             string
	Badge              string
	Provider           string
	ProviderPaymentID  string
	ConfirmationURL    string
	CancellationReason string
	CreatedAt          string
	Test               bool
	Pending            bool

	AppointmentDate string
	PatientName     string
	PatientEmail    string
	DoctorName      string
	DoctorSpecialty string
}

var paymentBadges = map[domain.PaymentStatus]string{
	domain.PaymentPending:           "warning",
	domain.PaymentWaitingForCapture: "warning",
	domain.PaymentSucceeded:         "success",
	domain.PaymentCanceled:          "danger",
}

var paymentStatuses = []domain.PaymentStatus{
	domain.PaymentPending,
	domain.PaymentWaitingForCapture,
	domain.PaymentSucceeded,
	domain.PaymentCanceled,
}

func (s *Server) handlePaymentCreate(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodPost) {
		return
	}
	appointmentID, err := parseUUID(r.FormValue("id"), "id")
	if err != nil {
		s.redirect(w, r, "/appointments", "", err)
		return
	}
	payment, err := s.services.Payments.Create(r.Context(), usecase.CreatePaymentDTO{AppointmentID: appointmentID})
	if err != nil {
		s.redirect(w, r, "/appointments", "", err)
		return
	}
	s.logger.Info("redirect to payment provider", "payment_id", payment.ID, "provider", payment.Provider)
	if payment.Status == domain.PaymentPending && payment.ConfirmationURL != "" {
		http.Redirect(w, r, payment.ConfirmationURL, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/payments?payment_id="+payment.ID.String(), http.StatusSeeOther)
}

func (s *Server) handlePayment(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}
	if strings.TrimSpace(r.URL.Query().Get("payment_id")) == "" {
		s.renderPaymentJournal(w, r)
		return
	}

	vm := s.baseView(r, "payments", "Оплата")
	id, err := parseUUID(r.URL.Query().Get("payment_id"), "payment_id")
	if err != nil {
		vm.Error = userError(err)
		s.render(w, "payment", vm)
		return
	}
	payment, err := s.services.Payments.Refresh(r.Context(), id)
	if err != nil {
		vm.Error = userError(err)
		if payment, err = s.services.Payments.GetByID(r.Context(), id); err != nil {
			s.render(w, "payment", vm)
			return
		}
	}
	view := toPaymentView(payment)
	if appointment, err := s.paymentAppointment(r.Context(), payment.AppointmentID); err == nil {
		view.describeAppointment(appointment)
	} else {
		s.logger.Warn("appointment of the payment is not shown", "payment_id", payment.ID, "error", err)
	}
	vm.Payment = &view
	s.render(w, "payment", vm)
}

func (s *Server) renderPaymentJournal(w http.ResponseWriter, r *http.Request) {
	vm := s.baseView(r, "payments", "Оплаты")
	var payments []usecase.PaymentResponseDTO
	for _, status := range paymentStatuses {
		found, err := s.services.Payments.GetByStatus(r.Context(), status)
		if err != nil {
			s.renderError(w, r, "payments", "Оплаты", err)
			return
		}
		payments = append(payments, found...)
	}
	slices.SortFunc(payments, func(a, b usecase.PaymentResponseDTO) int { return b.CreatedAt.Compare(a.CreatedAt) })

	appointments, err := s.appointmentRows(r.Context())
	if err != nil {
		s.renderError(w, r, "payments", "Оплаты", err)
		return
	}
	vm.Payments = make([]PaymentView, 0, len(payments))
	for _, p := range payments {
		view := toPaymentView(p)
		view.describeAppointment(appointments[view.AppointmentID])
		vm.Payments = append(vm.Payments, view)
	}
	s.render(w, "payments", vm)
}

func (s *Server) appointmentRows(ctx context.Context) (map[string]AppointmentRow, error) {
	patients, err := s.services.Patients.GetAll(ctx)
	if err != nil {
		return nil, err
	}
	appointments, err := s.services.Appointments.GetAll(ctx)
	if err != nil {
		return nil, err
	}
	rows := decorateAppointments(s.presenter.Appointments(appointments), s.presenter.Patients(patients))
	byID := make(map[string]AppointmentRow, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	return byID, nil
}

func (s *Server) paymentAppointment(ctx context.Context, id uuid.UUID) (AppointmentRow, error) {
	appointment, err := s.services.Appointments.GetByID(ctx, id)
	if err != nil {
		return AppointmentRow{}, err
	}
	var patients []PatientRow
	if patient, err := s.services.Patients.GetByID(ctx, appointment.PatientID); err == nil {
		patients = s.presenter.Patients([]usecase.PatientResponseDTO{patient})
	}
	rows := decorateAppointments(s.presenter.Appointments([]usecase.AppointmentResponseDTO{appointment}), patients)
	return rows[0], nil
}

func (s *Server) markPaid(ctx context.Context, rows []AppointmentRow) {
	if s.services.Payments == nil || len(rows) == 0 {
		return
	}
	paid, err := s.services.Payments.GetByStatus(ctx, domain.PaymentSucceeded)
	if err != nil {
		s.logger.Warn("paid appointments are not marked", "error", err)
		return
	}
	paymentByAppointment := make(map[string]string, len(paid))
	for _, p := range paid {
		if _, seen := paymentByAppointment[p.AppointmentID.String()]; !seen {
			paymentByAppointment[p.AppointmentID.String()] = p.ID.String()
		}
	}
	for i := range rows {
		if paymentID, ok := paymentByAppointment[rows[i].ID]; ok {
			rows[i].PaymentID = paymentID
			rows[i].Payable = false
		}
	}
}

func toPaymentView(p usecase.PaymentResponseDTO) PaymentView {
	return PaymentView{
		ID:                 p.ID.String(),
		AppointmentID:      p.AppointmentID.String(),
		Amount:             formatAmount(p.Amount, p.Currency),
		Description:        p.Description,
		Status:             string(p.Status),
		Badge:              paymentBadges[p.Status],
		Provider:           p.Provider,
		ProviderPaymentID:  p.ProviderPaymentID,
		ConfirmationURL:    p.ConfirmationURL,
		CancellationReason: cancellationText(p.CancellationReason),
		CreatedAt:          p.CreatedAt.Format(dateTimeLayout),
		Test:               p.Test,
		Pending:            p.Status == domain.PaymentPending,
	}
}

func (v *PaymentView) describeAppointment(row AppointmentRow) {
	v.AppointmentDate = row.Date
	v.PatientName = row.PatientName
	v.PatientEmail = row.PatientEmail
	v.DoctorName = row.DoctorName
	v.DoctorSpecialty = row.DoctorSpecialty
}

func formatAmount(value, currency string) string {
	const nbsp = ' '
	whole, fraction, _ := strings.Cut(value, ".")
	var result strings.Builder
	for i, digit := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			result.WriteRune(nbsp)
		}
		result.WriteRune(digit)
	}
	if fraction != "" {
		result.WriteString("," + fraction)
	}
	result.WriteRune(nbsp)
	result.WriteString(cmp.Or(currencySigns[currency], currency))
	return result.String()
}

var currencySigns = map[string]string{"RUB": "₽"}

var cancellationReasons = map[string]string{
	"insufficient_funds":            "Недостаточно средств на карте",
	"expired_on_confirmation":       "Пациент не завершил оплату вовремя",
	"canceled_by_merchant":          "Платёж отменён клиникой",
	"3d_secure_failed":              "Не пройдена проверка 3-D Secure",
	"card_expired":                  "Срок действия карты истёк",
	"invalid_card_number":           "Неверный номер карты",
	"invalid_csc":                   "Неверный код CVC",
	"call_issuer":                   "Банк отклонил платёж, нужно связаться с банком",
	"general_decline":               "Банк отклонил платёж",
	"fraud_suspected":               "Платёж заблокирован из-за подозрения в мошенничестве",
	"payment_method_limit_exceeded": "Превышен лимит по карте",
	"issuer_unavailable":            "Банк недоступен, попробуйте позже",
}

func cancellationText(reason string) string {
	if text, ok := cancellationReasons[reason]; ok {
		return text
	}
	return reason
}

const paymentTemplate = `
{{define "payment-person"}}
  <span class="primary-text">{{if .PatientName}}{{.PatientName}}{{else}}Пациент не найден{{end}}</span>
  <span class="subline">{{.PatientEmail}}</span>
{{end}}

{{define "payment-visit"}}
  <span class="primary-text nowrap">{{if .AppointmentDate}}{{.AppointmentDate}}{{else}}—{{end}}</span>
  <span class="subline">{{if .DoctorName}}{{shortName .DoctorName}}, {{.DoctorSpecialty}}{{end}}</span>
{{end}}

{{define "payments"}}
{{template "head" .}}
{{template "nav" .}}
<header class="page-head">
  <h1>Оплаты</h1>
  <p class="lead">Платежи за приёмы через ЮKassa. Статус платежа уточняется у платёжного сервиса при открытии карточки.</p>
</header>
{{template "flash" .}}
<div class="workspace">
  <section class="panel" aria-labelledby="payments-title">
    <div class="panel-head"><h2 id="payments-title">Журнал платежей</h2><span class="count" aria-label="Платежей">{{len .Payments}}</span></div>
    {{if .Payments}}
    <div class="table-wrap">
    <table>
      <thead>
        <tr><th scope="col">Создан</th><th scope="col">Статус</th><th scope="col">Пациент</th><th scope="col">Приём</th><th scope="col">Сумма</th><th scope="col"><span class="visually-hidden">Действия</span></th></tr>
      </thead>
      <tbody>
        {{range .Payments}}
        <tr>
          <td data-label="Создан"><span class="primary-text nowrap">{{.CreatedAt}}</span><span class="id" title="ID платежа: {{.ID}}">{{.ID}}</span></td>
          <td data-label="Статус"><span class="badge {{.Badge}}" title="{{.Status}}">{{status "payment" .Status}}</span>{{if .CancellationReason}}<span class="subline">{{.CancellationReason}}</span>{{end}}</td>
          <td data-label="Пациент"><span class="primary-text">{{if .PatientName}}{{.PatientName}}{{else}}Пациент не найден{{end}}</span></td>
          <td data-label="Приём">{{template "payment-visit" .}}</td>
          <td data-label="Сумма"><span class="primary-text nowrap">{{.Amount}}</span><span class="subline">{{.Provider}}</span></td>
          <td data-label=""><div class="row-actions"><a class="button secondary sm" href="/payments?payment_id={{.ID}}">Открыть</a></div></td>
        </tr>
        {{end}}
      </tbody>
    </table>
    </div>
    {{else}}
    <div class="empty">{{template "icon-card"}}<p class="empty-title">Платежей пока нет</p><p class="empty-hint">Откройте «Записи» и нажмите «Оплатить» у запланированного приёма.</p></div>
    {{end}}
  </section>
  <aside class="column">
    {{template "payment-help"}}
  </aside>
</div>
{{template "footer" .}}
{{end}}

{{define "payment-help"}}
<section class="panel" aria-labelledby="payment-flow-title">
  <div class="panel-head"><h2 id="payment-flow-title">Как проходит оплата</h2></div>
  <ol class="list steps">
    <li class="list-item"><span class="list-title">Регистратура нажимает «Оплатить»</span><span class="list-meta">Клиника создаёт платёж в ЮKassa и переводит пациента на страницу оплаты.</span></li>
    <li class="list-item"><span class="list-title">Пациент вводит карту</span><span class="list-meta">Данные карты остаются у ЮKassa, клиника их не видит.</span></li>
    <li class="list-item"><span class="list-title">ЮKassa возвращает пациента</span><span class="list-meta">Клиника запрашивает статус платежа и отмечает приём оплаченным.</span></li>
  </ol>
</section>
<section class="panel" aria-labelledby="test-cards-title">
  <div class="panel-head"><h2 id="test-cards-title">Тестовые карты</h2></div>
  <ul class="list">
    <li class="list-item"><span class="list-title nowrap">5555 5555 5555 4477</span><span class="list-meta">Успешная оплата</span></li>
    <li class="list-item"><span class="list-title nowrap">4000 0000 0000 0002</span><span class="list-meta">Отказ: недостаточно средств (mock)</span></li>
  </ul>
</section>
{{end}}

{{define "payment"}}
{{template "head" .}}
{{template "nav" .}}
<header class="page-head">
  <a class="back-link" href="/payments">← Все оплаты</a>
  <h1>Оплата приёма</h1>
  <p class="lead">Статус платежа запрашивается у ЮKassa при каждом открытии страницы.</p>
</header>
{{template "flash" .}}
{{with .Payment}}
<div class="workspace">
  <section class="panel" aria-labelledby="payment-title">
    <div class="panel-head">
      <h2 id="payment-title">Платёж за приём</h2>
      <span class="badge {{.Badge}}" title="{{.Status}}">{{status "payment" .Status}}</span>
    </div>
    <div class="panel-body">
      <p class="amount">{{.Amount}}</p>
      <p class="note">{{.Description}}</p>
    </div>
    <div class="table-wrap details">
    <table>
      <tbody>
        <tr><th scope="row">Пациент</th><td>{{template "payment-person" .}}</td></tr>
        <tr><th scope="row">Приём</th><td>{{template "payment-visit" .}}</td></tr>
        {{if .CancellationReason}}<tr><th scope="row">Причина отмены</th><td>{{.CancellationReason}}</td></tr>{{end}}
        <tr><th scope="row">Платёжный сервис</th><td>{{.Provider}}{{if .Test}}, тестовый магазин{{end}}</td></tr>
        <tr><th scope="row">Создан</th><td>{{.CreatedAt}}</td></tr>
        <tr><th scope="row">ID платежа у провайдера</th><td class="id">{{.ProviderPaymentID}}</td></tr>
        <tr><th scope="row">ID платежа в клинике</th><td class="id">{{.ID}}</td></tr>
        <tr><th scope="row">ID записи</th><td class="id">{{.AppointmentID}}</td></tr>
      </tbody>
    </table>
    </div>
  </section>
  <aside class="column">
    <section class="panel" aria-labelledby="payment-actions-title">
      <div class="panel-head"><h2 id="payment-actions-title">{{if .Pending}}Ожидает оплаты{{else}}Действия{{end}}</h2></div>
      <div class="panel-body">
        <div class="stack-actions">
          {{if .Pending}}<a class="button stretch" href="{{.ConfirmationURL}}">{{template "icon-card"}}Перейти к оплате</a>{{end}}
          <form method="get" action="/payments">
            <input type="hidden" name="payment_id" value="{{.ID}}">
            <button class="secondary stretch" type="submit">Обновить статус</button>
          </form>
          <a class="button ghost stretch" href="/appointments">Вернуться к записям</a>
        </div>
      </div>
    </section>
  </aside>
</div>
{{end}}
{{template "footer" .}}
{{end}}
`
