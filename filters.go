package stashbox

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Match says how a record relates to the ids of an [IDFilter].
type Match string

// The ways to match a list of ids. The zero value means MatchAny.
const (
	MatchAny  Match = "INCLUDES"
	MatchAll  Match = "INCLUDES_ALL"
	MatchNone Match = "EXCLUDES"
)

// IDFilter matches records by the ids attached to them. IDs may not be empty.
type IDFilter struct {
	Match Match
	IDs   []string
}

// Compare is the comparison in a [StringFilter], [IntFilter] or [DateFilter].
type Compare string

// The comparisons. The zero value means Equals; IsNull and NotNull ignore the
// value. Contains is for strings only, GreaterThan and LessThan for the others.
const (
	Equals      Compare = "EQUALS"
	NotEquals   Compare = "NOT_EQUALS"
	GreaterThan Compare = "GREATER_THAN"
	LessThan    Compare = "LESS_THAN"
	Contains    Compare = "INCLUDES"
	IsNull      Compare = "IS_NULL"
	NotNull     Compare = "NOT_NULL"
)

// StringFilter compares a text field.
type StringFilter struct {
	Compare Compare
	Value   string
}

// IntFilter compares a number.
type IntFilter struct {
	Compare Compare
	Value   int
}

// DateFilter compares a date, as text: "2020" sorts before "2020-05-01".
type DateFilter struct {
	Compare Compare
	Value   string
}

// Direction is a sort direction.
type Direction string

// The sort directions.
const (
	Ascending  Direction = "ASC"
	Descending Direction = "DESC"
)

// noID stands in where stash-box drops a null check that carries no ids.
const noID = "00000000-0000-0000-0000-000000000000"

// criteria collects a query input. Whatever stash-box would silently drop is
// an error instead, since a dropped filter matches everything.
type criteria struct {
	m   map[string]any
	err error
}

func newCriteria() *criteria { return &criteria{m: map[string]any{}} }

func (q *criteria) fail(format string, args ...any) {
	if q.err == nil {
		q.err = fmt.Errorf("stashbox: "+format, args...)
	}
}

func (q *criteria) str(name, v string) {
	if v == "" {
		return
	}
	if strings.TrimSpace(v) == "" {
		q.fail("filter %s is blank", name)
	}
	q.m[name] = v
}

func (q *criteria) boolean(name string, v *bool) {
	if v != nil {
		q.m[name] = *v
	}
}

func (q *criteria) ids(name string, f *IDFilter, allowed ...Match) {
	if f == nil {
		return
	}
	match := f.Match
	if match == "" {
		match = MatchAny
	}
	if !slices.Contains(allowed, match) {
		q.fail("filter %s does not support %s", name, match)
	}
	// A repeated id would make stash-box's "all of these" match nothing.
	var ids []string
	for _, id := range f.IDs {
		if strings.TrimSpace(id) == "" {
			q.fail("filter %s has a blank id", name)
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		q.fail("filter %s has no ids", name)
	}
	q.m[name] = map[string]any{"modifier": match, "value": ids}
}

func (q *criteria) compare(name string, op Compare, value any, allowed ...Compare) {
	if op == "" {
		op = Equals
	}
	if !slices.Contains(append(allowed, Equals, NotEquals, IsNull, NotNull), op) {
		q.fail("filter %s does not support %s", name, op)
	}
	if s, ok := value.(string); ok && strings.TrimSpace(s) == "" && op != IsNull && op != NotNull {
		q.fail("filter %s has a blank value", name)
	}
	q.m[name] = map[string]any{"modifier": op, "value": value}
}

func (q *criteria) text(name string, f *StringFilter) {
	if f != nil {
		q.compare(name, f.Compare, f.Value, Contains)
	}
}

func (q *criteria) number(name string, f *IntFilter) {
	if f != nil {
		q.compare(name, f.Compare, f.Value, GreaterThan, LessThan)
	}
}

func (q *criteria) date(name string, f *DateFilter) {
	if f != nil {
		q.compare(name, f.Compare, f.Value, GreaterThan, LessThan)
	}
}

// sort always sends both, falling back on stash-box's defaults: servers that
// imitate it require them.
func (q *criteria) sort(sort, defaultSort string, d, defaultDir Direction) {
	q.m["sort"] = cmp.Or(sort, defaultSort)
	q.m["direction"] = cmp.Or(d, defaultDir)
}

func (q *criteria) input(extra map[string]any) (map[string]any, error) {
	for _, k := range []string{"page", "per_page"} {
		if _, ok := extra[k]; ok {
			q.fail("%s cannot be set through Criteria", k)
		}
	}
	maps.Copy(q.m, extra)
	return q.m, q.err
}

var errBlankTerm = errors.New("stashbox: blank search term")
