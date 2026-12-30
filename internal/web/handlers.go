package web

import (
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/O5ten/dinner-roulette/internal/store"
)

// slot is one day on the front page: a planned dinner, or a free weekday.
type slot struct {
	Date   string
	Dinner *store.Dinner
	Past   bool
	Today  bool
}

type yearStats struct {
	Year       int
	Dinners    int
	Adults     int
	Kids       int
	Households int
	Themes     int
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	today := s.today()
	year := today.Year()
	if y, err := strconv.Atoi(r.URL.Query().Get("ar")); err == nil && y > 2000 && y < 2200 {
		year = y
	}
	yStart := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	yEnd := time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)

	// Upcoming: the next N standing weekdays, and any one-off dinner in
	// between them (the Sunday seder).
	first := today
	for first.Weekday() != s.cfg.Day {
		first = first.AddDate(0, 0, 1)
	}
	last := first.AddDate(0, 0, 7*(s.cfg.Dinner.WeeksAhead-1))

	from, to := yStart, yEnd
	if today.Before(from) {
		from = today
	}
	if last.After(to) {
		to = last
	}
	dinners, err := s.st.Dinners(ctx, from.Format(store.DateLayout), to.Format(store.DateLayout))
	if err != nil {
		s.fail(w, err)
		return
	}

	mk := func(t time.Time) slot {
		d := t.Format(store.DateLayout)
		sl := slot{Date: d, Past: t.Before(today), Today: t.Equal(today)}
		if dn, ok := dinners[d]; ok {
			sl.Dinner = &dn
		}
		return sl
	}

	var upcoming []slot
	seen := map[string]bool{}
	for t := first; !t.After(last); t = t.AddDate(0, 0, 7) {
		upcoming = append(upcoming, mk(t))
		seen[t.Format(store.DateLayout)] = true
	}
	for d := range dinners {
		t, _ := parse(d)
		if !seen[d] && !t.Before(today) && !t.After(last) {
			upcoming = append(upcoming, mk(t))
		}
	}
	sort.Slice(upcoming, func(i, j int) bool { return upcoming[i].Date < upcoming[j].Date })

	// The year at a glance: every standing weekday, plus one-offs.
	var grid []slot
	st := yearStats{Year: year}
	met := map[int64]bool{}
	themes := map[int64]bool{}
	seen = map[string]bool{}
	for t := yStart; !t.After(yEnd); t = t.AddDate(0, 0, 1) {
		d := t.Format(store.DateLayout)
		_, has := dinners[d]
		if t.Weekday() == s.cfg.Day || has {
			grid = append(grid, mk(t))
			seen[d] = true
		}
		if dn, ok := dinners[d]; ok && dn.Status == "done" {
			st.Dinners++
			st.Adults += dn.Adults()
			st.Kids += dn.Kids()
			for _, h := range dn.Households {
				met[h.ID] = true
			}
			if dn.ThemeID > 0 {
				themes[dn.ThemeID] = true
			}
		}
	}
	st.Households, st.Themes = len(met), len(themes)

	hs, err := s.st.Households(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	// Longest since we saw them, never-seen first.
	sort.SliceStable(hs, func(i, j int) bool { return hs[i].LastSeen < hs[j].LastSeen })
	if len(hs) > 6 {
		hs = hs[:6]
	}

	s.render(w, r, "index", "", map[string]any{
		"Upcoming": upcoming, "Grid": grid, "Stats": st, "Overdue": hs,
		"Year": year, "Prev": year - 1, "Next": year + 1, "Time": s.cfg.Dinner.Time,
	})
}

// --------------------------------------------------------------- dinner ----

func (s *Server) gotoDinner(w http.ResponseWriter, r *http.Request) {
	d := r.URL.Query().Get("datum")
	if _, ok := parse(d); !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/middag/"+d, http.StatusSeeOther)
}

func (s *Server) dinnerPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	date, err := pathDate(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	d, err := s.st.Dinner(ctx, date)
	isNew := errors.Is(err, store.ErrNotFound)
	if err != nil && !isNew {
		s.fail(w, err)
		return
	}
	if isNew {
		d = store.Dinner{Date: date, Status: "idea"}
	}
	hs, err := s.st.Households(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	ts, err := s.st.Themes(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	var fun, stupid []store.Theme
	var titles []string
	for _, t := range ts {
		if t.Kind == "stupid" {
			stupid = append(stupid, t)
		} else {
			fun = append(fun, t)
		}
		titles = append(titles, t.Title)
	}
	restrictions, notes := d.Restrictions()
	s.render(w, r, "dinner", longDate(date), map[string]any{
		"Dinner": d, "New": isNew, "Households": hs, "Fun": fun, "Stupid": stupid,
		"Titles": titles, "Restrictions": restrictions, "Notes": notes,
		"Spun": r.URL.Query().Has("snurrat"), "Time": s.cfg.Dinner.Time,
	})
}

func (s *Server) saveDinner(w http.ResponseWriter, r *http.Request) {
	date, err := pathDate(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	status := r.FormValue("status")
	valid := false
	for _, st := range store.Statuses {
		valid = valid || st == status
	}
	if !valid {
		status = "idea"
	}
	themeID, _ := strconv.ParseInt(r.FormValue("theme"), 10, 64)
	var guests []int64
	for _, g := range r.Form["guest"] {
		if id, err := strconv.ParseInt(g, 10, 64); err == nil {
			guests = append(guests, id)
		}
	}
	d := store.Dinner{Date: date, ThemeID: themeID, Status: status,
		Menu: trimmed(r, "menu", 2000), Notes: trimmed(r, "notes", 2000)}
	if err := s.st.SaveDinner(r.Context(), d, guests); err != nil {
		s.fail(w, err)
		return
	}
	s.back(w, r, "/middag/"+date, "Sparat")
}

func (s *Server) spinDinner(w http.ResponseWriter, r *http.Request) {
	date, err := pathDate(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	kind := r.FormValue("kind")
	if kind != "fun" && kind != "stupid" {
		kind = ""
	}
	t, err := s.st.Spin(r.Context(), kind)
	if errors.Is(err, store.ErrNotFound) {
		s.back(w, r, "/middag/"+date, "Det finns inga teman att snurra på — lägg till några först")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := s.st.SetTheme(r.Context(), date, t.ID); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/middag/"+date+"?snurrat=1", http.StatusSeeOther)
}

func (s *Server) deleteDinner(w http.ResponseWriter, r *http.Request) {
	date, err := pathDate(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := s.st.DeleteDinner(r.Context(), date); err != nil && !errors.Is(err, store.ErrNotFound) {
		s.fail(w, err)
		return
	}
	s.back(w, r, "/", "Middagen "+shortDate(date)+" är borttagen")
}

// --------------------------------------------------------------- themes ----

func (s *Server) themesPage(w http.ResponseWriter, r *http.Request) {
	ts, err := s.st.Themes(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	filter := r.URL.Query().Get("typ")
	var shown []store.Theme
	unused := 0
	for _, t := range ts {
		if t.UsedOn == "" {
			unused++
		}
		if filter == "" || t.Kind == filter {
			shown = append(shown, t)
		}
	}
	s.render(w, r, "themes", "Teman", map[string]any{
		"Themes": shown, "Filter": filter, "Total": len(ts), "Unused": unused,
	})
}

func (s *Server) addTheme(w http.ResponseWriter, r *http.Request) {
	title := trimmed(r, "title", 120)
	if title == "" {
		s.back(w, r, "/teman", "Ett tema behöver en titel")
		return
	}
	kind := r.FormValue("kind")
	if kind != "stupid" {
		kind = "fun"
	}
	if _, err := s.st.AddTheme(r.Context(), store.Theme{Title: title, Description: trimmed(r, "description", 500), Kind: kind}); err != nil {
		s.fail(w, err)
		return
	}
	s.back(w, r, "/teman", "Lade till “"+title+"”")
}

func (s *Server) deleteTheme(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = s.st.DeleteTheme(r.Context(), id)
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.back(w, r, "/teman", "Temat är borttaget")
}

// ---------------------------------------------------------- households ----

func (s *Server) householdsPage(w http.ResponseWriter, r *http.Request) {
	hs, err := s.st.Households(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, r, "households", "Gäster", map[string]any{"Households": hs})
}

func (s *Server) addHousehold(w http.ResponseWriter, r *http.Request) {
	name := trimmed(r, "name", 120)
	if name == "" {
		s.back(w, r, "/gaster", "Ge hushållet ett namn")
		return
	}
	id, err := s.st.CreateHousehold(r.Context(), name, trimmed(r, "notes", 1000))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.back(w, r, "/gaster/"+strconv.FormatInt(id, 10), "Lägg till vilka som ingår")
}

func (s *Server) householdPage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.fail(w, err)
		return
	}
	h, err := s.st.Household(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, r, "household", h.Name, map[string]any{"Household": h})
}

func (s *Server) saveHousehold(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.fail(w, err)
		return
	}
	name := trimmed(r, "name", 120)
	if name == "" {
		s.back(w, r, r.URL.Path, "Namnet kan inte vara tomt")
		return
	}
	if err := s.st.UpdateHousehold(r.Context(), id, name, trimmed(r, "notes", 1000)); err != nil {
		s.fail(w, err)
		return
	}
	s.back(w, r, r.URL.Path, "Sparat")
}

func (s *Server) deleteHousehold(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = s.st.DeleteHousehold(r.Context(), id)
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.back(w, r, "/gaster", "Hushållet är borttaget")
}

func personFrom(r *http.Request, householdID int64) store.Person {
	r.ParseForm()
	return store.Person{
		HouseholdID: householdID,
		Name:        trimmed(r, "name", 80),
		Kid:         r.FormValue("kid") == "on",
		Diet:        r.Form["diet"],
		DietNote:    trimmed(r, "diet_note", 300),
	}
}

func (s *Server) addPerson(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.fail(w, err)
		return
	}
	to := "/gaster/" + r.PathValue("id")
	p := personFrom(r, id)
	if p.Name == "" {
		s.back(w, r, to, "Personen behöver ett namn")
		return
	}
	if _, err := s.st.AddPerson(r.Context(), p); err != nil {
		s.fail(w, err)
		return
	}
	s.back(w, r, to, "Lade till "+p.Name)
}

func (s *Server) savePerson(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.fail(w, err)
		return
	}
	pid, err := pathID(r, "pid")
	if err != nil {
		s.fail(w, err)
		return
	}
	to := "/gaster/" + r.PathValue("id")
	p := personFrom(r, id)
	p.ID = pid
	if p.Name == "" {
		s.back(w, r, to, "Personen behöver ett namn")
		return
	}
	if err := s.st.UpdatePerson(r.Context(), p); err != nil {
		s.fail(w, err)
		return
	}
	s.back(w, r, to, "Sparade "+p.Name)
}

func (s *Server) deletePerson(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.fail(w, err)
		return
	}
	pid, err := pathID(r, "pid")
	if err == nil {
		err = s.st.DeletePerson(r.Context(), id, pid)
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.back(w, r, "/gaster/"+r.PathValue("id"), "Borttagen")
}
