package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func open(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestDinnerGathersRestrictions(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	a, _ := st.CreateHousehold(ctx, "A", "")
	b, _ := st.CreateHousehold(ctx, "B", "")
	st.AddPerson(ctx, Person{HouseholdID: a, Name: "Anna", Diet: []string{"nuts", "gluten", "bogus"}})
	st.AddPerson(ctx, Person{HouseholdID: a, Name: "Kid", Kid: true, Diet: []string{"nuts"}})
	st.AddPerson(ctx, Person{HouseholdID: b, Name: "Bo", DietNote: "hatar koriander"})

	if err := st.SaveDinner(ctx, Dinner{Date: "2027-01-02", Status: "invited"}, []int64{a, b}); err != nil {
		t.Fatal(err)
	}
	d, err := st.Dinner(ctx, "2027-01-02")
	if err != nil {
		t.Fatal(err)
	}
	if d.Adults() != 2 || d.Kids() != 1 {
		t.Fatalf("headcount = %d adults, %d kids", d.Adults(), d.Kids())
	}
	rs, notes := d.Restrictions()
	if len(rs) != 2 || rs[0].Diet.Key != "nuts" || len(rs[0].People) != 2 {
		t.Fatalf("restrictions = %+v; want nuts (2 people) first, unknown tag dropped", rs)
	}
	if len(notes) != 1 || notes[0].Person != "Bo" {
		t.Fatalf("notes = %+v", notes)
	}

	// Saving again replaces the guest list rather than adding to it.
	if err := st.SaveDinner(ctx, Dinner{Date: "2027-01-02"}, []int64{b}); err != nil {
		t.Fatal(err)
	}
	d, _ = st.Dinner(ctx, "2027-01-02")
	if len(d.Households) != 1 || d.Households[0].Name != "B" {
		t.Fatalf("guests after resave = %+v", d.Households)
	}
}

func TestSpinPrefersUnusedThemes(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	if _, err := st.Spin(ctx, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("spin on nothing: %v", err)
	}
	used, _ := st.AddTheme(ctx, Theme{Title: "Used", Kind: "fun"})
	fresh, _ := st.AddTheme(ctx, Theme{Title: "Fresh", Kind: "fun"})
	dumb, _ := st.AddTheme(ctx, Theme{Title: "Dumb", Kind: "stupid"})
	if err := st.SetTheme(ctx, "2026-06-06", used); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		got, err := st.Spin(ctx, "fun")
		if err != nil {
			t.Fatal(err)
		}
		if got.ID != fresh {
			t.Fatalf("spin picked %q; want the unused fun theme", got.Title)
		}
	}
	if got, _ := st.Spin(ctx, "stupid"); got.ID != dumb {
		t.Fatalf("stupid spin picked %q", got.Title)
	}
	// Once all are used, it falls back to any of the kind.
	st.SetTheme(ctx, "2026-06-13", fresh)
	if _, err := st.Spin(ctx, "fun"); err != nil {
		t.Fatalf("spin with every theme used: %v", err)
	}
}

func TestDeleteHouseholdRemovesItFromDinners(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	a, _ := st.CreateHousehold(ctx, "A", "")
	st.SaveDinner(ctx, Dinner{Date: "2026-05-02", Status: "done"}, []int64{a})
	if err := st.DeleteHousehold(ctx, a); err != nil {
		t.Fatal(err)
	}
	d, err := st.Dinner(ctx, "2026-05-02")
	if err != nil || len(d.Households) != 0 {
		t.Fatalf("dinner after delete: %+v, %v", d, err)
	}
	if err := st.DeleteHousehold(ctx, a); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

func TestRejectsBadDates(t *testing.T) {
	st := open(t)
	if err := st.SaveDinner(context.Background(), Dinner{Date: "../etc"}, nil); err == nil {
		t.Fatal("a bad date was accepted")
	}
}
