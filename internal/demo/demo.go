// Package demo fills an empty database: the starter themes always, and in
// demo mode a made-up circle of friends and a year already under way, so
// there is something to click on.
package demo

import (
	"context"
	"time"

	"github.com/O5ten/dinner-roulette/internal/store"
	"github.com/O5ten/dinner-roulette/internal/themes"
)

// SeedThemes adds the starter themes if there are no themes at all.
func SeedThemes(ctx context.Context, st *store.Store) (int, error) {
	existing, err := st.Themes(ctx)
	if err != nil || len(existing) > 0 {
		return 0, err
	}
	for _, t := range themes.Starter {
		if _, err := st.AddTheme(ctx, store.Theme{Title: t.Title, Description: t.Description, Kind: t.Kind}); err != nil {
			return 0, err
		}
	}
	return len(themes.Starter), nil
}

type person struct {
	name string
	kid  bool
	diet []string
	note string
}

var circle = []struct {
	name   string
	notes  string
	people []person
}{
	{"Familjen Lind", "Bor på andra sidan parken. Tar alltid med efterrätt.", []person{
		{"Anna", false, nil, ""},
		{"Jonas", false, []string{"vegetarian"}, ""},
		{"Majken", true, []string{"nuts"}, "Allergisk, har EpiPen i väskan"},
	}},
	{"Sara & Ali", "", []person{
		{"Sara", false, []string{"gluten"}, "Celiaki — även spår"},
		{"Ali", false, []string{"pork", "alcohol"}, ""},
	}},
	{"Grannarna på trean", "Nyinflyttade i oktober.", []person{
		{"Pelle", false, nil, ""},
		{"Lisa", false, []string{"lactose"}, ""},
		{"Otto", true, nil, "Äter bara pasta just nu"},
		{"Ebba", true, nil, ""},
	}},
	{"Kollegan Henrik", "Singel, bra på att diska.", []person{
		{"Henrik", false, []string{"shellfish"}, ""},
	}},
	{"Moster Karin", "", []person{
		{"Karin", false, []string{"vegan"}, ""},
		{"Bosse", false, nil, "Hatar koriander"},
	}},
	{"Familjen Nyström", "Från förskolan.", []person{
		{"Emma", false, nil, ""},
		{"Daniel", false, nil, ""},
		{"Vera", true, []string{"egg"}, ""},
	}},
	{"Studiekamraterna", "Har lovat att komma i fem år.", []person{
		{"Tove", false, []string{"pescetarian"}, ""},
		{"Rasmus", false, []string{"peanuts"}, "Svår allergi, inga spår"},
	}},
}

// Seed builds the demo world around now: forty weeks of dinners behind us, a
// few skipped or cancelled, and the next weeks half-planned.
func Seed(ctx context.Context, st *store.Store, now time.Time, day time.Weekday) error {
	if _, err := SeedThemes(ctx, st); err != nil {
		return err
	}
	var ids []int64
	for _, h := range circle {
		id, err := st.CreateHousehold(ctx, h.name, h.notes)
		if err != nil {
			return err
		}
		ids = append(ids, id)
		for _, p := range h.people {
			if _, err := st.AddPerson(ctx, store.Person{HouseholdID: id, Name: p.name, Kid: p.kid, Diet: p.diet, DietNote: p.note}); err != nil {
				return err
			}
		}
	}
	ts, err := st.Themes(ctx)
	if err != nil {
		return err
	}

	// The weekday on or after today.
	next := now
	for next.Weekday() != day {
		next = next.AddDate(0, 0, 1)
	}
	date := func(weeks int) string { return next.AddDate(0, 0, 7*weeks).Format(store.DateLayout) }

	type entry struct {
		weeks  int
		theme  int // index into ts, -1 for none
		status string
		guests []int
		menu   string
	}
	// A long run of past Saturdays, mostly eaten, a few skipped (travel) or
	// cancelled (sick kids), rotating through the circle. The last household
	// is never invited, so "längesen sist" has someone to nag about.
	var plan []entry
	menus := []string{"Kycklingshawarma", "Gochujang-kakor till kaffet", "Lasagne", "Fiskgryta", "Pad thai", "Pannkakstårta", ""}
	invite := len(ids) - 1
	for w, k := -40, 0; w <= -1; w++ {
		switch {
		case w%9 == 0:
			continue // away that weekend
		case w%13 == 0:
			plan = append(plan, entry{w, -1, "cancelled", []int{(k + 2) % invite}, ""})
			continue
		}
		g := []int{k % invite}
		if k%2 == 0 {
			g = append(g, (k+3)%invite)
		}
		theme := -1 // not every dinner needs a theme
		if k%2 == 0 {
			theme = (k * 7) % len(ts)
		}
		plan = append(plan, entry{w, theme, "done", g, menus[k%len(menus)]})
		k++
	}
	plan = append(plan,
		entry{0, len(ts) - 3, "confirmed", []int{1, 5}, "Alla tar med ett recept"},
		entry{1, len(ts) - 5, "invited", []int{2, 3}, ""},
		entry{2, -1, "idea", []int{0}, ""},
		entry{4, -1, "idea", nil, ""},
	)
	for _, p := range plan {
		d := store.Dinner{Date: date(p.weeks), Status: p.status, Menu: p.menu}
		if p.theme >= 0 && p.theme < len(ts) {
			d.ThemeID = ts[p.theme].ID
		}
		var guests []int64
		for _, g := range p.guests {
			guests = append(guests, ids[g])
		}
		if err := st.SaveDinner(ctx, d, guests); err != nil {
			return err
		}
	}
	return nil
}
