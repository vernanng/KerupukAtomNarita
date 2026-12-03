package xendit

import (
	"context"
	"net/url"
)

type Refund struct {
	ID         string `json:"refund_id"`
	Reference  string `json:"reference_id"`
	BusinessID string `json:"business_id"`
	PaymentID  string `json:"payment_id"`
	Status     string `json:"status"`
	Amount     int64  `json:"amount"`
	Currency   string `json:"currency"`
}

func (c Client) FullRefund(ctx context.Context, reference, paymentID string, amount int64) (Refund, error) {
	var refund Refund
	err := c.do(ctx, "POST", "/v3/refunds", "2024-11-11", map[string]any{"reference_id": reference, "payment_id": paymentID, "amount": amount, "currency": "IDR", "reason": "REQUESTED_BY_CUSTOMER"}, &refund)
	return refund, err
}

func (c Client) RefundsForPayment(ctx context.Context, paymentID string) ([]Refund, error) {
	var refunds []Refund
	err := c.do(ctx, "GET", "/v3/refunds?payment_id="+url.QueryEscape(paymentID), "2024-11-11", nil, &refunds)
	return refunds, err
}
