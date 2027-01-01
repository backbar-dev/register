package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/backbar-dev/circuit/ownership"
)

const (
	MaxAssets  = 400
	MaxLookups = 100
	PageSize   = 25
	maxRecords = 1000
)

var assetCode = regexp.MustCompile(`^SBSC-[A-Z0-9]{2,6}-[0-9]{3,6}$`)

type Asset struct {
	ID, Code, Name, CategoryID, LocationID, Condition, Notes string
	Category, Location                                       string
	Retired, OnLoan, Baseline, HasPhoto                      bool

	BaselineConditionAt string
	ConditionUpdated    bool
	Reserved            []Slot
	LastWork            time.Time
}

func (a Asset) Status() string {
	switch {
	case a.Retired:
		return "Retired"
	case a.OnLoan:
		return "On loan"
	case a.Condition == "Needs attention":
		return "Needs attention"
	default:
		return "Available"
	}
}

// AvailableForLoan excludes equipment already promised for a session.
// The same dinghy can still be booked for other times.
func (a Asset) AvailableForLoan() bool {
	return a.Status() == "Available" && len(a.Reserved) == 0
}

type Lookup struct {
	ID, Name string
	Baseline bool
}

type CatalogueScopes struct {
	Assets, Availability, EquipmentCondition, Categories, Locations ownership.Scope
	BaselineAssets, BaselineCategories, BaselineLocations           ownership.Scope
}

type Catalogue struct {
	Assets                []Asset
	Categories, Locations []Lookup
}

type LookupKind string

const (
	Category LookupKind = "categories"
	Location LookupKind = "locations"
)

func (k LookupKind) Baseline() string {
	if k == Category {
		return "baseline_categories"
	}
	return "baseline_locations"
}

type reader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func queryList[T any](ctx context.Context, db reader, query string, scan func(*sql.Rows) (T, error), args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		value, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, rows.Err()
}

func lookupRows(ctx context.Context, db reader, scope ownership.Scope, kind LookupKind, baseline bool) ([]Lookup, error) {
	table := string(kind)
	query := `SELECT id, name FROM categories WHERE `
	switch {
	case baseline && kind == Category:
		query = `SELECT id, name FROM baseline_categories WHERE `
	case baseline && kind == Location:
		query = `SELECT id, name FROM baseline_locations WHERE `
	case kind == Location:
		query = `SELECT id, name FROM locations WHERE `
	}
	if baseline {
		table = kind.Baseline()
	}
	cond, args, err := scope.Where(table)
	if err != nil {
		return nil, err
	}
	return queryList(ctx, db, query+cond+` ORDER BY name LIMIT ?`, func(rows *sql.Rows) (Lookup, error) {
		item := Lookup{Baseline: baseline}
		err := rows.Scan(&item.ID, &item.Name)
		return item, err
	}, append(args, MaxLookups+10)...)
}

const (
	baselineAssetSelect = `SELECT id, code, name, category_id, location_id, condition, notes, retired, 0,
        COALESCE((SELECT occurred_at FROM baseline_inspections WHERE asset_id = baseline_assets.id ORDER BY occurred_at DESC LIMIT 1), '')
        FROM baseline_assets WHERE `
	assetSelect = `SELECT id, code, name, category_id, location_id, condition, notes, retired, photo IS NOT NULL, '' FROM assets WHERE `
)

type scanner interface{ Scan(...any) error }

func readAsset(row scanner, baseline bool) (Asset, error) {
	a := Asset{Baseline: baseline}
	err := row.Scan(&a.ID, &a.Code, &a.Name, &a.CategoryID, &a.LocationID, &a.Condition, &a.Notes, &a.Retired, &a.HasPhoto, &a.BaselineConditionAt)
	a.LastWork = parseTime(a.BaselineConditionAt)
	return a, err
}

func (s *Store) Catalogue(ctx context.Context, scopes CatalogueScopes) (Catalogue, error) {
	var c Catalogue
	baseCond, baseArgs, err := scopes.BaselineAssets.Where("baseline_assets")
	if err != nil {
		return c, err
	}
	c.Assets, err = queryList(ctx, s.db, baselineAssetSelect+baseCond+` ORDER BY code LIMIT ?`, func(rows *sql.Rows) (Asset, error) {
		return readAsset(rows, true)
	}, append(baseArgs, MaxAssets)...)
	if err != nil {
		return c, err
	}
	c.Categories, err = lookupRows(ctx, s.db, scopes.BaselineCategories, Category, true)
	if err != nil {
		return c, err
	}
	c.Locations, err = lookupRows(ctx, s.db, scopes.BaselineLocations, Location, true)
	if err != nil {
		return c, err
	}
	assetCond, assetArgs, err := scopes.Assets.Where("assets")
	if err != nil {
		return c, err
	}
	availabilityCond, availabilityArgs, err := scopes.Availability.Where("availability")
	if err != nil {
		return c, err
	}
	conditionCond, conditionArgs, err := scopes.EquipmentCondition.Where("equipment_condition")
	if err != nil {
		return c, err
	}
	local, err := queryList(ctx, s.db, assetSelect+assetCond+` ORDER BY code LIMIT ?`, func(rows *sql.Rows) (Asset, error) {
		return readAsset(rows, false)
	}, append(assetArgs, MaxAssets+100)...)
	if err != nil {
		return c, err
	}
	byID := make(map[string]int, len(c.Assets))
	for i, a := range c.Assets {
		byID[a.ID] = i
	}
	for _, a := range local {
		if i, ok := byID[a.ID]; ok {
			c.Assets[i].Retired = a.Retired
		} else if a.Name != "" {
			c.Assets = append(c.Assets, a)
		}
	}

	onLoan, err := queryList(ctx, s.db, `SELECT id FROM availability WHERE `+availabilityCond+` LIMIT ?`, func(rows *sql.Rows) (string, error) {
		var id string
		err := rows.Scan(&id)
		return id, err
	}, append(availabilityArgs, 2*MaxAssets)...)
	if err != nil {
		return c, err
	}
	flags := make(map[string]bool, len(onLoan))
	for _, id := range onLoan {
		flags[id] = true
	}
	for i := range c.Assets {
		c.Assets[i].OnLoan = flags[c.Assets[i].ID]
	}

	type condition struct{ id, label, at string }
	current, err := queryList(ctx, s.db, `SELECT id, condition, occurred_at FROM equipment_condition WHERE `+conditionCond+` LIMIT ?`,
		func(rows *sql.Rows) (condition, error) {
			var out condition
			err := rows.Scan(&out.id, &out.label, &out.at)
			return out, err
		}, append(conditionArgs, MaxAssets+100)...)
	if err != nil {
		return c, err
	}
	latest := make(map[string]condition, len(current))
	for _, item := range current {
		latest[item.id] = item
	}
	for i, a := range c.Assets {
		if item, ok := latest[a.ID]; ok && item.at >= a.BaselineConditionAt {
			c.Assets[i].Condition = item.label
			c.Assets[i].ConditionUpdated = true
			c.Assets[i].LastWork = parseTime(item.at)
		}
	}

	for _, pair := range []struct {
		kind  LookupKind
		scope ownership.Scope
		list  *[]Lookup
	}{{Category, scopes.Categories, &c.Categories}, {Location, scopes.Locations, &c.Locations}} {
		local, err := lookupRows(ctx, s.db, pair.scope, pair.kind, false)
		if err != nil {
			return c, err
		}
		*pair.list = mergeLookups(*pair.list, local)
	}
	names := func(items []Lookup) map[string]string {
		out := make(map[string]string, len(items))
		for _, item := range items {
			out[item.ID] = item.Name
		}
		return out
	}
	categories, locations := names(c.Categories), names(c.Locations)
	for i, a := range c.Assets {
		c.Assets[i].Category = categories[a.CategoryID]
		c.Assets[i].Location = locations[a.LocationID]
	}
	slices.SortFunc(c.Assets, func(a, b Asset) int { return strings.Compare(a.Code, b.Code) })
	return c, nil
}

func (c Catalogue) Asset(id string) (Asset, error) {
	for _, a := range c.Assets {
		if a.ID == id {
			return a, nil
		}
	}
	return Asset{}, ownership.ErrNotFound
}

func mergeLookups(base, local []Lookup) []Lookup {
	ids := make(map[string]int, len(base))
	for i, item := range base {
		ids[item.ID] = i
	}
	for _, item := range local {
		if i, ok := ids[item.ID]; ok {
			item.Baseline = true
			base[i] = item
		} else {
			base = append(base, item)
		}
	}
	slices.SortFunc(base, func(a, b Lookup) int {
		order := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		if order == 0 {
			return strings.Compare(a.ID, b.ID)
		}
		return order
	})
	return base
}

func validText(v string, minLen, maxLen int) bool {
	n := utf8.RuneCountInString(v)
	return utf8.ValidString(v) && n >= minLen && n <= maxLen && !strings.ContainsRune(v, 0)
}

func validCondition(condition string) bool {
	return condition == "Good" || condition == "Fair" || condition == "Needs attention"
}

func (s *Store) RegisterAsset(ctx context.Context, grant ownership.Grant, c Catalogue, a Asset, photo []byte) (string, error) {
	if _, err := grant.Owner("assets"); err != nil {
		return "", err
	}
	a.Code = strings.ToUpper(strings.TrimSpace(a.Code))
	a.Name = strings.TrimSpace(a.Name)
	a.Notes = strings.TrimSpace(a.Notes)
	switch {
	case !assetCode.MatchString(a.Code):
		return "", Sentence("Use an asset identifier such as SBSC-DGY-015.")
	case !validText(a.Name, 1, 100) || !validText(a.Notes, 0, 600):
		return "", Sentence("Enter an equipment name of up to 100 characters and notes of up to 600 characters.")
	case !validCondition(a.Condition):
		return "", Sentence("Choose a condition from the list.")
	case !hasLookup(c.Categories, a.CategoryID) || !hasLookup(c.Locations, a.LocationID):
		return "", Sentence("Choose a category and location from the lists.")
	}
	for _, existing := range c.Assets {
		if a.Code == existing.Code {
			return "", Sentence("That asset identifier is already in use.")
		}
	}
	id := newID()
	err := s.write(ctx, func(tx *sql.Tx) error {
		var total int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM assets WHERE name <> ''`).Scan(&total); err != nil {
			return err
		}
		if total >= s.rowLimit(MaxAssets) {
			return Sentence("This workspace has reached its equipment limit.")
		}
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM assets WHERE code = ?)`, a.Code).Scan(&used); err != nil {
			return err
		}
		if used {
			return Sentence("That asset identifier is already in use.")
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO assets VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?)`, id, a.Code, a.Name, a.CategoryID, a.LocationID, a.Condition, a.Notes, photo)
		return err
	})
	return id, err
}

func hasLookup(list []Lookup, id string) bool {
	return slices.ContainsFunc(list, func(l Lookup) bool { return l.ID == id })
}

func (s *Store) RetireAsset(ctx context.Context, grant ownership.Grant, a Asset) error {
	var cond string
	var args []any
	var err error
	if a.Baseline {
		_, err = grant.Owner("assets")
	} else {
		cond, args, err = grant.Where("assets", ownership.Edit)
	}
	if err != nil {
		return err
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		var open, reserved bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM loans WHERE asset_id = ? AND returned_at IS NULL),
            EXISTS (SELECT 1 FROM reservations WHERE asset_id = ? AND ends_at > ?)`, a.ID, a.ID, timestamp(parseTime(s.now()))).Scan(&open, &reserved); err != nil {
			return err
		}
		if open {
			return Sentence("Record the return before retiring this equipment.")
		}
		if reserved {
			return ErrReserved
		}
		if a.Baseline {
			_, err := tx.ExecContext(ctx, `INSERT INTO assets VALUES (?, ?, '', '', '', '', '', 1, NULL)
                ON CONFLICT(id) DO UPDATE SET retired = 1`, a.ID, a.Code)
			return err
		}
		return ownership.Changed(tx.ExecContext(ctx, `UPDATE assets SET retired = 1 WHERE `+cond, args...))
	})
}

func (s *Store) SaveLookup(ctx context.Context, kind LookupKind, grant ownership.Grant, item Lookup, names []Lookup, name string) error {
	table := string(kind)
	var insert, update, count, find string
	switch kind {
	case Category:
		insert = `INSERT INTO categories VALUES (?, ?) ON CONFLICT(id) DO UPDATE SET name = excluded.name`
		update = `UPDATE categories SET name = ? WHERE `
		count = `SELECT count(*) FROM categories`
		find = `SELECT EXISTS (SELECT 1 FROM categories WHERE name = ? AND id <> ?)`
	case Location:
		insert = `INSERT INTO locations VALUES (?, ?) ON CONFLICT(id) DO UPDATE SET name = excluded.name`
		update = `UPDATE locations SET name = ? WHERE `
		count = `SELECT count(*) FROM locations`
		find = `SELECT EXISTS (SELECT 1 FROM locations WHERE name = ? AND id <> ?)`
	default:
		return fmt.Errorf("unknown lookup kind %q", kind)
	}
	name = strings.TrimSpace(name)
	if !validText(name, 1, 70) {
		return Sentence("Enter a name of up to 70 characters.")
	}
	for _, existing := range names {
		if existing.ID != item.ID && strings.EqualFold(existing.Name, name) {
			return Sentence("That name is already in use.")
		}
	}
	if item.ID != "" && !item.Baseline {
		cond, args, err := grant.Where(table, ownership.Edit)
		if err != nil {
			return err
		}
		return s.write(ctx, func(tx *sql.Tx) error {
			var used bool
			if err := tx.QueryRowContext(ctx, find, name, item.ID).Scan(&used); err != nil {
				return err
			}
			if used {
				return Sentence("That name is already in use.")
			}
			return ownership.Changed(tx.ExecContext(ctx, update+cond, append([]any{name}, args...)...))
		})
	}
	if _, err := grant.Owner(table); err != nil {
		return err
	}
	if item.ID == "" {
		item.ID = newID()
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		var total int
		if err := tx.QueryRowContext(ctx, count).Scan(&total); err != nil {
			return err
		}
		if total >= MaxLookups && !item.Baseline {
			return Sentence("This workspace has reached the limit for this list.")
		}
		var used bool
		if err := tx.QueryRowContext(ctx, find, name, item.ID).Scan(&used); err != nil {
			return err
		}
		if used {
			return Sentence("That name is already in use.")
		}
		_, err := tx.ExecContext(ctx, insert, item.ID, name)
		return err
	})
}

func absent(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ownership.ErrNotFound
	}
	return err
}

func (s *Store) AssetPhoto(ctx context.Context, grant ownership.Grant) ([]byte, error) {
	cond, args, err := grant.Where("assets", ownership.Read)
	if err != nil {
		return nil, err
	}
	var photo []byte
	err = s.db.QueryRowContext(ctx, `SELECT photo FROM assets WHERE `+cond+` AND photo IS NOT NULL`, args...).Scan(&photo)
	return photo, absent(err)
}
