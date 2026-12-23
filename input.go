package stashbox

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// URLInput is a link to set on a record.
type URLInput struct {
	URL string `json:"url"`
	// SiteID is the [Site] the link belongs to.
	SiteID string `json:"site_id"`
}

// AppearanceInput is a performer to credit on a scene.
type AppearanceInput struct {
	PerformerID string `json:"performer_id"`
	// As is the name used in this scene, empty when it is the performer's own.
	As string `json:"as,omitempty"`
}

// FingerprintInput is a file's hash and length, to submit.
type FingerprintInput struct {
	Hash
	// Duration is that of the file in seconds, and may not be 0.
	Duration int
	// UserIDs submits for others, which takes the MODIFY role; without it
	// stash-box submits for the user instead. An edit or a draft
	// cannot do this.
	UserIDs []string
}

func (f FingerprintInput) fields() (map[string]any, error) {
	if err := f.check(); err != nil {
		return nil, err
	}
	if f.Duration <= 0 {
		return nil, fmt.Errorf("hash %s has no duration", f.Value)
	}
	in := map[string]any{"algorithm": f.Algorithm, "hash": f.Value, "duration": f.Duration}
	if len(f.UserIDs) > 0 {
		in["user_ids"] = f.UserIDs
	}
	return in, nil
}

// writeMode is what a set of details is for; see docs/design.md#changing-records.
type writeMode int

const (
	forCreate writeMode = iota // direct create
	forUpdate                  // direct update
	forNew                     // edit proposing a new record
	forChange                  // edit changing or merging records
)

func (m writeMode) edit() bool { return m == forNew || m == forChange }

// details collects the input for a record, and refuses what stash-box would
// ignore or, in a direct update, silently wipe.
type details struct {
	m    map[string]any
	mode writeMode
	err  error
}

func newDetails(mode writeMode) *details { return &details{m: map[string]any{}, mode: mode} }

func (d *details) fail(format string, args ...any) {
	if d.err == nil {
		d.err = fmt.Errorf("stashbox: "+format, args...)
	}
}

// name is a text field that may not be blank, and is required for a new record.
func (d *details) name(name string, v *string) {
	switch {
	case v != nil && strings.TrimSpace(*v) == "":
		d.fail("%s is blank", name)
	case v != nil:
		d.m[name] = *v
	case d.mode == forCreate || d.mode == forNew:
		d.fail("%s is required", name)
	}
}

func (d *details) text(name string, v *string) {
	if v == nil {
		return
	}
	switch {
	case *v != "" || d.mode == forUpdate:
		d.m[name] = *v
	case d.mode == forChange:
		d.m[name] = nil
	}
}

func (d *details) number(name string, v *int) {
	if v == nil {
		return
	}
	switch {
	case *v != 0:
		d.m[name] = *v
	case d.mode == forUpdate:
		d.fail("%s cannot be cleared by a direct update; submit an edit", name)
	case d.mode == forChange:
		d.m[name] = nil
	}
}

// ref is an id or enum value. A direct update cannot clear one.
func (d *details) ref(name string, v *string) {
	if v != nil && *v == "" && d.mode == forUpdate {
		d.fail("%s cannot be removed by a direct update; submit an edit", name)
	}
	d.text(name, v)
}

func (d *details) date(name string, v *string) {
	if v != nil && *v != "" {
		if err := checkDate(*v); err != nil {
			d.fail("%s: %w", name, err)
		}
	}
	d.ref(name, v)
}

var dateShape = regexp.MustCompile(`^\d{4}(-\d{2}){0,2}$`)

func checkDate(s string) error {
	if dateShape.MatchString(s) {
		if _, err := time.Parse(time.DateOnly, s+"-01-01"[:10-len(s)]); err == nil {
			return nil
		}
	}
	return fmt.Errorf(`%q is not a date like "2020-05-01", "2020-05" or "2020"`, s)
}

// putList adds a list. nil leaves it alone, except that a direct update empties
// every list it is not given, so there nil is refused.
func putList[T any](d *details, name string, v []T) {
	if v != nil {
		d.m[name] = v
	} else if d.mode == forUpdate {
		d.fail("%s is nil, and a direct update would empty it; pass the full list", name)
	}
}

func (d *details) ids(name string, v []string) {
	for _, id := range v {
		if strings.TrimSpace(id) == "" {
			d.fail("%s has a blank id", name)
		}
	}
	putList(d, name, v)
}

func (d *details) urls(v []URLInput) {
	for _, u := range v {
		if strings.TrimSpace(u.URL) == "" || strings.TrimSpace(u.SiteID) == "" {
			d.fail("urls has a link without URL or SiteID")
		}
	}
	putList(d, "urls", v)
}

func (d *details) bodyMods(name string, v []BodyModification) {
	for _, b := range v {
		if strings.TrimSpace(b.Location) == "" {
			d.fail("%s has an entry without a location", name)
		}
	}
	putList(d, name, v)
}

func (d *details) draft(v *string) {
	if v != nil && !d.mode.edit() {
		d.fail("DraftID is for edits only")
	}
	d.ref("draft_id", v)
}

func (d *details) input() (map[string]any, error) { return d.m, d.err }

var errNoID = errors.New("stashbox: blank id")

func withID(id string, in map[string]any, err error) (map[string]any, error) {
	if err == nil && strings.TrimSpace(id) == "" {
		err = errNoID
	}
	if err != nil {
		return nil, err
	}
	in["id"] = id
	return in, nil
}

// deref gives a typed string pointer as a plain one.
func deref[T ~string](p *T) *string {
	if p == nil {
		return nil
	}
	s := string(*p)
	return &s
}
