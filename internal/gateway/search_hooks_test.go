package gateway

import (
	"reflect"
	"testing"

	wsearch "github.com/istoo/owl/internal/search"
)

// TestSearchSpentIsTheGatewaysSpentModel holds the registration to the one
// implementation: the pick asks whether a model is out of its allowance,
// and the answer is this gateway's spentModel, not a copy that can drift
// from the routing state it reads.
func TestSearchSpentIsTheGatewaysSpentModel(t *testing.T) {
	if wsearch.Spent == nil {
		t.Fatal("search.Spent is not registered by the gateway's init")
	}
	if reflect.ValueOf(wsearch.Spent).Pointer() != reflect.ValueOf(spentModelOf).Pointer() {
		t.Fatal("search.Spent is not the gateway's spentModelOf")
	}
}
