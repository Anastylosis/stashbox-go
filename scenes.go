package stashbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"strconv"
	"strings"
)

// sceneBatch is how many scenes one request asks for: stash-box refuses more
// than 40 in a fingerprint lookup.
const sceneBatch = 40

// SceneSort orders scenes.
type SceneSort string

// The scene orders. SceneByTrending leaves out scenes that are
// not trending, is always descending, and may give a page fewer than asked for
// with more to come.
const (
	SceneByTitle      SceneSort = "TITLE"
	SceneByDate       SceneSort = "DATE"
	SceneByDuration   SceneSort = "DURATION"
	SceneByTrending   SceneSort = "TRENDING"
	SceneByPopularity SceneSort = "POPULARITY"
	SceneByCreated    SceneSort = "CREATED_AT"
	SceneByUpdated    SceneSort = "UPDATED_AT"
)

// Favorites picks scenes by the user's favorites.
type Favorites string

// The favorites a scene can match.
const (
	FavoritePerformers Favorites = "PERFORMER"
	FavoriteStudios    Favorites = "STUDIO"
	FavoriteAny        Favorites = "ALL"
)

// SceneFilter narrows a scene query; every field set must match. See
// docs/usage.md#filters for what stash-box accepts but ignores.
type SceneFilter struct {
	// Title matches a part of the title, ignoring case.
	Title string
	// URL matches a link exactly.
	URL  string
	Code *StringFilter
	// ReleaseDate leaves out undated scenes unless it is IsNull.
	ReleaseDate *DateFilter
	// StudioIDs supports MatchAny and MatchNone.
	StudioIDs *IDFilter
	// HasStudio cannot be combined with StudioIDs.
	HasStudio *bool
	// NetworkID matches scenes of this studio or of one directly under it.
	NetworkID    string
	TagIDs       *IDFilter
	PerformerIDs *IDFilter
	// Fingerprints matches scenes with any of these hashes, of any algorithm
	// but MD5, exactly.
	Fingerprints []string
	Favorites    Favorites
	// SubmittedByMe matches scenes the user has submitted fingerprints for.
	SubmittedByMe bool

	// Sort is by date and Direction descending unless set.
	Sort      SceneSort
	Direction Direction

	// Criteria is merged last into the SceneQueryInput sent.
	Criteria map[string]any
}

func (f SceneFilter) input() (map[string]any, error) {
	q := newCriteria()
	q.str("title", f.Title)
	q.str("url", f.URL)
	q.text("code", f.Code)
	q.date("date", f.ReleaseDate)
	q.ids("studios", f.StudioIDs, MatchAny, MatchNone)
	if f.HasStudio != nil {
		if f.StudioIDs != nil {
			q.fail("StudioIDs and HasStudio cannot both be set")
		}
		cmp := IsNull
		if *f.HasStudio {
			cmp = NotNull
		}
		q.m["studios"] = map[string]any{"modifier": cmp, "value": []string{noID}}
	}
	q.str("parentStudio", f.NetworkID)
	q.ids("tags", f.TagIDs, MatchAny, MatchAll, MatchNone)
	q.ids("performers", f.PerformerIDs, MatchAny, MatchAll, MatchNone)
	if f.Fingerprints != nil {
		if len(f.Fingerprints) == 0 {
			q.fail("filter Fingerprints has no hashes")
		}
		for _, h := range f.Fingerprints {
			if err := checkHash(h); err != nil {
				q.fail("filter Fingerprints: %w", err)
			}
		}
		q.m["fingerprints"] = map[string]any{"modifier": MatchAny, "value": f.Fingerprints}
	}
	q.str("favorites", string(f.Favorites))
	if f.SubmittedByMe {
		q.m["has_fingerprint_submissions"] = true
	}
	if f.Sort == SceneByTrending && f.Direction == Ascending {
		q.fail("SceneByTrending cannot be ascending: stash-box ignores that")
	}
	q.sort(string(f.Sort), string(SceneByDate), f.Direction, Descending)
	return q.input(f.Criteria)
}

// FindScene returns the scene with this id. A deleted one is found too, with
// Deleted set.
func (c *Client) FindScene(ctx context.Context, id string) (scene *Scene, found bool, err error) {
	return findOne[Scene](ctx, c, "findScene", "id", "ID", c.sceneFields, id)
}

// FindScenes returns one page of the scenes matching filter and how many match
// in all. page counts from 1; perPage 0 means 25. Deleted scenes are left out.
func (c *Client) FindScenes(ctx context.Context, filter SceneFilter, page, perPage int) ([]Scene, int, error) {
	in, err := filter.input()
	if err != nil {
		return nil, 0, err
	}
	return findPage[Scene](ctx, c, "queryScenes", "scenes", "SceneQueryInput", c.sceneFields, in, page, perPage)
}

// AllScenes walks every scene matching filter, 100 to a request, oldest record
// first unless filter sorts. It ends after the first error.
func (c *Client) AllScenes(ctx context.Context, filter SceneFilter) iter.Seq2[Scene, error] {
	if filter.Sort == "" && filter.Direction == "" {
		filter.Sort, filter.Direction = SceneByCreated, Ascending
	}
	return all(func(s Scene) string { return s.ID }, func(page, perPage int) ([]Scene, int, error) {
		return c.FindScenes(ctx, filter, page, perPage)
	})
}

// FindScenesByID looks scenes up by id, 40 to a request, and returns them by
// id. Those the server does not have are missing from the map. One that is no
// UUID fails the call.
func (c *Client) FindScenesByID(ctx context.Context, ids ...string) (map[string]Scene, error) {
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			return nil, errors.New("stashbox: finding scenes: blank id")
		}
	}
	out := map[string]Scene{}
	for start := 0; start < len(ids); start += sceneBatch {
		chunk := ids[start:min(start+sceneBatch, len(ids))]
		var args, body strings.Builder
		vars := map[string]any{}
		for i, id := range chunk {
			n := strconv.Itoa(i)
			args.WriteString(" $i" + n + ": ID!")
			body.WriteString(" s" + n + ": findScene(id: $i" + n + ") {" + c.sceneFields + "}")
			vars["i"+n] = id
		}
		data, err := c.Execute(ctx, "query("+args.String()+") {"+body.String()+" }", vars)
		if err != nil {
			return nil, fmt.Errorf("finding scenes: %w", err)
		}
		var found map[string]*Scene
		if err := json.Unmarshal(data, &found); err != nil {
			return nil, fmt.Errorf("finding scenes: decoding: %w", err)
		}
		for i, id := range chunk {
			s, ok := found["s"+strconv.Itoa(i)]
			if !ok {
				return nil, fmt.Errorf("finding scenes: the response leaves out %s", id)
			}
			if s != nil {
				out[id] = *s
			}
		}
	}
	return out, nil
}

// Hash is a fingerprint to look up.
type Hash struct {
	Algorithm Algorithm
	// Value is up to 16 hexadecimal digits.
	Value string
}

// FindScenesByFingerprints looks up files, each given by its hashes, 40 to a
// request. The answer has one entry per file, in order: the scenes any of its
// hashes match, possibly none. MD5 is refused, since stash-box ignores it.
func (c *Client) FindScenesByFingerprints(ctx context.Context, files [][]Hash) ([][]Scene, error) {
	groups := make([][]map[string]any, len(files))
	for i, hashes := range files {
		if len(hashes) == 0 {
			return nil, fmt.Errorf("stashbox: finding scenes by fingerprint: file %d has no hashes", i)
		}
		for _, h := range hashes {
			if h.Algorithm != OSHash && h.Algorithm != PHash {
				return nil, fmt.Errorf("stashbox: finding scenes by fingerprint: file %d: stash-box does not look up %q", i, h.Algorithm)
			}
			if err := checkHash(h.Value); err != nil {
				return nil, fmt.Errorf("stashbox: finding scenes by fingerprint: file %d: %w", i, err)
			}
			groups[i] = append(groups[i], map[string]any{"algorithm": h.Algorithm, "hash": h.Value})
		}
	}
	const root = "findScenesBySceneFingerprints"
	out := make([][]Scene, 0, len(files))
	for start := 0; start < len(groups); start += sceneBatch {
		chunk := groups[start:min(start+sceneBatch, len(groups))]
		found, err := result[[][]Scene](ctx, c, root,
			`query($fingerprints: [[FingerprintQueryInput!]!]!) { `+root+`(fingerprints: $fingerprints) {`+c.sceneFields+`} }`,
			map[string]any{"fingerprints": chunk}, root)
		if err != nil {
			return nil, err
		}
		if len(found) != len(chunk) {
			return nil, fmt.Errorf("stashbox: %s: asked about %d files, got %d answers", root, len(chunk), len(found))
		}
		out = append(out, found...)
	}
	return out, nil
}

// checkHash refuses what stash-box would read as the hash 0: anything longer
// than 64 bits.
func checkHash(h string) error {
	if len(h) > 16 {
		return fmt.Errorf("hash %q is longer than 16 digits", h)
	}
	if _, err := strconv.ParseUint(h, 16, 64); err != nil {
		return fmt.Errorf("hash %q is not hexadecimal", h)
	}
	return nil
}

// SceneSearch is a full-text scene search.
type SceneSearch struct {
	// Term matches titles, codes, dates, performers and studios. An id or a link
	// looks that up instead, always as page 1.
	Term string
	// Page counts from 1; PerPage 0 means 10.
	Page, PerPage int
}

// SceneSearchResult is one page of a [SceneSearch], best match first.
type SceneSearchResult struct {
	Scenes []Scene
	// Count is the number of matches in all; for a link, only of those returned.
	Count int
}

// SearchScenes runs a full-text search.
func (c *Client) SearchScenes(ctx context.Context, search SceneSearch) (*SceneSearchResult, error) {
	const root = "searchScenes"
	vars, err := searchVars(search.Term, search.Page, search.PerPage)
	if err != nil {
		return nil, err
	}
	r, err := result[map[string]json.RawMessage](ctx, c, root,
		`query($term: String!, $page: Int, $per_page: Int) { `+root+`(term: $term, page: $page, per_page: $per_page) { count scenes {`+c.sceneFields+`} } }`,
		vars, root)
	if err != nil {
		return nil, err
	}
	out := &SceneSearchResult{}
	if out.Scenes, out.Count, err = decodeList[Scene](root, "scenes", r); err != nil {
		return nil, err
	}
	return out, nil
}

func searchVars(term string, page, perPage int) (map[string]any, error) {
	if strings.TrimSpace(term) == "" {
		return nil, errBlankTerm
	}
	vars := map[string]any{"term": term, "page": max(page, 1)}
	if perPage > 0 {
		vars["per_page"] = perPage
	}
	return vars, nil
}
