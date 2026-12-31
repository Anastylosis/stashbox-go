//go:build integration

package stashbox

import (
	"cmp"
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"
)

// These run against the rig in dev/ (see docs/testing.md) and only read.

func rig(t *testing.T) *Client {
	t.Helper()
	if os.Getenv("STASHBOX_RIG") != "1" {
		t.Skip("STASHBOX_RIG is not 1; use dev/test.sh")
	}
	return NewClient(os.Getenv("STASHBOX_URL"), WithAPIKey(os.Getenv("STASHBOX_API_KEY")))
}

func env(name string) string { return os.Getenv("RIG_" + name) }

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestLiveServer(t *testing.T) {
	c := rig(t)
	v, err := c.Version(bg)
	check(t, err)
	if want := cmp.Or(os.Getenv("RIG_VERSION"), TestedStashBoxVersion); v.Version != want {
		t.Errorf("the rig runs %s, want %s", v.Version, want)
	}
	me, err := c.Me(bg)
	check(t, err)
	if me.Name != "rigadmin" || !slices.Contains(me.Roles, RoleAdmin) {
		t.Errorf("me = %+v", me)
	}
	cfg, err := NewClient(os.Getenv("STASHBOX_URL")).Config(bg)
	check(t, err)
	if cfg.VoteApplicationThreshold != 1 || cfg.VotingPeriod != 345600 {
		t.Errorf("config = %+v", cfg)
	}
}

func TestLiveErrors(t *testing.T) {
	rig(t)
	url := os.Getenv("STASHBOX_URL")
	if _, err := NewClient(url, WithAPIKey("nonsense")).Me(bg); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("bad key: %v", err)
	}
	if _, err := NewClient(url).Version(bg); !errors.Is(err, ErrForbidden) {
		t.Errorf("no key: %v", err)
	}
	reader := NewClient(url, WithAPIKey(os.Getenv("STASHBOX_READER_KEY")))
	if _, _, err := reader.FindScene(bg, env("SCENE")); err != nil {
		t.Errorf("reading as a reader: %v", err)
	}
	if _, err := reader.Execute(bg, `{ queryUsers(input: {}) { count } }`, nil); !errors.Is(err, ErrForbidden) {
		t.Errorf("missing role: %v", err)
	}
	var api *APIError
	if _, err := rig(t).Execute(bg, `{ notAField }`, nil); !errors.As(err, &api) || api.StatusCode != 422 {
		t.Errorf("rejected query: %#v", err)
	}
}

func TestLiveScene(t *testing.T) {
	c := rig(t)
	s, found, err := c.FindScene(bg, env("SCENE"))
	check(t, err)
	if !found || s.Title != "Rig Scene" || s.ReleaseDate != "2020-05-01" || s.ProductionDate != "2020-04" || s.Duration != 1800 ||
		s.Code != "RIG-001" || s.Director != "Rig Director" || s.Details != "Invented." || s.Created.IsZero() || s.Deleted {
		t.Errorf("scene = %+v", s)
	}
	if s.Studio == nil || s.Studio.Name != "Rig Studio" || s.Studio.Parent == nil || s.Studio.Parent.ID != env("NETWORK") {
		t.Errorf("studio = %+v", s.Studio)
	}
	if len(s.Tags) != 2 || len(s.Performers) != 2 || len(s.URLs) != 1 || s.URLs[0].Site.Name != "Rig Site" {
		t.Errorf("tags, performers, urls = %+v %+v %+v", s.Tags, s.Performers, s.URLs)
	}
	i := slices.IndexFunc(s.Performers, func(a Appearance) bool { return a.Performer.ID == env("PERFORMER") })
	if i < 0 || s.Performers[i].As != "Riggy" || s.Performers[1-i].As != "" {
		t.Errorf("performers = %+v", s.Performers)
	}
	if len(s.Fingerprints) != 2 || !s.Fingerprints[0].UserSubmitted || s.Fingerprints[0].Submissions != 1 || s.Fingerprints[0].Duration != 1801 {
		t.Errorf("fingerprints = %+v", s.Fingerprints)
	}
	if s, found, err := c.FindScene(bg, env("DELETED_SCENE")); err != nil || !found || !s.Deleted {
		t.Errorf("deleted scene = %+v %v %v", s, found, err)
	}
	if _, found, err := c.FindScene(bg, noID); found || err != nil {
		t.Errorf("unknown scene: %v %v", found, err)
	}
	byID, err := c.FindScenesByID(bg, env("SCENE"), noID, env("LOOSE_SCENE"))
	check(t, err)
	if len(byID) != 2 || !reflect.DeepEqual(byID[env("SCENE")], *mustScene(t, c, "SCENE")) {
		t.Errorf("by id = %+v", byID)
	}
}

func mustScene(t *testing.T, c *Client, name string) *Scene {
	t.Helper()
	s, _, err := c.FindScene(bg, env(name))
	check(t, err)
	return s
}

func TestLiveFingerprints(t *testing.T) {
	c := rig(t)
	got, err := c.FindScenesByFingerprints(bg, [][]Hash{
		{{OSHash, "a1"}, {PHash, "ffff0000ffff0000"}},
		{{OSHash, "dead"}},
		{{PHash, "ffff0000ffff0003"}}, // two bits off; the rig allows four
		{{OSHash, "00000000000000b2"}},
	})
	check(t, err)
	want := [][]string{{env("SCENE")}, nil, {env("SCENE")}, {env("LOOSE_SCENE")}}
	for i, scenes := range got {
		var ids []string
		for _, s := range scenes {
			ids = append(ids, s.ID)
		}
		if !slices.Equal(ids, want[i]) {
			t.Errorf("file %d: %v, want %v", i, ids, want[i])
		}
	}
	many := make([][]Hash, 41)
	for i := range many {
		many[i] = []Hash{{OSHash, "b2"}}
	}
	if got, err = c.FindScenesByFingerprints(bg, many); err != nil || len(got) != 41 || len(got[40]) != 1 {
		t.Errorf("41 files: %d answers, %v", len(got), err)
	}
	// The server's own limit, which the batching is for.
	raw := make([][]map[string]any, 41)
	for i := range raw {
		raw[i] = []map[string]any{{"algorithm": "OSHASH", "hash": "b2"}}
	}
	if _, err := c.Execute(bg, `query($f: [[FingerprintQueryInput!]!]!) { findScenesBySceneFingerprints(fingerprints: $f) { id } }`, map[string]any{"f": raw}); err == nil {
		t.Error("the server took 41 files in one request; the batch size can grow")
	}
}

func TestLiveSceneFilters(t *testing.T) {
	c := rig(t)
	yes, no := true, false
	const filler = 240
	one, two := []string{"SCENE"}, []string{"SCENE", "LOOSE_SCENE"}
	for name, f := range map[string]struct {
		filter SceneFilter
		want   []string
		count  int
	}{
		"title":           {SceneFilter{Title: "rig scene"}, one, 1},
		"url":             {SceneFilter{URL: "https://site.rig.test/scene"}, one, 1},
		"url in part":     {SceneFilter{URL: "site.rig.test"}, nil, 0},
		"code":            {SceneFilter{Code: &StringFilter{Contains, "rig-0"}}, one, 1},
		"no code":         {SceneFilter{Code: &StringFilter{Compare: IsNull}}, []string{"LOOSE_SCENE"}, filler + 1},
		"after":           {SceneFilter{ReleaseDate: &DateFilter{GreaterThan, "2018-12-31"}}, two, 2},
		"undated":         {SceneFilter{ReleaseDate: &DateFilter{Compare: IsNull}}, nil, 0},
		"studio":          {SceneFilter{StudioIDs: &IDFilter{IDs: []string{env("STUDIO")}}}, one, 1},
		"not the studio":  {SceneFilter{StudioIDs: &IDFilter{MatchNone, []string{env("STUDIO")}}}, []string{"LOOSE_SCENE"}, filler + 1},
		"has studio":      {SceneFilter{HasStudio: &yes}, one, 1},
		"no studio":       {SceneFilter{HasStudio: &no}, []string{"LOOSE_SCENE"}, filler + 1},
		"network":         {SceneFilter{NetworkID: env("NETWORK")}, one, 1},
		"any tag":         {SceneFilter{TagIDs: &IDFilter{IDs: []string{env("TAG"), env("OTHER_TAG")}}}, two, 2},
		"all tags":        {SceneFilter{TagIDs: &IDFilter{MatchAll, []string{env("TAG"), env("OTHER_TAG"), env("TAG")}}}, one, 1},
		"without a tag":   {SceneFilter{TagIDs: &IDFilter{MatchNone, []string{env("OTHER_TAG")}}}, []string{"LOOSE_SCENE"}, filler + 1},
		"performer":       {SceneFilter{PerformerIDs: &IDFilter{IDs: []string{env("PERFORMER")}}}, one, 1},
		"fingerprint":     {SceneFilter{Fingerprints: []string{"b2", "dead"}}, []string{"LOOSE_SCENE"}, 1},
		"favorites":       {SceneFilter{Favorites: FavoritePerformers}, one, 1},
		"favorite studio": {SceneFilter{Favorites: FavoriteStudios}, nil, 0},
		"submitted by me": {SceneFilter{SubmittedByMe: true}, two, 2},
		"deleted":         {SceneFilter{Title: "Rig Deleted"}, nil, 0},
	} {
		scenes, n, err := c.FindScenes(bg, f.filter, 1, 3)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if n != f.count {
			t.Errorf("%s: %d matches, want %d", name, n, f.count)
		}
		for _, w := range f.want {
			if !slices.ContainsFunc(scenes, func(s Scene) bool { return s.ID == env(w) }) {
				t.Errorf("%s: %s is missing", name, w)
			}
		}
	}
	for _, sort := range []SceneSort{SceneByTitle, SceneByDate, SceneByDuration, SceneByPopularity, SceneByTrending, SceneByCreated, SceneByUpdated} {
		if _, _, err := c.FindScenes(bg, SceneFilter{Sort: sort}, 1, 1); err != nil {
			t.Errorf("sort %s: %v", sort, err)
		}
	}
}

func TestLiveAllScenes(t *testing.T) {
	c := rig(t)
	WithSceneFields(" id created ")(c)
	seen := map[string]bool{}
	var prev Scene
	for s, err := range c.AllScenes(bg, SceneFilter{}) {
		check(t, err)
		if seen[s.ID] || s.Created.Before(prev.Created) {
			t.Fatalf("scene %s repeated or out of order", s.ID)
		}
		seen[s.ID], prev = true, s
	}
	if len(seen) != 242 {
		t.Errorf("walked %d scenes, want 242", len(seen))
	}
}

// The filters left out of the Go types because the server ignores them. One
// that starts to work belongs in the types.
func TestLiveIgnoredFilters(t *testing.T) {
	c := rig(t)
	str := map[string]any{"modifier": "EQUALS", "value": "nothing has this"}
	num := map[string]any{"modifier": "EQUALS", "value": 9999}
	mod := map[string]any{"modifier": "EQUALS", "location": "nowhere"}
	_, performers, err := c.FindPerformers(bg, PerformerFilter{}, 1, 1)
	check(t, err)
	for k, v := range map[string]any{
		"alias": "nothing has this", "eye_color": map[string]any{"modifier": "EQUALS", "value": "RED"}, "hair_color": map[string]any{"modifier": "EQUALS", "value": "BALD"},
		"height": num, "cup_size": str, "band_size": num, "waist_size": num, "hip_size": num, "breast_type": map[string]any{"modifier": "EQUALS", "value": "FAKE"},
		"career_start_year": num, "career_end_year": num, "tattoos": mod, "piercings": mod,
	} {
		if _, n, err := c.FindPerformers(bg, PerformerFilter{Criteria: map[string]any{k: v}}, 1, 1); err != nil || n != performers {
			t.Errorf("performer filter %s now matches %d of %d (%v)", k, n, performers, err)
		}
	}
	_, scenes, err := c.FindScenes(bg, SceneFilter{}, 1, 1)
	check(t, err)
	for k, v := range map[string]any{"alias": str, "production_date": map[string]any{"modifier": "EQUALS", "value": "1900-01-01"}} {
		if _, n, err := c.FindScenes(bg, SceneFilter{Criteria: map[string]any{k: v}}, 1, 1); err != nil || n != scenes {
			t.Errorf("scene filter %s now matches %d of %d (%v)", k, n, scenes, err)
		}
	}
	if _, n, err := c.FindTags(bg, TagFilter{Criteria: map[string]any{"text": "nothing has this"}}, 1, 1); err != nil || n != 2 {
		t.Errorf("tag filter text now matches %d of 2 (%v)", n, err)
	}
}

func TestLivePerformers(t *testing.T) {
	c := rig(t)
	p, found, err := c.FindPerformer(bg, env("PERFORMER"))
	check(t, err)
	if !found || p.Name != "Rig Performer" || p.Gender != Female || p.BirthDate != "1990-05" || p.Age < 30 || p.Height != 170 || p.CupSize != "C" ||
		p.BandSize != 34 || p.WaistSize != 26 || p.HipSize != 36 || p.BreastType != "NATURAL" || p.EyeColor != "GREEN" || p.HairColor != "BLACK" ||
		p.CareerStartYear != 2012 || p.CareerEndYear != 2020 || len(p.Tattoos) != 1 || len(p.Piercings) != 1 || p.SceneCount != 1 || !p.IsFavorite {
		t.Errorf("performer = %+v", p)
	}
	if !slices.Contains(p.MergedIDs, env("MERGED_PERFORMER")) {
		t.Errorf("merged ids = %v", p.MergedIDs)
	}
	old, found, err := c.FindPerformer(bg, env("MERGED_PERFORMER"))
	if err != nil || !found || !old.Deleted || old.MergedIntoID != env("PERFORMER") {
		t.Errorf("merged performer = %+v %v %v", old, found, err)
	}
	const nobody = "00000000-0000-7000-8000-000000000000"
	if many, err := c.FindPerformersByID(bg, env("PERFORMER"), nobody, env("MERGED_PERFORMER")); err != nil || len(many) != 2 ||
		many[env("PERFORMER")].Name != "Rig Performer" || !many[env("MERGED_PERFORMER")].Deleted {
		t.Errorf("performers by id = %+v %v", many, err)
	}
	studios, found, err := c.PerformerStudios(bg, env("PERFORMER"), "")
	if err != nil || !found || len(studios) != 1 || studios[0].Studio.ID != env("STUDIO") || studios[0].SceneCount != 1 {
		t.Errorf("studios = %+v %v %v", studios, found, err)
	}

	yes := true
	for name, f := range map[string]struct {
		filter PerformerFilter
		want   string
	}{
		"name":           {PerformerFilter{Name: "performer"}, "PERFORMER"},
		"disambiguation": {PerformerFilter{NameOrDisambiguation: "the first"}, "PERFORMER"},
		"exact disamb.":  {PerformerFilter{Disambiguation: &StringFilter{Value: "the first"}}, "PERFORMER"},
		"url":            {PerformerFilter{URL: "https://site.rig.test/performer"}, "PERFORMER"},
		"gender":         {PerformerFilter{Gender: Female}, "PERFORMER"},
		"unknown gender": {PerformerFilter{Gender: UnknownGender}, "UNKNOWN_PERFORMER"},
		"ethnicity":      {PerformerFilter{Ethnicity: "OTHER"}, "PERFORMER"},
		"no ethnicity":   {PerformerFilter{Ethnicity: UnknownEthnicity}, "UNKNOWN_PERFORMER"},
		"country":        {PerformerFilter{Country: &StringFilter{Value: "PL"}}, "PERFORMER"},
		"birth year":     {PerformerFilter{BirthYear: &IntFilter{Value: 1990}}, "PERFORMER"},
		"birth date":     {PerformerFilter{BirthDate: &DateFilter{LessThan, "1991"}}, "PERFORMER"},
		"age":            {PerformerFilter{Age: &IntFilter{GreaterThan, 20}}, "PERFORMER"},
		"favorite":       {PerformerFilter{IsFavorite: &yes}, "PERFORMER"},
		"performed with": {PerformerFilter{PerformedWith: env("PERFORMER")}, "UNKNOWN_PERFORMER"},
	} {
		got, n, err := c.FindPerformers(bg, f.filter, 1, 5)
		if err != nil || n != 1 || len(got) != 1 || got[0].ID != env(f.want) {
			t.Errorf("%s: %d matches, %v", name, n, err)
		}
	}
	for _, sort := range []PerformerSort{PerformerByName, PerformerByBirthDate, PerformerByDeathDate, PerformerBySceneCount, PerformerByCareerStart,
		PerformerByDebut, PerformerByLastScene, PerformerByPopularity, PerformerByCreated, PerformerByUpdated} {
		for _, studio := range []string{"", env("STUDIO")} {
			got, n, err := c.FindPerformers(bg, PerformerFilter{Sort: sort, StudioID: studio}, 1, 5)
			if err != nil || n != 2 || len(got) != 2 {
				t.Errorf("sort %s, studio %q: %d matches, %v", sort, studio, n, err)
			}
		}
	}
	n := 0
	for _, err := range c.AllPerformers(bg, PerformerFilter{}) {
		check(t, err)
		n++
	}
	if n != 2 {
		t.Errorf("walked %d performers", n)
	}
}

func TestLiveStudiosAndTags(t *testing.T) {
	c := rig(t)
	s, found, err := c.FindStudioByName(bg, "RIG studio")
	if err != nil || !found || s.ID != env("STUDIO") || s.Parent == nil || s.Parent.Name != "Rig Network" || !slices.Equal(s.Aliases, []string{"Rigworks"}) || len(s.URLs) != 1 {
		t.Errorf("studio = %+v %v %v", s, found, err)
	}
	if _, found, err := c.FindStudioByName(bg, "Rigworks"); found || err != nil {
		t.Errorf("a studio alias counted as its name: %v %v", found, err)
	}
	yes, no := true, false
	for name, f := range map[string]struct {
		filter StudioFilter
		want   string
	}{
		"name":        {StudioFilter{Name: "studio"}, "STUDIO"},
		"alias":       {StudioFilter{AnyName: "rigwork"}, "STUDIO"},
		"url":         {StudioFilter{URL: "https://site.rig.test/studio"}, "STUDIO"},
		"parent":      {StudioFilter{ParentIDs: &IDFilter{IDs: []string{env("NETWORK")}}}, "STUDIO"},
		"not parent":  {StudioFilter{ParentIDs: &IDFilter{MatchNone, []string{env("NETWORK")}}}, "NETWORK"},
		"has parent":  {StudioFilter{HasParent: &yes}, "STUDIO"},
		"no parent":   {StudioFilter{HasParent: &no}, "NETWORK"},
		"no favorite": {StudioFilter{Name: "network", IsFavorite: &no}, "NETWORK"},
	} {
		got, n, err := c.FindStudios(bg, f.filter, 1, 5)
		if err != nil || n != 1 || len(got) != 1 || got[0].ID != env(f.want) {
			t.Errorf("%s: %d matches, %v", name, n, err)
		}
	}
	if s, found, err := c.FindStudio(bg, env("NETWORK")); err != nil || !found || s.Parent != nil {
		t.Errorf("network = %+v %v %v", s, found, err)
	}

	tag, found, err := c.FindTagByNameOrAlias(bg, "RIG ALIAS")
	if err != nil || !found || tag.ID != env("TAG") || tag.Category == nil || tag.Category.Group != TagGroupScene || tag.Description == "" {
		t.Errorf("tag = %+v %v %v", tag, found, err)
	}
	if _, found, err := c.FindTagByName(bg, "rig alias"); found || err != nil {
		t.Errorf("a tag alias counted as its name: %v %v", found, err)
	}
	for name, f := range map[string]TagFilter{"alias": {NameOrAlias: "alias"}, "name": {Name: "rig t"}, "category": {CategoryID: env("TAG_CATEGORY")}} {
		if got, n, err := c.FindTags(bg, f, 1, 5); err != nil || n != 1 || got[0].ID != env("TAG") {
			t.Errorf("tags by %s: %d matches, %v", name, n, err)
		}
	}
	if tag, found, err := c.FindTag(bg, env("OTHER_TAG")); err != nil || !found || tag.Category != nil {
		t.Errorf("other tag = %+v %v %v", tag, found, err)
	}
	cats, err := c.TagCategories(bg)
	if err != nil || len(cats) != 1 {
		t.Errorf("tag categories = %+v %v", cats, err)
	}
	if cat, found, err := c.FindTagCategory(bg, env("TAG_CATEGORY")); err != nil || !found || cat.Name != "Rig Category" {
		t.Errorf("tag category = %+v %v %v", cat, found, err)
	}
	n := 0
	for _, err := range c.AllTags(bg, TagFilter{}) {
		check(t, err)
		n++
	}
	for _, err := range c.AllStudios(bg, StudioFilter{}) {
		check(t, err)
		n++
	}
	if n != 4 {
		t.Errorf("walked %d tags and studios, want 4", n)
	}
}

func TestLiveSites(t *testing.T) {
	c := rig(t)
	sites, err := c.Sites(bg)
	check(t, err)
	// stash-box comes with a site of its own, "Home".
	i := slices.IndexFunc(sites, func(s Site) bool { return s.ID == env("SITE") })
	if i < 0 || sites[i].Category == nil || sites[i].Category.SortOrder != 7 || len(sites[i].ValidTypes) != 3 || !sites[i].Highlighted {
		t.Errorf("sites = %+v", sites)
	}
	if s, found, err := c.FindSite(bg, env("SITE")); err != nil || !found || s.URL != "https://site.rig.test" {
		t.Errorf("site = %+v %v %v", s, found, err)
	}
	cats, err := c.SiteCategories(bg)
	if err != nil || len(cats) != 1 {
		t.Fatalf("site categories = %+v %v", cats, err)
	}
	if cat, found, err := c.FindSiteCategory(bg, cats[0].ID); err != nil || !found || cat.Name != "Rig Sites" {
		t.Errorf("site category = %+v %v %v", cat, found, err)
	}
	if _, found, err := c.FindSiteCategory(bg, 9999); found || err != nil {
		t.Errorf("unknown site category: %v %v", found, err)
	}
}

func TestLiveSearch(t *testing.T) {
	c := rig(t)
	for name, term := range map[string]string{"text": "rig scene", "id": env("SCENE"), "link": "https://site.rig.test/scene"} {
		got, err := c.SearchScenes(bg, SceneSearch{Term: term, PerPage: 5})
		if err != nil || got.Count < 1 || len(got.Scenes) < 1 || got.Scenes[0].ID != env("SCENE") {
			t.Errorf("scenes by %s: %+v, %v", name, got, err)
		}
	}
	for _, limit := range []int{0, 1} {
		if got, err := c.LegacySearchScenes(bg, "rig scene", limit); err != nil || len(got) < 1 || got[0].ID != env("SCENE") || limit > 0 && len(got) > limit {
			t.Errorf("legacy search, limit %d: %+v, %v", limit, got, err)
		}
	}
	// A looked-up id is the same single answer on every page.
	if got, err := c.SearchScenes(bg, SceneSearch{Term: env("SCENE"), Page: 2, PerPage: 5}); err != nil || len(got.Scenes) != 1 {
		t.Errorf("page 2 of an id: %+v, %v", got, err)
	}
	if got, err := c.SearchScenes(bg, SceneSearch{Term: env("DELETED_SCENE")}); err != nil || len(got.Scenes) != 1 || !got.Scenes[0].Deleted {
		t.Errorf("a deleted id: %+v, %v", got, err)
	}
	p, err := c.SearchPerformers(bg, PerformerSearch{Term: "riggy alias"})
	if err != nil || p.Count < 1 || p.Performers[0].ID != env("PERFORMER") || !slices.Contains(p.Genders, GenderCount{Female, 1}) {
		t.Errorf("performers = %+v, %v", p, err)
	}
	p, err = c.SearchPerformers(bg, PerformerSearch{Term: "rig", Gender: Male})
	if err != nil || p.Count != 0 {
		t.Errorf("male performers = %+v, %v", p, err)
	}
	if p, err := c.SearchPerformers(bg, PerformerSearch{Term: env("PERFORMER"), Gender: Male}); err != nil || len(p.Performers) != 1 || p.Genders != nil {
		t.Errorf("performer by id = %+v, %v", p, err)
	}
	for _, term := range []string{"rigworks", env("STUDIO")} {
		if got, err := c.SearchStudios(bg, StudioSearch{Term: term, Limit: 5}); err != nil || len(got.Studios) < 1 || got.Studios[0].ID != env("STUDIO") {
			t.Errorf("studios for %s = %+v, %v", term, got, err)
		}
	}
	for _, term := range []string{"rig alias", env("TAG")} {
		if got, err := c.SearchTags(bg, TagSearch{Term: term, Limit: 5}); err != nil || len(got.Tags) < 1 || got.Tags[0].ID != env("TAG") {
			t.Errorf("tags for %s = %+v, %v", term, got, err)
		}
	}
}
