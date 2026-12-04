package gui

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"vitaline-clinic/internal/domain"
	"vitaline-clinic/internal/usecase"
)

type paidPayments struct {
	usecase.IPaymentService
	paid []usecase.PaymentResponseDTO
	err  error
}

func (p paidPayments) GetByStatus(_ context.Context, status domain.PaymentStatus) ([]usecase.PaymentResponseDTO, error) {
	if status != domain.PaymentSucceeded {
		return nil, errors.New("unexpected status " + string(status))
	}
	return p.paid, p.err
}

func TestMarkPaidReplacesPayButton(t *testing.T) {
	paidAppointment, otherAppointment := uuid.New(), uuid.New()
	newest, older := uuid.New(), uuid.New()
	server := &Server{logger: slog.New(slog.DiscardHandler), services: Services{Payments: paidPayments{paid: []usecase.PaymentResponseDTO{
		{ID: newest, AppointmentID: paidAppointment},
		{ID: older, AppointmentID: paidAppointment},
	}}}}
	rows := []AppointmentRow{
		{ID: paidAppointment.String(), Status: "CREATED", Payable: true},
		{ID: otherAppointment.String(), Status: "CREATED", Payable: true},
	}

	server.markPaid(context.Background(), rows)

	if rows[0].Payable || rows[0].PaymentID != newest.String() {
		t.Fatalf("paid row: %+v, want «Оплачено» linking to the newest payment", rows[0])
	}
	if !rows[1].Payable || rows[1].PaymentID != "" {
		t.Fatalf("unpaid row changed: %+v", rows[1])
	}

	var page bytes.Buffer
	if err := pages.ExecuteTemplate(&page, "appointments", ViewModel{Active: "appointments", Appointments: rows}); err != nil {
		t.Fatal(err)
	}
	html := page.String()
	if !strings.Contains(html, `href="/payments?payment_id=`+newest.String()+`"`) || strings.Count(html, ">Оплатить</button>") != 1 {
		t.Fatal("the journal must show «Оплачено» for the paid row and «Оплатить» only for the other one")
	}
}

func TestMarkPaidKeepsJournalWhenPaymentsFail(t *testing.T) {
	server := &Server{logger: slog.New(slog.DiscardHandler), services: Services{Payments: paidPayments{err: errors.New("503")}}}
	rows := []AppointmentRow{{ID: uuid.NewString(), Payable: true}}

	server.markPaid(context.Background(), rows)

	if !rows[0].Payable || rows[0].PaymentID != "" {
		t.Fatalf("row changed after a failed lookup: %+v", rows[0])
	}
}

type statusPayments struct {
	usecase.IPaymentService
	byStatus map[domain.PaymentStatus][]usecase.PaymentResponseDTO
}

func (p statusPayments) GetByStatus(_ context.Context, status domain.PaymentStatus) ([]usecase.PaymentResponseDTO, error) {
	return p.byStatus[status], nil
}

type fixedPatients struct {
	usecase.IPatientService
	all []usecase.PatientResponseDTO
}

func (p fixedPatients) GetAll(context.Context) ([]usecase.PatientResponseDTO, error) {
	return p.all, nil
}

type fixedAppointments struct {
	usecase.IAppointmentService
	all []usecase.AppointmentResponseDTO
}

func (a fixedAppointments) GetAll(context.Context) ([]usecase.AppointmentResponseDTO, error) {
	return a.all, nil
}

func TestPaymentJournalShowsNewestFirstWithPatientAndDoctor(t *testing.T) {
	patient := usecase.PatientResponseDTO{ID: uuid.New(), FullName: "Иванов Иван Иванович", Email: "ivanov@example.com"}
	appointment := usecase.AppointmentResponseDTO{
		ID: uuid.New(), PatientID: patient.ID, DoctorID: uuid.MustParse(defaultDoctorID),
		Status: domain.StatusCreated, Date: time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC),
	}
	created := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	older := usecase.PaymentResponseDTO{ID: uuid.New(), AppointmentID: appointment.ID, Amount: "1500.00", Currency: "RUB",
		Status: domain.PaymentCanceled, CancellationReason: "insufficient_funds", CreatedAt: created}
	newer := usecase.PaymentResponseDTO{ID: uuid.New(), AppointmentID: appointment.ID, Amount: "1500.00", Currency: "RUB",
		Status: domain.PaymentSucceeded, CreatedAt: created.Add(time.Minute)}

	server := NewServer(":0", "VitaLine Clinic", Services{
		Patients:     fixedPatients{all: []usecase.PatientResponseDTO{patient}},
		Appointments: fixedAppointments{all: []usecase.AppointmentResponseDTO{appointment}},
		Payments: statusPayments{byStatus: map[domain.PaymentStatus][]usecase.PaymentResponseDTO{
			domain.PaymentCanceled:  {older},
			domain.PaymentSucceeded: {newer},
		}},
	}, slog.New(slog.DiscardHandler))

	response := httptest.NewRecorder()
	server.httpServer.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/payments", nil))

	html := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", response.Code, html)
	}
	for _, want := range []string{"Иванов Иван Иванович", "Павлова Е. С., Терапевт", "02.12.2026 09:00", "1 500,00 ₽", "Недостаточно средств на карте"} {
		if !strings.Contains(html, want) {
			t.Errorf("journal has no %q", want)
		}
	}
	if strings.Index(html, newer.ID.String()) > strings.Index(html, older.ID.String()) {
		t.Error("the newest payment must be listed first")
	}
}

func TestProviderOutageIsExplainedToTheUser(t *testing.T) {
	got := userError(&backendError{Status: http.StatusBadGateway, Message: "yookassa: HTTP 503 internal_server_error"})
	if strings.Contains(got, "yookassa") || !strings.Contains(got, "Платёжный сервис не ответил") {
		t.Fatalf("userError = %q", got)
	}
	if got := userError(&backendError{Status: http.StatusConflict, Message: "приём уже оплачен"}); got != "приём уже оплачен" {
		t.Fatalf("userError = %q", got)
	}
}
