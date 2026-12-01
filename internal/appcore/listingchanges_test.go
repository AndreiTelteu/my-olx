package appcore

// Tests of the ChangeHistory grouping: consecutive snapshots paired and
// reduced to the price/title/description rows, one group per observation
// moment, oldest first; a numeric-only id is resolved through the local
// favorites (same rule as PriceHistory).

import "testing"

func TestChangeHistoryGroupsConsecutiveChanges(t *testing.T) {
	dir := t.TempDir()
	s := NewAccountService(nil, nil, NewLocalFavorites(dir), dir)
	defer s.Stop()

	if ok, err := s.history.Record(historyDetail("IDa1b2c", 42, 1200)); err != nil || !ok {
		t.Fatalf("first record: ok=%v err=%v", ok, err)
	}
	d := historyDetail("IDa1b2c", 42, 1100)
	d.PriceDisplay = "1 100 lei"
	if ok, err := s.history.Record(d); err != nil || !ok {
		t.Fatalf("price change: ok=%v err=%v", ok, err)
	}
	d2 := historyDetail("IDa1b2c", 42, 1100)
	d2.PriceDisplay = "1 100 lei"
	d2.Title = "SSD test revizuit"
	if ok, err := s.history.Record(d2); err != nil || !ok {
		t.Fatalf("title change: ok=%v err=%v", ok, err)
	}

	del := s.ChangeHistory("IDa1b2c")
	if len(del.Groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(del.Groups))
	}
	g0, g1 := del.Groups[0], del.Groups[1]
	if len(g0.Changes) != 1 || g0.Changes[0].Field != FieldPrice {
		t.Fatalf("group 0 = %+v, want one price row", g0.Changes)
	}
	if g0.Changes[0].OldValue != "1 200 lei" || g0.Changes[0].NewValue != "1 100 lei" {
		t.Fatalf("price row = %+v", g0.Changes[0])
	}
	if g0.Changes[0].OldPrice != 1200 || g0.Changes[0].NewPrice != 1100 {
		t.Fatalf("price numerics = %+v", g0.Changes[0])
	}
	if len(g1.Changes) != 1 || g1.Changes[0].Field != FieldTitle {
		t.Fatalf("group 1 = %+v, want one title row", g1.Changes)
	}
	if g1.Changes[0].OldValue != "SSD test" || g1.Changes[0].NewValue != "SSD test revizuit" {
		t.Fatalf("title row = %+v", g1.Changes[0])
	}
	// Groups are stamped with the newer snapshot's moment, and the
	// second observation happened after the first.
	if g0.At.IsZero() || g1.At.IsZero() || !g1.At.After(g0.At) {
		t.Fatalf("group moments wrong: g0=%v g1=%v", g0.At, g1.At)
	}
}

func TestChangeHistoryMultipleFieldsOneMoment(t *testing.T) {
	dir := t.TempDir()
	s := NewAccountService(nil, nil, NewLocalFavorites(dir), dir)
	defer s.Stop()

	if ok, err := s.history.Record(historyDetail("IDa1b2c", 42, 1200)); err != nil || !ok {
		t.Fatalf("first record: ok=%v err=%v", ok, err)
	}
	d := historyDetail("IDa1b2c", 42, 950)
	d.PriceDisplay = "950 lei"
	d.Title = "SSD revizuit"
	d.Description = "Descriere revizuită."
	if ok, err := s.history.Record(d); err != nil || !ok {
		t.Fatalf("combined change: ok=%v err=%v", ok, err)
	}

	del := s.ChangeHistory("IDa1b2c")
	if len(del.Groups) != 1 {
		t.Fatalf("groups = %d, want 1", len(del.Groups))
	}
	if len(del.Groups[0].Changes) != 3 {
		t.Fatalf("rows = %d, want 3 (price, title, description)", len(del.Groups[0].Changes))
	}
	want := []ChangeField{FieldPrice, FieldTitle, FieldDescription}
	for i, f := range want {
		if del.Groups[0].Changes[i].Field != f {
			t.Fatalf("row %d field = %q, want %q", i, del.Groups[0].Changes[i].Field, f)
		}
	}
}

func TestChangeHistoryNumericOnlyID(t *testing.T) {
	dir := t.TempDir()
	s := NewAccountService(nil, nil, NewLocalFavorites(dir), dir)
	defer s.Stop()

	if err := s.locals.Add(historyDetail("IDa1b2c", 42, 1200).ListingSummary); err != nil {
		t.Fatalf("local favorite: err=%v", err)
	}
	if ok, err := s.history.Record(historyDetail("IDa1b2c", 42, 1200)); err != nil || !ok {
		t.Fatalf("first record: ok=%v err=%v", ok, err)
	}
	d := historyDetail("IDa1b2c", 42, 1100)
	d.PriceDisplay = "1 100 lei"
	if ok, err := s.history.Record(d); err != nil || !ok {
		t.Fatalf("price change: ok=%v err=%v", ok, err)
	}

	if del := s.ChangeHistory("42"); len(del.Groups) != 1 {
		t.Fatalf("numeric-only id resolved groups = %d, want 1", len(del.Groups))
	}
}

func TestChangeHistoryEmptyWhenNothingRecorded(t *testing.T) {
	dir := t.TempDir()
	s := NewAccountService(nil, nil, NewLocalFavorites(dir), dir)
	defer s.Stop()

	if del := s.ChangeHistory("IDmissing"); len(del.Groups) != 0 {
		t.Fatalf("unknown ad must deliver no groups, got %d", len(del.Groups))
	}
}
