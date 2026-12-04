package lighthouse

import (
	"context"
	"errors"
	"testing"

	core "github.com/ozkanozcan/ozsuite-go/lighthouse"
)

type gateUser struct{ ID int }

func TestGateRunsPoliciesByAbility(t *testing.T) {
	p := New(
		Policy("update", func(_ context.Context, user *gateUser, c core.GateCheck) (bool, error) {
			return user.ID == 1 && c.Model == "Post", nil
		}),
		Policy("explode", func(context.Context, *gateUser, core.GateCheck) (bool, error) {
			return false, errors.New("boom")
		}),
	)
	gate := p.gate()
	ctx := context.Background()
	check := func(user any, ability, model string) (bool, error) {
		return gate.Check(ctx, core.GateCheck{Ability: ability, Model: model, User: user})
	}

	if ok, err := check(&gateUser{ID: 1}, "update", "Post"); !ok || err != nil {
		t.Fatalf("the owner must be allowed, got %v %v", ok, err)
	}
	if ok, _ := check(&gateUser{ID: 1}, "update", "User"); ok {
		t.Fatal("the check carries the model type")
	}
	if ok, _ := check(&gateUser{ID: 2}, "update", "Post"); ok {
		t.Fatal("another user must be denied")
	}
	if ok, _ := check(nil, "update", "Post"); ok {
		t.Fatal("guests are denied before the policy runs")
	}
	if ok, _ := check(&User{ID: "1"}, "update", "Post"); ok {
		t.Fatal("a user of another type is denied")
	}
	if ok, _ := check(&gateUser{ID: 1}, "unknown", "Post"); ok {
		t.Fatal("an ability without a policy is denied")
	}
	if _, err := check(&gateUser{ID: 1}, "explode", ""); err == nil {
		t.Fatal("a policy error must be returned")
	}
}
