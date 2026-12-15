package domain

import "testing"

func TestFavoriteTransitions(t *testing.T) {
	for _, x := range []struct {
		from, to      string
		before, after int
		want          string
	}{
		{"FULL", "FULL", 0, 0, ""}, {"FULL", "OPEN", 0, 1, "FAVORITE_OPEN"}, {"PAUSED", "OPEN", 2, 2, "FAVORITE_OPEN"},
		{"OPEN", "OPEN", 2, 1, "FAVORITE_LOW"}, {"OPEN", "OPEN", 1, 1, ""}, {"OPEN", "PAUSED", 2, 1, ""},
	} {
		f := Favorite{LastState: x.from, LastRemaining: x.before, FavoriteSettings: FavoriteSettings{OpenEnabled: true, LowEnabled: true}}
		if got := f.CapacityEvent(x.to, x.after); got != x.want {
			t.Errorf("%+v returned %q", x, got)
		}
	}
}
func TestSubscriptionConditions(t *testing.T) {
	for _, x := range []FilterFields{{}, {Keyword: "   "}, {CampusID: 12}, {CityID: 1, SchoolID: 2}, {TimeFilter: "later"}} {
		if x.Normalize() == nil {
			t.Fatalf("invalid filter accepted: %+v", x)
		}
	}
	f := FilterFields{Keyword: "  羽毛球  ", CityID: 42, TimeFilter: "week"}
	if f.Normalize() != nil || f.Keyword != "羽毛球" {
		t.Fatal("keyword normalization")
	}
}
