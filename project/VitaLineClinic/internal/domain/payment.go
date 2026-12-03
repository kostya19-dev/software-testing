package domain

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type PaymentStatus string

const (
	PaymentPending           PaymentStatus = "PENDING"
	PaymentWaitingForCapture PaymentStatus = "WAITING_FOR_CAPTURE"
	PaymentSucceeded         PaymentStatus = "SUCCEEDED"
	PaymentCanceled          PaymentStatus = "CANCELED"
)

var ErrPaymentProvider = errors.New("платёжный сервис вернул ошибку")

var ErrAlreadyPaid = errors.New("приём уже оплачен")

type Payment struct {
	ID                 uuid.UUID
	AppointmentID      uuid.UUID
	Amount             Money
	Description        string
	Status             PaymentStatus
	Provider           string
	ProviderPaymentID  string
	ConfirmationURL    string
	CancellationReason string
	Test               bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

func (p *Payment) Validate() error {
	if p.AppointmentID == uuid.Nil {
		return NewValidationError("AppointmentID", "не может быть пустым")
	}
	if p.Amount.Kopecks <= 0 {
		return NewValidationError("Amount", "сумма должна быть больше нуля")
	}
	if strings.TrimSpace(p.ProviderPaymentID) == "" {
		return NewValidationError("ProviderPaymentID", "не может быть пустым")
	}
	if !IsValidPaymentStatus(p.Status) {
		return NewValidationError("Status", "недопустимый статус: "+string(p.Status))
	}
	return nil
}

func (p *Payment) Final() bool {
	return p.Status == PaymentSucceeded || p.Status == PaymentCanceled
}

func IsValidPaymentStatus(s PaymentStatus) bool {
	switch s {
	case PaymentPending, PaymentWaitingForCapture, PaymentSucceeded, PaymentCanceled:
		return true
	}
	return false
}

type Money struct {
	Kopecks  int64
	Currency string
}

func ParseMoney(value, currency string) (Money, error) {
	invalid := NewValidationError("amount", "ожидается сумма вида 1500.00")
	whole, fraction, _ := strings.Cut(strings.TrimSpace(value), ".")
	if !digits(whole) || len(fraction) > 2 || (fraction != "" && !digits(fraction)) {
		return Money{}, invalid
	}
	fraction += strings.Repeat("0", 2-len(fraction))
	rubles, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || rubles > math.MaxInt64/100-1 {
		return Money{}, invalid
	}
	kopecks, _ := strconv.ParseInt(fraction, 10, 64)
	if strings.TrimSpace(currency) == "" {
		return Money{}, NewValidationError("currency", "не может быть пустой")
	}
	return Money{Kopecks: rubles*100 + kopecks, Currency: currency}, nil
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (m Money) Value() string {
	return fmt.Sprintf("%d.%02d", m.Kopecks/100, m.Kopecks%100)
}
