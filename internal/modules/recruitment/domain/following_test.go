package domain

import "testing"

func TestMinuteFilters(t *testing.T) {
	const day = "2028-02-29"
	for _, f := range []FilterFields{
		{TimeFilter: day, StartAfter: "24:00"}, {TimeFilter: day, StartAfter: "15:60"},
		{TimeFilter: day, StartAfter: "9:00"}, {TimeFilter: day, StartAfter: "15:00", Evening: true},
		{StartAfter: "15:00"}, {TimeFilter: "today", StartAfter: "15:00"},
		{TimeFilter: "2027-02-29", StartAfter: "15:00"},
	} {
		if f.Normalize() == nil {
			t.Errorf("accepted invalid filter %+v", f)
		}
	}
	key := func(clock string, evening bool) string {
		f := FilterFields{TimeFilter: day, StartAfter: clock, Evening: evening}
		if err := f.Normalize(); err != nil {
			t.Fatal(err)
		}
		b, err := f.SubscriptionKey(2)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if key("00:00", false) != key("", false) || key("18:00", false) != key("", true) || key("15:07", false) == key("15:08", false) {
		t.Fatal("incorrect minute equivalence")
	}
}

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

func TestEveningRequiresScheduledTime(t *testing.T) {
	f := FilterFields{TimeFilter: "undated", Evening: true}
	if f.Normalize() == nil {
		t.Fatal("undated activities cannot be filtered by evening")
	}
	for _, f := range []FilterFields{{TimeFilter: "undated"}, {Evening: true}, {TimeFilter: "today", Evening: true}} {
		if err := f.Normalize(); err != nil {
			t.Errorf("valid time filter rejected: %+v: %v", f, err)
		}
	}
}

func TestSubscriptionKeyCompatibility(t *testing.T) {
	// These v1 payloads are the bytes stored as HMACs before the new fields existed.
	for _, tt := range []struct {
		filter FilterFields
		want   string
	}{
		{FilterFields{Keyword: "B  a B", SchoolID: 42, CampusID: 47, Category: "SPORT", TimeFilter: "week", LocationType: "OFFLINE", JoinMode: "DIRECT", IncludeFull: true},
			`{"school_id":"42","campus_id":"47","category":"SPORT","q":"b  a b","time":"week","location_type":"OFFLINE","join_mode":"DIRECT","include_full":true}`},
		{FilterFields{CityID: 9},
			`{"city_id":"9","category":"","q":"","time":"","location_type":"","join_mode":"","include_full":false}`},
	} {
		got, err := tt.filter.SubscriptionKey(1)
		if err != nil || string(got) != tt.want {
			t.Errorf("legacy key changed: got %s (%v), want %s", got, err, tt.want)
		}
	}
	for _, keyword := range []string{"B　a B", "a b"} {
		f := FilterFields{Keyword: keyword, Evening: true, FeeType: "AA"}
		key, err := f.SubscriptionKey(2)
		if err != nil || string(key) != `[2,{"evening":true,"fee_type":"AA","category":"","q":"a b","time":"","location_type":"","join_mode":"","include_full":false}]` || f.Keyword != keyword {
			t.Fatalf("invalid v2 key %s (%v), displayed keyword %q", key, err, f.Keyword)
		}
	}
}
