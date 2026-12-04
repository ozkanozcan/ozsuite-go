package molliletest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/mollie/molliletest"
)

func TestTheMockAnswersFromTheQueueAndRecords(t *testing.T) {
	mock := molliletest.New()
	mock.AddResponse(map[string]any{"resource": "payment", "id": "tr_1", "status": "paid"}, 200)
	mock.AddEmptyResponse(204)
	mock.AddError(errors.New("down"))

	c, err := mock.Client()
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.GetPayment(context.Background(), "tr_1")
	if err != nil || !p.IsPaid() {
		t.Fatalf("payment = %+v, %v", p, err)
	}
	mock.AssertSent(t, "GET", "/v2/payments/tr_1")
	if err := c.CancelRefund(context.Background(), "tr_1", "re_1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetCustomer(context.Background(), "cst_1"); err == nil {
		t.Error("the queued error must surface")
	}
	mock.AssertSentCount(t, 3)
	if mock.Remaining() != 0 || mock.LastRequest().Path() != "/v2/customers/cst_1" {
		t.Error("history")
	}
	if _, err := c.GetCustomer(context.Background(), "cst_2"); err == nil {
		t.Error("an empty queue must fail")
	}
}
