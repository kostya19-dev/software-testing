package mock

import (
	"crypto/rand"
	"fmt"
	"time"
)

type Amount struct {
	Value    string `json:"value"`
	Currency string `json:"currency"`
}

type Confirmation struct {
	Type            string `json:"type"`
	ReturnURL       string `json:"return_url,omitempty"`
	ConfirmationURL string `json:"confirmation_url,omitempty"`
}

type Recipient struct {
	AccountID string `json:"account_id"`
	GatewayID string `json:"gateway_id"`
}

type Card struct {
	First6      string `json:"first6"`
	Last4       string `json:"last4"`
	ExpiryMonth string `json:"expiry_month"`
	ExpiryYear  string `json:"expiry_year"`
	CardType    string `json:"card_type"`
}

type PaymentMethod struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Saved bool   `json:"saved"`
	Title string `json:"title,omitempty"`
	Card  *Card  `json:"card,omitempty"`
}

type CancellationDetails struct {
	Party  string `json:"party"`
	Reason string `json:"reason"`
}

type Payment struct {
	ID                  string               `json:"id"`
	Status              string               `json:"status"`
	Paid                bool                 `json:"paid"`
	Amount              Amount               `json:"amount"`
	IncomeAmount        *Amount              `json:"income_amount,omitempty"`
	Confirmation        *Confirmation        `json:"confirmation,omitempty"`
	CreatedAt           string               `json:"created_at"`
	CapturedAt          string               `json:"captured_at,omitempty"`
	ExpiresAt           string               `json:"expires_at,omitempty"`
	Description         string               `json:"description,omitempty"`
	Metadata            map[string]string    `json:"metadata"`
	PaymentMethod       *PaymentMethod       `json:"payment_method,omitempty"`
	Recipient           Recipient            `json:"recipient"`
	Refundable          bool                 `json:"refundable"`
	Test                bool                 `json:"test"`
	CancellationDetails *CancellationDetails `json:"cancellation_details,omitempty"`

	returnURL string
	capture   bool
	expiresAt time.Time
}

type CreatePaymentRequest struct {
	Amount       *Amount           `json:"amount"`
	Capture      bool              `json:"capture"`
	Confirmation *Confirmation     `json:"confirmation"`
	Description  string            `json:"description"`
	Metadata     map[string]string `json:"metadata"`
}

type APIError struct {
	Type        string `json:"type"`
	ID          string `json:"id"`
	Code        string `json:"code"`
	Description string `json:"description,omitempty"`
	Parameter   string `json:"parameter,omitempty"`
	RetryAfter  int    `json:"retry_after,omitempty"`
}

const (
	StatusPending           = "pending"
	StatusWaitingForCapture = "waiting_for_capture"
	StatusSucceeded         = "succeeded"
	StatusCanceled          = "canceled"
)

func newPaymentID() string {
	b := randomBytes(10)
	return fmt.Sprintf("%x-000f-5000-9000-%x", b[:4], b[4:])
}

func newErrorID() string {
	b := randomBytes(16)
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

func timestamp(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

func (p *Payment) clone() Payment {
	c := *p
	if p.Confirmation != nil {
		confirmation := *p.Confirmation
		c.Confirmation = &confirmation
	}
	return c
}
