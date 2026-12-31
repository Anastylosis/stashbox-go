package stashbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

var bg = context.Background()

func TestFindOne(t *testing.T) {
	s := newStub(t, `{"data":{"findScene":{"id":"1","title":null,"studio":null,"duration":null,"performers":[{"as":null,"performer":{"id":"2","name":"P"}}]}}}`)
	scene, found, err := s.FindScene(bg, "1")
	if err != nil || !found || scene.ID != "1" || scene.Title != "" || scene.Studio != nil || scene.Performers[0].Performer.Name != "P" {
		t.Fatalf("%+v %v %v", scene, found, err)
	}
	if _, found, err := newStub(t, `{"data":{"findScene":null}}`).FindScene(bg, "1"); found || err != nil {
		t.Errorf("unknown id: %v %v", found, err)
	}
	if _, _, err := s.FindScene(bg, " "); err == nil {
		t.Error("a blank id was accepted")
	}
}

// Each lookup sends what its name says; TestMain validates the requests.
func TestLookups(t *testing.T) {
	for want, call := range map[string]func(*Client) error{
		`findStudio(id: $v) {"v":"x"}`:                                 func(c *Client) error { _, _, err := c.FindStudio(bg, "x"); return err },
		`findStudio(name: $v) {"v":"x"}`:                               func(c *Client) error { _, _, err := c.FindStudioByName(bg, "x"); return err },
		`findTag(id: $v) {"v":"x"}`:                                    func(c *Client) error { _, _, err := c.FindTag(bg, "x"); return err },
		`findTag(name: $v) {"v":"x"}`:                                  func(c *Client) error { _, _, err := c.FindTagByName(bg, "x"); return err },
		`findTagOrAlias(name: $v) {"v":"x"}`:                           func(c *Client) error { _, _, err := c.FindTagByNameOrAlias(bg, "x"); return err },
		`findTagCategory(id: $v) {"v":"x"}`:                            func(c *Client) error { _, _, err := c.FindTagCategory(bg, "x"); return err },
		`findPerformer(id: $v) {"v":"x"}`:                              func(c *Client) error { _, _, err := c.FindPerformer(bg, "x"); return err },
		`findSite(id: $v) {"v":"x"}`:                                   func(c *Client) error { _, _, err := c.FindSite(bg, "x"); return err },
		`findSiteCategory(id: $v) {"v":3}`:                             func(c *Client) error { _, _, err := c.FindSiteCategory(bg, 3); return err },
		`searchTag(term: $term, limit: $limit) {"limit":5,"term":"x"}`: func(c *Client) error { _, err := c.SearchTags(bg, TagSearch{Term: " x ", Limit: 5}); return err },
		`searchStudio(term: $term, limit: $limit) {"term":"x"}`:        func(c *Client) error { _, err := c.SearchStudios(bg, StudioSearch{Term: "x"}); return err },
		`studios(studio_id: $studio) {"id":"p","studio":"s"}`:          func(c *Client) error { _, _, err := c.PerformerStudios(bg, "p", "s"); return err },
		`querySites { count`:                                           func(c *Client) error { _, err := c.Sites(bg); return err },
		`querySiteCategories { count`:                                  func(c *Client) error { _, err := c.SiteCategories(bg); return err },
		`queryTagCategories { count`:                                   func(c *Client) error { _, err := c.TagCategories(bg); return err },
		`me { id name roles email }`:                                   func(c *Client) error { _, err := c.Me(bg); return err },
		`getConfig {`:                                                  func(c *Client) error { _, err := c.Config(bg); return err },
		`version {`:                                                    func(c *Client) error { _, err := c.Version(bg); return err },
	} {
		s := newStub(t, `{"data":{}}`)
		_ = call(s.Client)
		query, vars, _ := strings.Cut(want, ` {"`)
		if !strings.Contains(s.asked[0].Query, query) || vars != "" && s.vars(t) != `{"`+vars {
			t.Errorf("want %s, sent %s %s", want, s.asked[0].Query, s.vars(t))
		}
	}
}

func TestSceneFilter(t *testing.T) {
	no := false
	for want, f := range map[string]SceneFilter{
		`{"input":{"direction":"DESC","page":1,"sort":"DATE"}}`:                                                           {},
		`{"input":{"direction":"ASC","page":1,"sort":"TITLE"}}`:                                                           {Sort: SceneByTitle, Direction: Ascending},
		`{"input":{"direction":"DESC","page":1,"parentStudio":"n","sort":"DATE","title":"x"}}`:                            {Title: "x", NetworkID: "n"},
		`{"input":{"direction":"DESC","page":1,"sort":"DATE","tags":{"modifier":"INCLUDES_ALL","value":["a","b"]}}}`:      {TagIDs: &IDFilter{MatchAll, []string{"a", "b", "a"}}},
		`{"input":{"direction":"DESC","page":1,"sort":"DATE","studios":{"modifier":"INCLUDES","value":["a"]}}}`:           {StudioIDs: &IDFilter{IDs: []string{"a"}}},
		`{"input":{"direction":"DESC","page":1,"sort":"DATE","studios":{"modifier":"IS_NULL","value":["` + noID + `"]}}}`: {HasStudio: &no},
		`{"input":{"date":{"modifier":"GREATER_THAN","value":"2020-01-01"},"direction":"DESC","page":1,"sort":"DATE"}}`:   {ReleaseDate: &DateFilter{GreaterThan, "2020-01-01"}},
		`{"input":{"date":{"modifier":"IS_NULL","value":""},"direction":"DESC","page":1,"sort":"DATE"}}`:                  {ReleaseDate: &DateFilter{Compare: IsNull}},
		`{"input":{"direction":"DESC","fingerprints":{"modifier":"INCLUDES","value":["a1"]},"page":1,"sort":"DATE"}}`:     {Fingerprints: []string{"a1"}},
		`{"input":{"direction":"DESC","page":1,"production_date":{"modifier":"EQUALS","value":"2020"},"sort":"DATE"}}`:    {Criteria: map[string]any{"production_date": map[string]any{"modifier": "EQUALS", "value": "2020"}}},
	} {
		s := newStub(t, `{"data":{"queryScenes":{"count":1,"scenes":[{"id":"1"}]}}}`)
		if scenes, n, err := s.FindScenes(bg, f, 0, 0); err != nil || n != 1 || len(scenes) != 1 {
			t.Errorf("%s: %v %d %v", want, scenes, n, err)
		} else if got := s.vars(t); got != want {
			t.Errorf("sent %s, want %s", got, want)
		}
	}
}

// What stash-box would drop, and so match everything, is refused unsent.
func TestFiltersRefused(t *testing.T) {
	yes := true
	for name, f := range map[string]SceneFilter{
		"no ids":              {TagIDs: &IDFilter{}},
		"blank id":            {PerformerIDs: &IDFilter{IDs: []string{""}}},
		"studios match all":   {StudioIDs: &IDFilter{MatchAll, []string{"a"}}},
		"two studio filters":  {StudioIDs: &IDFilter{IDs: []string{"a"}}, HasStudio: &yes},
		"no fingerprints":     {Fingerprints: []string{}},
		"an md5":              {Fingerprints: []string{strings.Repeat("a", 32)}},
		"not hex":             {Fingerprints: []string{"xyz"}},
		"blank title":         {Title: "  "},
		"blank date":          {ReleaseDate: &DateFilter{}},
		"text greater than":   {Code: &StringFilter{GreaterThan, "a"}},
		"date contains":       {ReleaseDate: &DateFilter{Contains, "2020"}},
		"trending upwards":    {Sort: SceneByTrending, Direction: Ascending},
		"page through extras": {Criteria: map[string]any{"page": 3}},
	} {
		s := newStub(t, `{}`)
		if _, _, err := s.FindScenes(bg, f, 1, 1); !errors.Is(err, ErrInvalidArgument) || len(s.asked) > 0 {
			t.Errorf("%s: err %v, %d sent", name, err, len(s.asked))
		}
	}
	s := newStub(t, `{}`)
	for name, err := range map[string]error{
		"scene search":     last(s.SearchScenes(bg, SceneSearch{Term: " "})),
		"legacy search":    last(s.LegacySearchScenes(bg, " ", 0)),
		"tag search":       last(s.SearchTags(bg, TagSearch{})),
		"performer search": last(s.SearchPerformers(bg, PerformerSearch{})),
		"unknown gender":   last(s.SearchPerformers(bg, PerformerSearch{Term: "x", Gender: UnknownGender})),
		"no studio":        func() error { _, _, err := s.FindStudio(bg, " "); return err }(),
		"blank scene id":   last(s.FindScenesByID(bg, "a", "")),
		"md5 lookup":       last(s.FindScenesByFingerprints(bg, [][]Hash{{{MD5, "a"}}})),
		"long hash":        last(s.FindScenesByFingerprints(bg, [][]Hash{{{OSHash, strings.Repeat("a", 17)}}})),
		"file, no hashes":  last(s.FindScenesByFingerprints(bg, [][]Hash{{}})),
	} {
		if !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("%s: err %v", name, err)
		}
	}
	if len(s.asked) > 0 {
		t.Errorf("%d requests sent", len(s.asked))
	}
}

func last[T any](_ T, err error) error { return err }

func TestFindScenesByID(t *testing.T) {
	batch := func(from, n int) string {
		var b strings.Builder
		for i := range n {
			if i > 0 {
				b.WriteString(",")
			}
			if from+i == 1 {
				fmt.Fprintf(&b, `"s%d":null`, i)
			} else {
				fmt.Fprintf(&b, `"s%d":{"id":"id%d"}`, i, from+i)
			}
		}
		return `{"data":{` + b.String() + `}}`
	}
	s := newStub(t, batch(0, 40), batch(40, 5))
	got, err := s.FindScenesByID(bg, ids(45)...)
	if err != nil || len(s.asked) != 2 || len(got) != 44 || got["id44"].ID != "id44" {
		t.Fatalf("%d scenes in %d requests, %v", len(got), len(s.asked), err)
	}
	if _, ok := got["id1"]; ok {
		t.Error("the unknown scene is in the map")
	}
	if got, err := s.FindScenesByID(bg); err != nil || len(got) != 0 {
		t.Errorf("no ids: %v %v", got, err)
	}
}

func TestFindPerformersByID(t *testing.T) {
	s := newStub(t, `{"data":{"s0":{"id":"a","name":"One"},"s1":null}}`)
	got, err := s.FindPerformersByID(bg, "a", "b")
	if err != nil || len(got) != 1 || got["a"].Name != "One" || s.vars(t) != `{"i0":"a","i1":"b"}` {
		t.Errorf("got %+v, %v, sent %s", got, err, s.vars(t))
	}
	if _, err := s.FindPerformersByID(bg, "a", " "); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("a blank id: %v", err)
	}
	if _, err := newStub(t, `{"data":{"s0":null}}`).FindPerformersByID(bg, "a", "b"); err == nil {
		t.Error("an answer that leaves one out passed")
	}
}

func TestFindScenesByFingerprints(t *testing.T) {
	answer := func(n int) string {
		return `{"data":{"findScenesBySceneFingerprints":[[{"id":"1"}]` + strings.Repeat(`,[]`, n-1) + `]}}`
	}
	files := make([][]Hash, 41)
	for i := range files {
		files[i] = []Hash{{OSHash, "a"}, {PHash, "b"}}
	}
	s := newStub(t, answer(40), answer(1))
	got, err := s.FindScenesByFingerprints(bg, files)
	if err != nil || len(s.asked) != 2 || len(got) != 41 || len(got[0]) != 1 || len(got[1]) != 0 || len(got[40]) != 1 {
		t.Fatalf("%d answers in %d requests, %v", len(got), len(s.asked), err)
	}
	if want := `{"fingerprints":[[{"algorithm":"OSHASH","hash":"a"},{"algorithm":"PHASH","hash":"b"}]]}`; s.vars(t) != want {
		t.Errorf("sent %s", s.vars(t))
	}
	if _, err := newStub(t, answer(2)).FindScenesByFingerprints(bg, files[:1]); err == nil {
		t.Error("an answer of the wrong length passed")
	}
}

func TestAllWalksThePages(t *testing.T) {
	page := func(from, n, total int) string {
		var b strings.Builder
		for i := range n {
			if i > 0 {
				b.WriteString(",")
			}
			fmt.Fprintf(&b, `{"id":"t%d"}`, from+i)
		}
		return fmt.Sprintf(`{"data":{"queryTags":{"count":%d,"tags":[%s]}}}`, total, b.String())
	}
	s := newStub(t, page(0, 100, 100), page(99, 51, 51)) // t99 shifted onto page 2; the count is the page's
	n := 0
	for _, err := range s.AllTags(bg, TagFilter{}) {
		if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 150 || len(s.asked) != 2 {
		t.Errorf("%d tags in %d requests", n, len(s.asked))
	}
	if want := `{"input":{"direction":"ASC","page":2,"per_page":100,"sort":"CREATED_AT"}}`; s.vars(t) != want {
		t.Errorf("sent %s", s.vars(t))
	}
	// A server that caps the page below what was asked for.
	s = newStub(t, page(0, 40, 90), page(40, 40, 90), page(80, 10, 90))
	n = 0
	for _, err := range s.AllTags(bg, TagFilter{}) {
		if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 90 || len(s.asked) != 3 {
		t.Errorf("capped pages: %d tags in %d requests", n, len(s.asked))
	}
	// Records deleted meanwhile leave the count too high: an empty page ends it.
	s = newStub(t, page(0, 40, 90), page(0, 0, 90))
	for _, err := range s.AllTags(bg, TagFilter{}) {
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(s.asked) != 2 {
		t.Errorf("an empty page did not end the walk: %d requests", len(s.asked))
	}
	// A server that ignores the page must not keep the walk going for ever.
	s = newStub(t, page(0, 100, 500))
	var last error
	for _, err := range s.AllTags(bg, TagFilter{}) {
		last = err
	}
	if last == nil || len(s.asked) != 2 {
		t.Errorf("repeated pages: %v after %d requests", last, len(s.asked))
	}
	s = newStub(t, page(0, 100, 500))
	for _, err := range s.AllTags(bg, TagFilter{Name: "x"}) {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	if len(s.asked) != 1 {
		t.Errorf("stopping early still sent %d requests", len(s.asked))
	}
}

func TestLegacySearchScenes(t *testing.T) {
	s := newStub(t, `{"data":{"searchScene":[{"id":"1"}]}}`)
	for limit, want := range map[int]string{0: `{"term":"x"}`, 3: `{"limit":3,"term":"x"}`} {
		got, err := s.LegacySearchScenes(bg, " x ", limit)
		if err != nil || len(got) != 1 || got[0].ID != "1" || s.vars(t) != want {
			t.Errorf("limit %d: %v, %v, sent %s", limit, got, err, s.vars(t))
		}
	}
}

func TestLegacySearchScenes_NoList(t *testing.T) {
	if got, err := newStub(t, `{"data":{"searchScene":null}}`).LegacySearchScenes(bg, "x", 0); err == nil {
		t.Errorf("null is %v", got)
	}
	if got, err := newStub(t, `{"data":{"searchScene":[]}}`).LegacySearchScenes(bg, "x", 0); err != nil || len(got) != 0 {
		t.Errorf("nothing found is %v, %v", got, err)
	}
}

func TestAllNotifications_UnknownKind(t *testing.T) {
	one := `{"created":"2026-01-02T03:04:05Z","data":{"__typename":"NewKind"}}`
	s := newStub(t, `{"data":{"queryNotifications":{"count":3,"notifications":[`+one+`,`+one+`,`+one+`]}}}`)
	n := 0
	for _, err := range s.AllNotifications(bg, NotificationFilter{}) {
		if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 3 {
		t.Errorf("%d of 3", n)
	}
}

func TestAllNotifications(t *testing.T) {
	item := func(scene, hash string) string {
		return `{"created":"2026-01-02T03:04:05Z","data":{"__typename":"FingerprintMovedScene","source_scene":{"id":"` + scene + `"},"target_scene":{"id":"t"},"fingerprint_hash":"` + hash + `"}}`
	}
	var first []string
	for i := range 99 {
		first = append(first, item(fmt.Sprintf("s%d", i), "a"))
	}
	first = append(first, item("s98", "b")) // another hash of the same scene, moved in one go
	page := func(items ...string) string {
		return `{"data":{"queryNotifications":{"count":101,"notifications":[` + strings.Join(items, ",") + `]}}}`
	}
	s := newStub(t, page(first...), page(item("s98", "b"), item("s99", "a"))) // one shifted onto page 2
	n := 0
	for _, err := range s.AllNotifications(bg, NotificationFilter{UnreadOnly: true}) {
		if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 101 || len(s.asked) != 2 {
		t.Errorf("%d notifications in %d requests", n, len(s.asked))
	}
	if want := `{"input":{"page":2,"per_page":100,"unread_only":true}}`; s.vars(t) != want {
		t.Errorf("sent %s", s.vars(t))
	}
}

func TestOtherFiltersAndSearches(t *testing.T) {
	yes := true
	s := newStub(t, `{"data":{"queryPerformers":{"count":0,"performers":[]},"queryStudios":{"count":0,"studios":[]},
		"searchScenes":{"count":7,"scenes":[{"id":"1"}]},
		"searchPerformers":{"count":2,"performers":[{"id":"1"}],"facets":{"genders":[{"gender":"MALE","count":2}]}}}}`)
	if _, _, err := s.FindPerformers(bg, PerformerFilter{Age: &IntFilter{LessThan, 30}, IsFavorite: &yes, Gender: UnknownGender}, 2, 5); err != nil {
		t.Error(err)
	}
	if want := `{"input":{"age":{"modifier":"LESS_THAN","value":30},"direction":"DESC","gender":"UNKNOWN","is_favorite":true,"page":2,"per_page":5,"sort":"CREATED_AT"}}`; s.vars(t) != want {
		t.Errorf("sent %s", s.vars(t))
	}
	if _, _, err := s.FindStudios(bg, StudioFilter{ParentIDs: &IDFilter{MatchNone, []string{"a"}}}, 1, 0); err != nil {
		t.Error(err)
	}
	if want := `{"input":{"direction":"ASC","page":1,"parent":{"modifier":"EXCLUDES","value":["a"]},"sort":"NAME"}}`; s.vars(t) != want {
		t.Errorf("sent %s", s.vars(t))
	}
	if r, err := s.SearchScenes(bg, SceneSearch{Term: "x"}); err != nil || r.Count != 7 || len(r.Scenes) != 1 || s.vars(t) != `{"page":1,"term":"x"}` {
		t.Errorf("%+v %v, sent %s", r, err, s.vars(t))
	}
	r, err := s.SearchPerformers(bg, PerformerSearch{Term: "x", Gender: Male, Page: 2, PerPage: 3})
	if err != nil || r.Count != 2 || len(r.Performers) != 1 || len(r.Genders) != 1 || r.Genders[0] != (GenderCount{Male, 2}) {
		t.Errorf("%+v %v", r, err)
	}
	if want := `{"filter":{"gender":"MALE"},"page":2,"per_page":3,"term":"x"}`; s.vars(t) != want {
		t.Errorf("sent %s", s.vars(t))
	}
}

func TestReplacedSelections(t *testing.T) {
	for want, o := range map[string]Option{"zzStudio": WithStudioFields(" zzStudio "), "zzPerformer": WithPerformerFields(" zzPerformer "), "zzTag": WithTagFields(" zzTag ")} {
		c := NewClient("https://box.test", o)
		got := map[string]string{"zzStudio": c.studioFields, "zzPerformer": c.performerFields, "zzTag": c.tagFields}
		for name, selection := range got {
			if (name == want) != (selection == " "+name+" ") {
				t.Errorf("%s: %s selects %.40s", want, name, selection)
			}
		}
	}
}

func TestReplacedSelection(t *testing.T) {
	s := newStub(t, `{"data":{"s0":{"id":"1","duration":5}}}`)
	WithSceneFields(" id duration ")(s.Client)
	got, err := s.FindScenesByID(bg, "1")
	if err != nil || got["1"].Duration != 5 || strings.Contains(s.asked[0].Query, "title") {
		t.Errorf("%v %v, sent %s", got, err, s.asked[0].Query)
	}
}
