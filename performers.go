package stashbox

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"strings"
)

// PerformerSort orders performers.
type PerformerSort string

// The performer orders.
const (
	PerformerByName        PerformerSort = "NAME"
	PerformerByBirthDate   PerformerSort = "BIRTHDATE"
	PerformerByDeathDate   PerformerSort = "DEATHDATE"
	PerformerBySceneCount  PerformerSort = "SCENE_COUNT"
	PerformerByCareerStart PerformerSort = "CAREER_START_YEAR"
	PerformerByDebut       PerformerSort = "DEBUT"
	PerformerByLastScene   PerformerSort = "LAST_SCENE"
	PerformerByPopularity  PerformerSort = "POPULARITY"
	PerformerByCreated     PerformerSort = "CREATED_AT"
	PerformerByUpdated     PerformerSort = "UPDATED_AT"
)

// PerformerFilter narrows a performer query; every field set must match. See
// docs/usage.md#filters for what stash-box accepts but ignores.
type PerformerFilter struct {
	// Name matches a part of the name, ignoring case. For aliases use
	// [Client.SearchPerformers].
	Name string
	// NameOrDisambiguation matches a part of either.
	NameOrDisambiguation string
	Disambiguation       *StringFilter
	// URL matches a link exactly.
	URL       string
	Gender    Gender
	BirthDate *DateFilter
	DeathDate *DateFilter
	BirthYear *IntFilter
	Age       *IntFilter
	Ethnicity Ethnicity
	// Country holds two-letter codes on most servers.
	Country    *StringFilter
	IsFavorite *bool
	// PerformedWith is the id of a performer they share a scene with.
	PerformedWith string
	// StudioID matches performers with a scene of that studio.
	StudioID string

	// Sort is by creation and Direction descending unless set.
	Sort      PerformerSort
	Direction Direction

	// Criteria is merged last into the PerformerQueryInput sent.
	Criteria map[string]any
}

func (f PerformerFilter) input() (map[string]any, error) {
	q := newCriteria()
	q.str("name", f.Name)
	q.str("names", f.NameOrDisambiguation)
	q.text("disambiguation", f.Disambiguation)
	q.str("url", f.URL)
	q.str("gender", string(f.Gender))
	q.date("birthdate", f.BirthDate)
	q.date("deathdate", f.DeathDate)
	q.number("birth_year", f.BirthYear)
	q.number("age", f.Age)
	q.str("ethnicity", string(f.Ethnicity))
	q.text("country", f.Country)
	q.boolean("is_favorite", f.IsFavorite)
	q.str("performed_with", f.PerformedWith)
	q.str("studio_id", f.StudioID)
	q.sort(string(f.Sort), string(PerformerByCreated), f.Direction, Descending)
	return q.input(f.Criteria)
}

// FindPerformer returns the performer with this id. A deleted one is found
// too; if it was merged, MergedIntoID says where to.
func (c *Client) FindPerformer(ctx context.Context, id string) (performer *Performer, found bool, err error) {
	return findOne[Performer](ctx, c, "findPerformer", "id", "ID", c.performerFields, id)
}

// FindPerformersByID looks performers up by id, 40 to a request, and returns
// them by id. Those the server does not have are missing from the map. One that
// is no UUID fails the call.
func (c *Client) FindPerformersByID(ctx context.Context, ids ...string) (map[string]Performer, error) {
	return findMany[Performer](ctx, c, "performers", "findPerformer", c.performerFields, ids)
}

// FindPerformers returns one page of the performers matching filter and how
// many match in all. page counts from 1; perPage 0 means 25. Deleted ones are
// left out.
func (c *Client) FindPerformers(ctx context.Context, filter PerformerFilter, page, perPage int) ([]Performer, int, error) {
	in, err := filter.input()
	if err != nil {
		return nil, 0, err
	}
	return findPage[Performer](ctx, c, "queryPerformers", "performers", "PerformerQueryInput", c.performerFields, in, page, perPage)
}

// AllPerformers walks every performer matching filter, 100 to a request,
// oldest record first unless filter sorts. It ends after the first error.
func (c *Client) AllPerformers(ctx context.Context, filter PerformerFilter) iter.Seq2[Performer, error] {
	if filter.Sort == "" && filter.Direction == "" {
		filter.Sort, filter.Direction = PerformerByCreated, Ascending
	}
	return all(func(p Performer) string { return p.ID }, func(page, perPage int) ([]Performer, int, error) {
		return c.FindPerformers(ctx, filter, page, perPage)
	})
}

// PerformerSearch is a full-text performer search.
type PerformerSearch struct {
	// Term matches names, disambiguations and aliases. An id or a link looks
	// that up instead, always as a single page and whatever the Gender.
	Term   string
	Gender Gender
	// Page counts from 1; PerPage 0 means 10.
	Page, PerPage int
}

// PerformerSearchResult is one page of a [PerformerSearch], best match first.
type PerformerSearchResult struct {
	Performers []Performer
	// Count is the number of matches in all.
	Count int
	// Genders counts the matches by gender; empty for an id or a link.
	Genders []GenderCount
}

// GenderCount is how many matches of a search have a gender.
type GenderCount struct {
	Gender Gender `json:"gender"`
	Count  int    `json:"count"`
}

// SearchPerformers runs a full-text search, aliases included.
func (c *Client) SearchPerformers(ctx context.Context, search PerformerSearch) (*PerformerSearchResult, error) {
	const root = "searchPerformers"
	vars, err := searchVars(search.Term, search.Page, search.PerPage)
	if err != nil {
		return nil, err
	}
	if search.Gender == UnknownGender {
		return nil, refuse("a search cannot look for an unknown gender; use FindPerformers")
	}
	if search.Gender != "" {
		vars["filter"] = map[string]any{"gender": search.Gender}
	}
	r, err := result[map[string]json.RawMessage](ctx, c, root,
		`query($term: String!, $page: Int, $per_page: Int, $filter: PerformerSearchFilter) {
			`+root+`(term: $term, page: $page, per_page: $per_page, filter: $filter) {
				count performers {`+c.performerFields+`} facets { genders { gender count } } } }`,
		vars, root)
	if err != nil {
		return nil, err
	}
	out := &PerformerSearchResult{}
	if out.Performers, out.Count, err = decodeList[Performer](root, "performers", r); err != nil {
		return nil, err
	}
	var facets struct {
		Genders []GenderCount `json:"genders"`
	}
	if raw := r["facets"]; raw != nil {
		if err := json.Unmarshal(raw, &facets); err != nil {
			return nil, fmt.Errorf("%s: decoding facets: %w", root, err)
		}
	}
	out.Genders = facets.Genders
	return out, nil
}

// StudioSceneCount is how many scenes a performer has with a studio.
type StudioSceneCount struct {
	Studio     StudioRef `json:"studio"`
	SceneCount int       `json:"scene_count"`
}

// PerformerStudios lists the studios a performer has scenes with. networkID
// limits it to that studio, its parent and those under it; empty means all.
func (c *Client) PerformerStudios(ctx context.Context, performerID, networkID string) (studios []StudioSceneCount, found bool, err error) {
	if strings.TrimSpace(performerID) == "" {
		return nil, false, refuse("performer studios: blank performer id")
	}
	vars := map[string]any{"id": performerID}
	if networkID != "" {
		vars["studio"] = networkID
	}
	p, err := result[*struct {
		Studios []StudioSceneCount `json:"studios"`
	}](ctx, c, "performer studios",
		`query($id: ID!, $studio: ID) { findPerformer(id: $id) { studios(studio_id: $studio) { studio { id name } scene_count } } }`,
		vars, "findPerformer")
	if err != nil || p == nil {
		return nil, false, err
	}
	return p.Studios, true, nil
}
