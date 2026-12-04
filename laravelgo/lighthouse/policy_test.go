package lighthouse_test

import (
	"context"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/lighthouse"
	core "github.com/ozkanozcan/ozsuite-go/lighthouse"
)

// policyOption registers the viewSecret ability: only the user with id 1 may.
func policyOption() lighthouse.Option {
	return lighthouse.Policy("viewSecret", func(_ context.Context, user *testUser, _ core.GateCheck) (bool, error) {
		return user.ID == 1, nil
	})
}
