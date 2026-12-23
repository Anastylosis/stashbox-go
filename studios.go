package stashbox

import (
	"context"
	"iter"
)

// StudioSort orders studios.
type StudioSort string

// The studio orders.
const (
	StudioByName    StudioSort = "NAME"
	StudioByCreated StudioSort = "CREATED_AT"
	StudioByUpdated StudioSort = "UPDATED_AT"
)

// StudioFilter narrows a studio query; every field set must match.
type StudioFilter struct {
	// Name matches a part of the name, ignoring case.
	Name string
	// AnyName matches a part of the name, an alias or the parent's name.
	AnyName string
	// URL matches a link exactly.
	URL string
	// ParentIDs supports MatchAny and MatchNone.
	ParentIDs  *IDFilter
	HasParent  *bool
	IsFavorite *bool

	// Sort is by name and Direction ascending unless set.
	Sort      StudioSort
	Direction Direction

	// Criteria is merged last into the StudioQueryInput sent.
	Criteria map[string]any
}

func (f StudioFilter) input() (map[string]any, error) {
	q := newCriteria()
	q.str("name", f.Name)
	q.str("names", f.AnyName)
	q.str("url", f.URL)
	q.ids("parent", f.ParentIDs, MatchAny, MatchNone)
	q.boolean("has_parent", f.HasParent)
	q.boolean("is_favorite", f.IsFavorite)
	q.sort(string(f.Sort), string(StudioByName), f.Direction, Ascending)
	return q.input(f.Criteria)
}

// FindStudio returns the studio with this id. A deleted one is found too, with
// Deleted set.
func (c *Client) FindStudio(ctx context.Context, id string) (studio *Studio, found bool, err error) {
	return findOne[Studio](ctx, c, "findStudio", "id", "ID", c.studioFields, id)
}

// FindStudioByName returns the studio with exactly this name, ignoring case.
// Aliases do not count; see [Client.SearchStudios].
func (c *Client) FindStudioByName(ctx context.Context, name string) (studio *Studio, found bool, err error) {
	return findOne[Studio](ctx, c, "findStudio", "name", "String", c.studioFields, name)
}

// FindStudios returns one page of the studios matching filter and how many
// match in all. page counts from 1; perPage 0 means 25. Deleted ones are left
// out.
func (c *Client) FindStudios(ctx context.Context, filter StudioFilter, page, perPage int) ([]Studio, int, error) {
	in, err := filter.input()
	if err != nil {
		return nil, 0, err
	}
	return findPage[Studio](ctx, c, "queryStudios", "studios", "StudioQueryInput", c.studioFields, in, page, perPage)
}

// AllStudios walks every studio matching filter, 100 to a request, oldest
// record first unless filter sorts. It ends after the first error.
func (c *Client) AllStudios(ctx context.Context, filter StudioFilter) iter.Seq2[Studio, error] {
	if filter.Sort == "" && filter.Direction == "" {
		filter.Sort, filter.Direction = StudioByCreated, Ascending
	}
	return all(func(s Studio) string { return s.ID }, func(page, perPage int) ([]Studio, int, error) {
		return c.FindStudios(ctx, filter, page, perPage)
	})
}

// StudioSearch is a full-text studio search.
type StudioSearch struct {
	// Term matches names and aliases. An id looks that up instead.
	Term string
	// Limit is how many to return at most; 0 means 10.
	Limit int
}

// StudioSearchResult is what a [StudioSearch] found, best match first.
type StudioSearchResult struct {
	Studios []Studio
}

// SearchStudios runs a full-text search, aliases included.
func (c *Client) SearchStudios(ctx context.Context, search StudioSearch) (*StudioSearchResult, error) {
	found, err := searchList[Studio](ctx, c, "searchStudio", c.studioFields, search.Term, search.Limit)
	if err != nil {
		return nil, err
	}
	return &StudioSearchResult{Studios: found}, nil
}
