package stashbox

import (
	"context"
	"iter"
)

// TagSort orders tags.
type TagSort string

// The tag orders.
const (
	TagByName    TagSort = "NAME"
	TagByCreated TagSort = "CREATED_AT"
	TagByUpdated TagSort = "UPDATED_AT"
)

// TagFilter narrows a tag query; every field set must match. See
// docs/usage.md#filters for what stash-box accepts but ignores.
type TagFilter struct {
	// Name matches a part of the name, ignoring case. For a tag's id the server
	// returns that tag and ignores the rest of the filter.
	Name string
	// NameOrAlias matches a part of either.
	NameOrAlias string
	CategoryID  string

	// Sort is by name and Direction ascending unless set.
	Sort      TagSort
	Direction Direction

	// Criteria is merged last into the TagQueryInput sent.
	Criteria map[string]any
}

func (f TagFilter) input() (map[string]any, error) {
	q := newCriteria()
	q.str("name", f.Name)
	q.str("names", f.NameOrAlias)
	q.str("category_id", f.CategoryID)
	q.sort(string(f.Sort), string(TagByName), f.Direction, Ascending)
	return q.input(f.Criteria)
}

// FindTag returns the tag with this id. A deleted one is found too, with
// Deleted set.
func (c *Client) FindTag(ctx context.Context, id string) (tag *Tag, found bool, err error) {
	return findOne[Tag](ctx, c, "findTag", "id", "ID", c.tagFields, id)
}

// FindTagByName returns the tag with exactly this name, ignoring case.
func (c *Client) FindTagByName(ctx context.Context, name string) (tag *Tag, found bool, err error) {
	return findOne[Tag](ctx, c, "findTag", "name", "String", c.tagFields, name)
}

// FindTagByNameOrAlias returns the tag with exactly this name or, failing
// that, this alias, ignoring case.
func (c *Client) FindTagByNameOrAlias(ctx context.Context, name string) (tag *Tag, found bool, err error) {
	return findOne[Tag](ctx, c, "findTagOrAlias", "name", "String", c.tagFields, name)
}

// FindTags returns one page of the tags matching filter and how many match in
// all. page counts from 1; perPage 0 means 25. Deleted ones are left out.
func (c *Client) FindTags(ctx context.Context, filter TagFilter, page, perPage int) ([]Tag, int, error) {
	in, err := filter.input()
	if err != nil {
		return nil, 0, err
	}
	return findPage[Tag](ctx, c, "queryTags", "tags", "TagQueryInput", c.tagFields, in, page, perPage)
}

// AllTags walks every tag matching filter, 100 to a request, oldest record
// first unless filter sorts. It ends after the first error.
func (c *Client) AllTags(ctx context.Context, filter TagFilter) iter.Seq2[Tag, error] {
	if filter.Sort == "" && filter.Direction == "" {
		filter.Sort, filter.Direction = TagByCreated, Ascending
	}
	return all(func(t Tag) string { return t.ID }, func(page, perPage int) ([]Tag, int, error) {
		return c.FindTags(ctx, filter, page, perPage)
	})
}

// TagSearch is a full-text tag search.
type TagSearch struct {
	// Term matches names and aliases. An id looks that up instead.
	Term string
	// Limit is how many to return at most; 0 means 10.
	Limit int
}

// TagSearchResult is what a [TagSearch] found, best match first.
type TagSearchResult struct {
	Tags []Tag
}

// SearchTags runs a full-text search, aliases included.
func (c *Client) SearchTags(ctx context.Context, search TagSearch) (*TagSearchResult, error) {
	found, err := searchList[Tag](ctx, c, "searchTag", c.tagFields, search.Term, search.Limit)
	if err != nil {
		return nil, err
	}
	return &TagSearchResult{Tags: found}, nil
}

// FindTagCategory returns the tag category with this id.
func (c *Client) FindTagCategory(ctx context.Context, id string) (category *TagCategory, found bool, err error) {
	return findOne[TagCategory](ctx, c, "findTagCategory", "id", "ID", tagCategoryFields, id)
}

// TagCategories returns every tag category.
func (c *Client) TagCategories(ctx context.Context) ([]TagCategory, error) {
	return list[TagCategory](ctx, c, "queryTagCategories", "tag_categories", tagCategoryFields)
}
