package clinic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"lab4/internal/load"
)

type paymentRequest struct {
	AppointmentID string `json:"appointment_id"`
}

type paymentStarted struct {
	ID              string `json:"id"`
	ConfirmationURL string `json:"confirmation_url"`
}

func (c *Client) Pay(ctx context.Context, appointmentID string) paymentStarted {
	status, body := c.send(ctx, call{operation: Pay, method: http.MethodPost, path: "/api/payments",
		body: paymentRequest{AppointmentID: appointmentID}, expect: []int{http.StatusCreated}})
	var started paymentStarted
	if status == http.StatusCreated {
		_ = json.Unmarshal(body, &started)
	}
	return started
}

func (c *Client) PaymentStatus(ctx context.Context, paymentID string) bool {
	path := "/api/payments/" + paymentID + "/refresh"
	return c.succeeded(ctx, call{operation: PaymentStatus, method: http.MethodPost, path: path, expect: []int{http.StatusOK}})
}

func (c *Client) Checkout(ctx context.Context, confirmationURL string) {
	form := url.Values{"action": {"pay"}, "card": {"5555555555554477"}}
	rq, err := http.NewRequestWithContext(ctx, http.MethodPost, confirmationURL, strings.NewReader(form.Encode()))
	if err != nil {
		return
	}
	rq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := c.provider.Do(rq)
	if err == nil {
		response.Body.Close()
	}
}

func (p *Patient) pay(vu *load.VU, appointmentID string) bool {
	ctx := vu.Context()
	if p.mistaken(vu, Pay) {
		return p.think(vu)
	}
	started := p.api.Pay(ctx, appointmentID)
	if started.ID == "" {
		return p.think(vu)
	}
	if !p.think(vu) {
		return false
	}
	p.api.Checkout(ctx, started.ConfirmationURL)
	p.step(vu, PaymentStatus, func() bool { return p.api.PaymentStatus(ctx, started.ID) })
	return p.think(vu)
}
