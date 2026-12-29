package order

import "testing"

func TestTransitions(t *testing.T) {
	allowed := map[[2]Status]bool{
		{Requested, Matched}: true, {Requested, Cancelled}: true,
		{Matched, PickedUp}: true, {Matched, Cancelled}: true,
		{PickedUp, Completed}: true,
	}
	states := []Status{Requested, Matched, PickedUp, Completed, Cancelled}
	for _, from := range states {
		for _, to := range states {
			if from.Allows(to) != allowed[[2]Status{from, to}] {
				t.Errorf("unexpected rule %s -> %s", from, to)
			}
		}
	}
}
