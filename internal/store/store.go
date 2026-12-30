// Package store keeps everything in one SQLite file: the households we eat
// with, the people in them and what they cannot eat, the theme ideas, and the
// dinners themselves.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a row asked for by id does not exist.
var ErrNotFound = errors.New("not found")

// Date layout used for dinner dates everywhere: in the database, in URLs and
// in forms.
const DateLayout = "2006-01-02"

type Store struct{ db *sql.DB }

const schema = `
CREATE TABLE IF NOT EXISTS households (
	id         INTEGER PRIMARY KEY,
	name       TEXT NOT NULL,
	notes      TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS people (
	id           INTEGER PRIMARY KEY,
	household_id INTEGER NOT NULL REFERENCES households(id) ON DELETE CASCADE,
	name         TEXT NOT NULL,
	kid          INTEGER NOT NULL DEFAULT 0,
	diet         TEXT NOT NULL DEFAULT '',  -- comma-separated tags, see Diets
	diet_note    TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS themes (
	id          INTEGER PRIMARY KEY,
	title       TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	kind        TEXT NOT NULL CHECK (kind IN ('fun','stupid')),
	created_at  TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS dinners (
	date     TEXT PRIMARY KEY,           -- YYYY-MM-DD
	theme_id INTEGER REFERENCES themes(id) ON DELETE SET NULL,
	menu     TEXT NOT NULL DEFAULT '',
	notes    TEXT NOT NULL DEFAULT '',
	status   TEXT NOT NULL DEFAULT 'idea' CHECK (status IN ('idea','invited','confirmed','done','cancelled'))
);
CREATE TABLE IF NOT EXISTS dinner_guests (
	date         TEXT NOT NULL REFERENCES dinners(date) ON DELETE CASCADE,
	household_id INTEGER NOT NULL REFERENCES households(id) ON DELETE CASCADE,
	PRIMARY KEY (date, household_id)
);
`

// Open opens (and if needed creates) the database at path.
func Open(path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// ---------------------------------------------------------------- diets ----

// Diet is one dietary restriction a person can carry.
type Diet struct {
	Key   string
	Label string
	Short string // for the compact summary on a dinner
}

// Diets is the fixed list offered as checkboxes. Anything else goes in the
// free-text note.
var Diets = []Diet{
	{"vegetarian", "Vegetarian", "veg"},
	{"vegan", "Vegan", "vegan"},
	{"pescetarian", "Pescetarian", "fisk ok"},
	{"gluten", "Glutenfri", "gluten"},
	{"lactose", "Laktosfri", "laktos"},
	{"dairy", "Mjölkproteinfri", "mjölkprotein"},
	{"nuts", "Nötallergi", "nötter"},
	{"peanuts", "Jordnötsallergi", "jordnötter"},
	{"shellfish", "Skaldjursallergi", "skaldjur"},
	{"fish", "Fiskallergi", "fisk"},
	{"egg", "Äggallergi", "ägg"},
	{"pork", "Inget fläsk", "fläsk"},
	{"alcohol", "Ingen alkohol", "alkohol"},
}

func dietByKey(k string) (Diet, bool) {
	for _, d := range Diets {
		if d.Key == k {
			return d, true
		}
	}
	return Diet{}, false
}

// CleanDiet keeps only known tags, in the canonical order, without repeats.
func CleanDiet(tags []string) []string {
	want := map[string]bool{}
	for _, t := range tags {
		want[strings.TrimSpace(t)] = true
	}
	var out []string
	for _, d := range Diets {
		if want[d.Key] {
			out = append(out, d.Key)
		}
	}
	return out
}

// --------------------------------------------------------------- people ----

type Person struct {
	ID          int64
	HouseholdID int64
	Name        string
	Kid         bool
	Diet        []string
	DietNote    string
}

// HasDiet reports whether the person carries the tag; templates use it to
// tick checkboxes.
func (p Person) HasDiet(k string) bool {
	for _, d := range p.Diet {
		if d == k {
			return true
		}
	}
	return false
}

// DietLabels gives the human names of the tags.
func (p Person) DietLabels() []string {
	var out []string
	for _, k := range p.Diet {
		if d, ok := dietByKey(k); ok {
			out = append(out, d.Label)
		}
	}
	return out
}

type Household struct {
	ID        int64
	Name      string
	Notes     string
	People    []Person
	LastSeen  string // date of the latest non-cancelled dinner with them, "" if never
	TimesSeen int
}

func (h Household) Adults() int {
	n := 0
	for _, p := range h.People {
		if !p.Kid {
			n++
		}
	}
	return n
}

func (h Household) Kids() int { return len(h.People) - h.Adults() }

// HasRestrictions reports whether anybody in the household has a diet.
func (h Household) HasRestrictions() bool {
	for _, p := range h.People {
		if len(p.Diet) > 0 || p.DietNote != "" {
			return true
		}
	}
	return false
}

func (s *Store) CreateHousehold(ctx context.Context, name, notes string) (int64, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO households(name, notes) VALUES(?, ?)`, name, notes)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateHousehold(ctx context.Context, id int64, name, notes string) error {
	return one(s.db.ExecContext(ctx, `UPDATE households SET name = ?, notes = ? WHERE id = ?`, name, notes, id))
}

func (s *Store) DeleteHousehold(ctx context.Context, id int64) error {
	return one(s.db.ExecContext(ctx, `DELETE FROM households WHERE id = ?`, id))
}

func (s *Store) AddPerson(ctx context.Context, p Person) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO people(household_id, name, kid, diet, diet_note) VALUES(?, ?, ?, ?, ?)`,
		p.HouseholdID, p.Name, p.Kid, strings.Join(CleanDiet(p.Diet), ","), p.DietNote)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdatePerson(ctx context.Context, p Person) error {
	return one(s.db.ExecContext(ctx,
		`UPDATE people SET name = ?, kid = ?, diet = ?, diet_note = ? WHERE id = ? AND household_id = ?`,
		p.Name, p.Kid, strings.Join(CleanDiet(p.Diet), ","), p.DietNote, p.ID, p.HouseholdID))
}

func (s *Store) DeletePerson(ctx context.Context, householdID, id int64) error {
	return one(s.db.ExecContext(ctx, `DELETE FROM people WHERE id = ? AND household_id = ?`, id, householdID))
}

// Households lists every household with its people and when we last ate
// together, sorted by name.
func (s *Store) Households(ctx context.Context) ([]Household, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT h.id, h.name, h.notes,
		       COALESCE(MAX(CASE WHEN d.status != 'cancelled' AND d.date <= date('now') THEN d.date END), ''),
		       COUNT(CASE WHEN d.status != 'cancelled' AND d.date <= date('now') THEN 1 END)
		FROM households h
		LEFT JOIN dinner_guests g ON g.household_id = h.id
		LEFT JOIN dinners d ON d.date = g.date
		GROUP BY h.id
		ORDER BY h.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hs []Household
	idx := map[int64]int{}
	for rows.Next() {
		var h Household
		if err := rows.Scan(&h.ID, &h.Name, &h.Notes, &h.LastSeen, &h.TimesSeen); err != nil {
			return nil, err
		}
		idx[h.ID] = len(hs)
		hs = append(hs, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	people, err := s.people(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, p := range people {
		if i, ok := idx[p.HouseholdID]; ok {
			hs[i].People = append(hs[i].People, p)
		}
	}
	return hs, nil
}

func (s *Store) Household(ctx context.Context, id int64) (Household, error) {
	hs, err := s.Households(ctx)
	if err != nil {
		return Household{}, err
	}
	for _, h := range hs {
		if h.ID == id {
			return h, nil
		}
	}
	return Household{}, ErrNotFound
}

func (s *Store) people(ctx context.Context, where string, args ...any) ([]Person, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, household_id, name, kid, diet, diet_note FROM people `+where+` ORDER BY kid, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Person
	for rows.Next() {
		var p Person
		var diet string
		if err := rows.Scan(&p.ID, &p.HouseholdID, &p.Name, &p.Kid, &diet, &p.DietNote); err != nil {
			return nil, err
		}
		if diet != "" {
			p.Diet = strings.Split(diet, ",")
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// --------------------------------------------------------------- themes ----

type Theme struct {
	ID          int64
	Title       string
	Description string
	Kind        string // "fun" or "stupid"
	UsedOn      string // latest dinner date with this theme, "" if unused
}

func (s *Store) AddTheme(ctx context.Context, t Theme) (int64, error) {
	if t.Kind != "fun" && t.Kind != "stupid" {
		return 0, fmt.Errorf("unknown kind %q", t.Kind)
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO themes(title, description, kind) VALUES(?, ?, ?)`,
		t.Title, t.Description, t.Kind)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DeleteTheme(ctx context.Context, id int64) error {
	return one(s.db.ExecContext(ctx, `DELETE FROM themes WHERE id = ?`, id))
}

// Themes lists every theme, the unused first, then by title.
func (s *Store) Themes(ctx context.Context) ([]Theme, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.title, t.description, t.kind,
		       COALESCE(MAX(CASE WHEN d.status != 'cancelled' THEN d.date END), '') AS used_on
		FROM themes t LEFT JOIN dinners d ON d.theme_id = t.id
		GROUP BY t.id
		ORDER BY used_on != '', t.title COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Theme
	for rows.Next() {
		var t Theme
		if err := rows.Scan(&t.ID, &t.Title, &t.Description, &t.Kind, &t.UsedOn); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Spin picks a theme at random among those never used, of the given kind (""
// for any). When every theme has been used it falls back to all of them.
func (s *Store) Spin(ctx context.Context, kind string) (Theme, error) {
	all, err := s.Themes(ctx)
	if err != nil {
		return Theme{}, err
	}
	var fresh, any []Theme
	for _, t := range all {
		if kind != "" && t.Kind != kind {
			continue
		}
		any = append(any, t)
		if t.UsedOn == "" {
			fresh = append(fresh, t)
		}
	}
	pool := fresh
	if len(pool) == 0 {
		pool = any
	}
	if len(pool) == 0 {
		return Theme{}, ErrNotFound
	}
	return pool[rand.IntN(len(pool))], nil
}

// -------------------------------------------------------------- dinners ----

var Statuses = []string{"idea", "invited", "confirmed", "done", "cancelled"}

type Dinner struct {
	Date       string
	ThemeID    int64
	Theme      *Theme
	Menu       string
	Notes      string
	Status     string
	Households []Household
}

func (d Dinner) Time() time.Time {
	t, _ := time.Parse(DateLayout, d.Date)
	return t
}

func (d Dinner) Adults() (n int) {
	for _, h := range d.Households {
		n += h.Adults()
	}
	return
}

func (d Dinner) Kids() (n int) {
	for _, h := range d.Households {
		n += h.Kids()
	}
	return
}

// Restriction is one line of the "what can we not serve" summary.
type Restriction struct {
	Diet   Diet
	People []string
}

// Note is a free-text dietary note from one person.
type Note struct {
	Person string
	Text   string
}

// Restrictions gathers every guest's diet into one list, most-affected first,
// so the cook sees "nötter: Anna, Bo" rather than having to read every card.
func (d Dinner) Restrictions() ([]Restriction, []Note) {
	by := map[string][]string{}
	var notes []Note
	for _, h := range d.Households {
		for _, p := range h.People {
			for _, k := range p.Diet {
				by[k] = append(by[k], p.Name)
			}
			if p.DietNote != "" {
				notes = append(notes, Note{p.Name, p.DietNote})
			}
		}
	}
	var out []Restriction
	for _, diet := range Diets {
		if ps := by[diet.Key]; len(ps) > 0 {
			out = append(out, Restriction{diet, ps})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i].People) > len(out[j].People) })
	return out, notes
}

func (d Dinner) HasGuest(id int64) bool {
	for _, h := range d.Households {
		if h.ID == id {
			return true
		}
	}
	return false
}

// SaveDinner creates or replaces the dinner on d.Date, guests included.
func (s *Store) SaveDinner(ctx context.Context, d Dinner, guests []int64) error {
	if _, err := time.Parse(DateLayout, d.Date); err != nil {
		return fmt.Errorf("bad date %q", d.Date)
	}
	if d.Status == "" {
		d.Status = "idea"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var theme any
	if d.ThemeID > 0 {
		theme = d.ThemeID
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO dinners(date, theme_id, menu, notes, status) VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(date) DO UPDATE SET theme_id = excluded.theme_id, menu = excluded.menu,
		       notes = excluded.notes, status = excluded.status`,
		d.Date, theme, d.Menu, d.Notes, d.Status); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM dinner_guests WHERE date = ?`, d.Date); err != nil {
		return err
	}
	for _, g := range guests {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO dinner_guests(date, household_id) VALUES(?, ?)`, d.Date, g); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetTheme changes only the theme of a dinner, creating the dinner if needed.
func (s *Store) SetTheme(ctx context.Context, date string, themeID int64) error {
	if _, err := time.Parse(DateLayout, date); err != nil {
		return fmt.Errorf("bad date %q", date)
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO dinners(date, theme_id) VALUES(?, ?)
		ON CONFLICT(date) DO UPDATE SET theme_id = excluded.theme_id`, date, themeID)
	return err
}

func (s *Store) DeleteDinner(ctx context.Context, date string) error {
	return one(s.db.ExecContext(ctx, `DELETE FROM dinners WHERE date = ?`, date))
}

// Dinners returns every dinner between from and to (inclusive), keyed by date.
func (s *Store) Dinners(ctx context.Context, from, to string) (map[string]Dinner, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.date, COALESCE(d.theme_id, 0), d.menu, d.notes, d.status,
		       COALESCE(t.title, ''), COALESCE(t.description, ''), COALESCE(t.kind, '')
		FROM dinners d LEFT JOIN themes t ON t.id = d.theme_id
		WHERE d.date BETWEEN ? AND ?`, from, to)
	if err != nil {
		return nil, err
	}
	out := map[string]Dinner{}
	for rows.Next() {
		var d Dinner
		var t Theme
		if err := rows.Scan(&d.Date, &d.ThemeID, &d.Menu, &d.Notes, &d.Status,
			&t.Title, &t.Description, &t.Kind); err != nil {
			rows.Close()
			return nil, err
		}
		if d.ThemeID > 0 {
			t.ID = d.ThemeID
			d.Theme = &t
		}
		out[d.Date] = d
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	hs, err := s.Households(ctx)
	if err != nil {
		return nil, err
	}
	byID := map[int64]Household{}
	for _, h := range hs {
		byID[h.ID] = h
	}
	grows, err := s.db.QueryContext(ctx,
		`SELECT date, household_id FROM dinner_guests WHERE date BETWEEN ? AND ?`, from, to)
	if err != nil {
		return nil, err
	}
	defer grows.Close()
	for grows.Next() {
		var date string
		var id int64
		if err := grows.Scan(&date, &id); err != nil {
			return nil, err
		}
		d := out[date]
		d.Households = append(d.Households, byID[id])
		out[date] = d
	}
	for k, d := range out {
		sort.Slice(d.Households, func(i, j int) bool { return d.Households[i].Name < d.Households[j].Name })
		out[k] = d
	}
	return out, grows.Err()
}

// Dinner returns the dinner on date, or ErrNotFound.
func (s *Store) Dinner(ctx context.Context, date string) (Dinner, error) {
	m, err := s.Dinners(ctx, date, date)
	if err != nil {
		return Dinner{}, err
	}
	d, ok := m[date]
	if !ok {
		return Dinner{}, ErrNotFound
	}
	return d, nil
}

// Empty reports whether the database has never been used.
func (s *Store) Empty(ctx context.Context) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT (SELECT COUNT(*) FROM themes) + (SELECT COUNT(*) FROM households) + (SELECT COUNT(*) FROM dinners)`).Scan(&n)
	return n == 0, err
}

func one(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// DietShort is the compact list of restrictions for a card: "nötter", "gluten".
func (d Dinner) DietShort() []string {
	rs, notes := d.Restrictions()
	var out []string
	for _, r := range rs {
		out = append(out, r.Diet.Short)
	}
	if len(notes) > 0 {
		out = append(out, "+ anteckningar")
	}
	return out
}
