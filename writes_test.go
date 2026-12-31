package stashbox

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vektah/gqlparser/v2/ast"
)

func fullScene() SceneDetails {
	return SceneDetails{Title: new("x"), Details: new("x"), ReleaseDate: new("2020"), ProductionDate: new("2020-05"), StudioID: new("x"),
		Duration: new(1), Director: new("x"), Code: new("x"), URLs: []URLInput{{"u", "s"}}, Performers: []AppearanceInput{{"p", "as"}},
		TagIDs: []string{"t"}, ImageIDs: []string{"i"}, Fingerprints: []FingerprintInput{{Hash: Hash{OSHash, "a"}, Duration: 1, UserIDs: []string{"u"}}}}
}

func fullPerformer() PerformerDetails {
	mods := []BodyModification{{"arm", "x"}}
	return PerformerDetails{Name: new("x"), Disambiguation: new("x"), Gender: new(Male), BirthDate: new("2020-05-01"), DeathDate: new("2020"),
		Ethnicity: new(EthnicityAsian), Country: new("PL"), EyeColor: new(EyesBlue), HairColor: new(HairBlack), Height: new(1), CupSize: new("C"),
		BandSize: new(1), WaistSize: new(1), HipSize: new(1), BreastType: new(BreastsNatural), CareerStartYear: new(1), CareerEndYear: new(1),
		Aliases: []string{"a"}, URLs: []URLInput{{"u", "s"}}, Tattoos: mods, Piercings: mods, ImageIDs: []string{"i"}}
}

func fullStudio() StudioDetails {
	return StudioDetails{Name: new("x"), ParentID: new("x"), Aliases: []string{"a"}, URLs: []URLInput{{"u", "s"}}, ImageIDs: []string{"i"}}
}

func fullTag() TagDetails {
	return TagDetails{Name: new("x"), Description: new("x"), CategoryID: new("x"), Aliases: []string{"a"}}
}

// Every field of each write input can be set, or is left out for the reason
// given; the calls below fill all the Go fields.
func TestInputsCoverTheSchema(t *testing.T) {
	excluded := map[string]string{
		"PerformerCreateInput.draft_id":    "stash-box ignores it",
		"FingerprintSubmission.unmatch":    "deprecated",
		"SceneDraftInput.url":              "deprecated",
		"FingerprintEditInput.submissions": "deprecated",
		"FingerprintEditInput.updated":     "deprecated",
	}
	hash := FingerprintInput{Hash: Hash{OSHash, "a"}, Duration: 1, UserIDs: []string{"u"}}
	newScene, newPerformer := fullScene(), fullPerformer()
	newScene.DraftID, newPerformer.DraftID = new("d"), new("d")
	newScene.Fingerprints = []FingerprintInput{{Hash: hash.Hash, Duration: 1}}
	merge := EditRequest{Operation: OpMerge, TargetID: "1", MergeSourceIDs: []string{"2"}, Comment: "x", Bot: true}
	create := EditRequest{Operation: OpCreate}
	ref := DraftRef{"x", "1"}
	for _, c := range []struct {
		typ  string
		call func(*Client) error
	}{
		{"SceneCreateInput", func(c *Client) error { _, err := c.CreateScene(bg, fullScene()); return err }},
		{"SceneUpdateInput", func(c *Client) error { _, err := c.UpdateScene(bg, "1", fullScene()); return err }},
		{"PerformerCreateInput", func(c *Client) error { _, err := c.CreatePerformer(bg, fullPerformer()); return err }},
		{"PerformerUpdateInput", func(c *Client) error { _, err := c.UpdatePerformer(bg, "1", fullPerformer()); return err }},
		{"StudioCreateInput", func(c *Client) error { _, err := c.CreateStudio(bg, fullStudio()); return err }},
		{"StudioUpdateInput", func(c *Client) error { _, err := c.UpdateStudio(bg, "1", fullStudio()); return err }},
		{"TagCreateInput", func(c *Client) error { _, err := c.CreateTag(bg, fullTag()); return err }},
		{"TagUpdateInput", func(c *Client) error { _, err := c.UpdateTag(bg, "1", fullTag()); return err }},
		{"SceneEditDetailsInput", func(c *Client) error { _, err := c.SubmitSceneEdit(bg, create, &newScene); return err }},
		{"PerformerEditDetailsInput", func(c *Client) error { _, err := c.SubmitPerformerEdit(bg, create, &newPerformer, nil); return err }},
		{"PerformerEditInput", func(c *Client) error {
			_, err := c.SubmitPerformerEdit(bg, merge, nil, &AliasOptions{new(true), new(false)})
			return err
		}},
		{"StudioEditDetailsInput", func(c *Client) error { _, err := c.SubmitStudioEdit(bg, create, new(fullStudio())); return err }},
		{"TagEditDetailsInput", func(c *Client) error { _, err := c.SubmitTagEdit(bg, create, new(fullTag())); return err }},
		{"SiteCreateInput", func(c *Client) error {
			_, err := c.CreateSite(bg, SiteInput{"x", "x", "x", "x", []SiteType{SiteForScenes}, 1, true, new("")})
			return err
		}},
		{"SiteUpdateInput", func(c *Client) error {
			_, err := c.UpdateSite(bg, "1", SiteInput{"x", "x", "x", "x", []SiteType{SiteForScenes}, 1, true, new("")})
			return err
		}},
		{"SiteCategoryCreateInput", func(c *Client) error {
			_, err := c.CreateSiteCategory(bg, SiteCategoryInput{"x", "x", new(0)})
			return err
		}},
		{"SiteCategoryUpdateInput", func(c *Client) error {
			_, err := c.UpdateSiteCategory(bg, 1, SiteCategoryInput{"x", "x", new(0)})
			return err
		}},
		{"TagCategoryCreateInput", func(c *Client) error {
			_, err := c.CreateTagCategory(bg, TagCategoryInput{"x", TagGroupScene, "x"})
			return err
		}},
		{"TagCategoryUpdateInput", func(c *Client) error {
			_, err := c.UpdateTagCategory(bg, "1", TagCategoryInput{"x", TagGroupScene, "x"})
			return err
		}},
		{"SceneDraftInput", func(c *Client) error {
			_, err := c.SubmitSceneDraft(bg, SceneDraftInput{"1", "x", "x", "x", "x", []string{"u"}, "2020", "2020", &ref, []DraftRef{ref}, []DraftRef{ref}, []FingerprintInput{{Hash: hash.Hash, Duration: 1}}, []byte("x")})
			return err
		}},
		{"PerformerDraftInput", func(c *Client) error {
			_, err := c.SubmitPerformerDraft(bg, PerformerDraftInput{"1", "x", "x", "x", "x", "2020", "2020", []string{"u"}, "x", "x", "x", "x", "x", "x", "x", "x", "x", 1, 1, []byte("x")})
			return err
		}},
		{"FingerprintSubmission", func(c *Client) error { return c.SubmitFingerprint(bg, "1", hash, ClaimWrong) }},
		{"FingerprintBatchSubmission", func(c *Client) error {
			_, err := c.SubmitFingerprints(bg, []FingerprintSubmission{{"1", hash.Hash, 1}})
			return err
		}},
		{"MoveFingerprintSubmissionsInput", func(c *Client) error { return c.MoveFingerprints(bg, "1", "2", []Hash{hash.Hash}) }},
		{"DeleteFingerprintSubmissionsInput", func(c *Client) error { return c.DeleteFingerprints(bg, "1", []Hash{hash.Hash}) }},
		{"UserCreateInput", func(c *Client) error {
			_, err := c.CreateUser(bg, NewAccount{"x", "x", "x", []Role{RoleRead}, "1"})
			return err
		}},
		{"UserUpdateInput", func(c *Client) error {
			_, err := c.UpdateUser(bg, "1", AccountUpdate{new("x"), new("x"), new("x"), []Role{RoleRead}})
			return err
		}},
		{"NewUserInput", func(c *Client) error { _, err := c.Register(bg, "x", "1"); return err }},
		{"ActivateNewUserInput", func(c *Client) error { _, err := c.Activate(bg, "1", "x", "x"); return err }},
		{"GenerateInviteCodeInput", func(c *Client) error {
			_, err := c.CreateInviteCodes(bg, InviteOptions{2, 3, time.Hour})
			return err
		}},
		{"UpdateEditCommentInput", func(c *Client) error { _, err := c.UpdateEditComment(bg, "1", "x", "x"); return err }},
		{"HideEditCommentInput", func(c *Client) error { _, err := c.HideEditComment(bg, "1", true, "x"); return err }},
		{"AmendEditInput", func(c *Client) error {
			_, err := c.AmendEdit(bg, "1", EditAmendment{"x", []string{"title"}, map[string][]int{"urls": {0}}, map[string][]int{"urls": {0}}})
			return err
		}},
		{"QueryExistingSceneInput", func(c *Client) error {
			_, _, err := c.FindExistingScenes(bg, ExistingSceneQuery{"x", "1", []Hash{hash.Hash}})
			return err
		}},
		{"QueryExistingPerformerInput", func(c *Client) error {
			_, _, err := c.FindExistingPerformers(bg, ExistingPerformerQuery{"x", "x", []string{"u"}})
			return err
		}},
	} {
		s := newStub(t, `{"data":{}}`)
		_ = call(t, c.typ, s, c.call)
		if len(s.asked) == 0 {
			t.Errorf("%s: nothing was sent", c.typ)
			continue
		}
		in := s.asked[0].Variables["input"]
		if list, ok := in.([]any); ok {
			in = list[0]
		}
		sent, ok := in.(map[string]any)
		if !ok {
			t.Errorf("%s: sent %v", c.typ, s.asked[0].Variables)
			continue
		}
		def := schema.Types[c.typ]
		if strings.HasSuffix(c.typ, "EditDetailsInput") {
			sent = sent["details"].(map[string]any)
		}
		delete(excluded, "FingerprintInput.user_ids")
		if c.typ == "SceneEditDetailsInput" || c.typ == "SceneDraftInput" {
			excluded["FingerprintInput.user_ids"] = "ignored there"
		}
		checkInput(t, c.typ, def, sent, excluded)
	}
}

func call(t *testing.T, name string, s *stub, f func(*Client) error) error {
	t.Helper()
	err := f(s.Client)
	if len(s.asked) == 0 {
		t.Errorf("%s: %v", name, err)
	}
	return err
}

func checkInput(t *testing.T, path string, def *ast.Definition, sent map[string]any, excluded map[string]string) {
	t.Helper()
	for _, f := range def.Fields {
		v, ok := sent[f.Name]
		if !ok && !deprecated(f) && excluded[path+"."+f.Name] == "" {
			t.Errorf("%s.%s cannot be set", path, f.Name)
		}
		if list, ok := v.([]any); ok && len(list) > 0 {
			v = list[0]
		}
		if inner := schema.Types[f.Type.Name()]; inner != nil && inner.Kind == ast.InputObject {
			if m, ok := v.(map[string]any); ok && !strings.HasPrefix(path, "QueryExisting") && f.Name != "details" {
				checkInput(t, f.Type.Name(), inner, m, excluded)
			}
		}
	}
}

// What nil, zero and empty values turn into, in each kind of write.
func TestDetailsByMode(t *testing.T) {
	d := SceneDetails{Title: new(""), StudioID: new(""), Duration: new(0), TagIDs: []string{}}
	s := newStub(t, `{"data":{"sceneEdit":{"id":"1"}}}`)
	if _, err := s.SubmitSceneEdit(bg, EditRequest{Operation: OpModify, TargetID: "1"}, &d); err != nil {
		t.Fatal(err)
	}
	if got, want := s.vars(t), `{"input":{"details":{"duration":null,"studio_id":null,"tag_ids":[],"title":null},"edit":{"id":"1","operation":"MODIFY"}}}`; got != want {
		t.Errorf("edit sent %s", got)
	}
	s = newStub(t, `{"data":{"tagUpdate":{"id":"1"}}}`)
	if _, err := s.UpdateTag(bg, "1", TagDetails{Description: new(""), Aliases: []string{}}); err != nil {
		t.Fatal(err)
	}
	if got, want := s.vars(t), `{"input":{"aliases":[],"description":"","id":"1"}}`; got != want {
		t.Errorf("update sent %s", got)
	}
	s = newStub(t, `{"data":{"performerEdit":{"id":"1"}}}`)
	if _, err := s.SubmitPerformerEdit(bg, EditRequest{Operation: OpMerge, TargetID: "1", MergeSourceIDs: []string{"2"}}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.vars(t), `"details":{}`) {
		t.Errorf("a merge has to have details: %s", s.vars(t))
	}
}

// Whatever stash-box would ignore, cap, wipe or crash on is refused unsent.
func TestWritesRefused(t *testing.T) {
	noTags := fullScene()
	noTags.TagIDs = nil
	noStudio := fullScene()
	noStudio.StudioID = new("")
	badDate := fullScene()
	badDate.ReleaseDate = new("2020-13")
	drafted := fullPerformer()
	drafted.DraftID = new("d")
	hash := FingerprintInput{Hash: Hash{OSHash, "a"}, Duration: 1}
	modify := EditRequest{Operation: OpModify, TargetID: "1"}
	scene := func(r EditRequest, d *SceneDetails) func(*Client) error {
		return func(c *Client) error { _, err := c.SubmitSceneEdit(bg, r, d); return err }
	}
	for name, f := range map[string]func(*Client) error{
		"update without tags":        func(c *Client) error { _, err := c.UpdateScene(bg, "1", noTags); return err },
		"update removing the studio": func(c *Client) error { _, err := c.UpdateScene(bg, "1", noStudio); return err },
		"update with a bad date":     func(c *Client) error { _, err := c.UpdateScene(bg, "1", badDate); return err },
		"update without id":          func(c *Client) error { _, err := c.UpdateScene(bg, "", fullScene()); return err },
		"update without description": func(c *Client) error { _, err := c.UpdateTag(bg, "1", TagDetails{Aliases: []string{}}); return err },
		"create from a draft":        func(c *Client) error { _, err := c.CreatePerformer(bg, drafted); return err },
		"user update without roles":  func(c *Client) error { _, err := c.UpdateUser(bg, "1", AccountUpdate{}); return err },
		"create with a target":       scene(EditRequest{Operation: OpCreate, TargetID: "1"}, new(fullScene())),
		"modify without a target":    scene(EditRequest{Operation: OpModify}, new(fullScene())),
		"modify changing nothing":    scene(modify, &SceneDetails{}),
		"modify with fingerprints":   scene(modify, new(fullScene())),
		"modify with merge sources":  scene(EditRequest{Operation: OpModify, TargetID: "1", MergeSourceIDs: []string{"2"}}, &SceneDetails{Title: new("x")}),
		"merge without sources":      scene(EditRequest{Operation: OpMerge, TargetID: "1"}, nil),
		"merge into itself":          scene(EditRequest{Operation: OpMerge, TargetID: "1", MergeSourceIDs: []string{"1"}}, nil),
		"destroy with details":       scene(EditRequest{Operation: OpDestroy, TargetID: "1"}, &SceneDetails{}),
		"no operation":               scene(EditRequest{TargetID: "1"}, nil),
		"clearing a name":            func(c *Client) error { _, err := c.SubmitTagEdit(bg, modify, &TagDetails{Name: new("")}); return err },
		"tag merge without aliases": func(c *Client) error {
			_, err := c.SubmitTagEdit(bg, EditRequest{Operation: OpMerge, TargetID: "1", MergeSourceIDs: []string{"2"}}, nil)
			return err
		},
		"new scene with prints of others": scene(EditRequest{Operation: OpCreate}, new(fullScene())),
		"bot on an update": func(c *Client) error {
			_, err := c.UpdateTagEdit(bg, "1", EditRequest{Operation: OpModify, TargetID: "1", Bot: true}, &TagDetails{Name: new("x")})
			return err
		},
		"update clearing a number": func(c *Client) error {
			d := fullPerformer()
			d.Height = new(0)
			_, err := c.UpdatePerformer(bg, "1", d)
			return err
		},
		"immediate vote":  func(c *Client) error { _, err := c.VoteOnEdit(bg, "1", VoteImmediateAccept); return err },
		"empty amendment": func(c *Client) error { _, err := c.AmendEdit(bg, "1", EditAmendment{Reason: "x"}); return err },
		"md5": func(c *Client) error {
			return c.SubmitFingerprint(bg, "1", FingerprintInput{Hash: Hash{MD5, "a"}, Duration: 1}, "")
		},
		"no duration":              func(c *Client) error { return c.SubmitFingerprint(bg, "1", FingerprintInput{Hash: hash.Hash}, "") },
		"moving within a scene":    func(c *Client) error { return c.MoveFingerprints(bg, "1", "1", []Hash{hash.Hash}) },
		"deleting no fingerprints": func(c *Client) error { return c.DeleteFingerprints(bg, "1", nil) },
		"title without studio": func(c *Client) error {
			_, _, err := c.FindExistingScenes(bg, ExistingSceneQuery{Title: "x"})
			return err
		},
		"looking for nobody": func(c *Client) error { _, _, err := c.FindExistingPerformers(bg, ExistingPerformerQuery{}); return err },
		"too many invites":   func(c *Client) error { _, err := c.CreateInviteCodes(bg, InviteOptions{Codes: 51}); return err },
		"too many tokens":    func(c *Client) error { _, err := c.GrantInviteTokens(bg, "1", 11); return err },
		"negative tokens":    func(c *Client) error { _, err := c.RevokeInviteTokens(bg, "1", -1); return err },
		"site for nothing":   func(c *Client) error { _, err := c.CreateSite(bg, SiteInput{Name: "x"}); return err },
		"empty new scene":    scene(EditRequest{Operation: OpCreate}, &SceneDetails{Title: new("")}),
		"user without roles": func(c *Client) error {
			_, err := c.CreateUser(bg, NewAccount{Name: "x", Email: "x", Password: "x"})
			return err
		},
		"scene with no date": func(c *Client) error {
			_, err := c.CreateScene(bg, SceneDetails{Title: new("x"), ReleaseDate: new("")})
			return err
		},
		"amending no places": func(c *Client) error {
			_, err := c.AmendEdit(bg, "1", EditAmendment{Reason: "x", Added: map[string][]int{"urls": {}}})
			return err
		},
		"draft with prints of others": func(c *Client) error {
			_, err := c.SubmitSceneDraft(bg, SceneDraftInput{Title: "x", Fingerprints: []FingerprintInput{{Hash: hash.Hash, Duration: 1, UserIDs: []string{"u"}}}})
			return err
		},
		"edit target without a type": func(c *Client) error { _, _, err := c.FindEdits(bg, EditFilter{TargetID: "x"}, 1, 0); return err },
		"no tokens":                  func(c *Client) error { _, err := c.GrantInviteTokens(bg, "1", 0); return err },
		"link without a site": func(c *Client) error {
			_, err := c.SubmitStudioEdit(bg, EditRequest{Operation: OpCreate}, &StudioDetails{Name: new("x"), URLs: []URLInput{{URL: "https://site.test"}}})
			return err
		},
		"updating a destroy": func(c *Client) error {
			_, err := c.UpdateTagEdit(bg, "1", EditRequest{Operation: OpDestroy, TargetID: "1"}, nil)
			return err
		},
		"no picture": func(c *Client) error { _, err := c.CreateImage(bg, ImageInput{}); return err },
		"a picture twice": func(c *Client) error {
			_, err := c.CreateImage(bg, ImageInput{File: []byte("x"), URL: "x"})
			return err
		},
		"huge picture": func(c *Client) error {
			_, err := c.CreateImage(bg, ImageInput{File: make([]byte, maxImage+1)})
			return err
		},
		"draft with a nameless tag": func(c *Client) error {
			_, err := c.SubmitSceneDraft(bg, SceneDraftInput{Tags: []DraftRef{{ID: "1"}}})
			return err
		},
		"notification made up": func(c *Client) error { return c.MarkNotificationRead(bg, Notification{}) },
	} {
		s := newStub(t, `{"data":{}}`)
		if err := f(s.Client); !errors.Is(err, ErrInvalidArgument) || len(s.asked) > 0 {
			t.Errorf("%s: err %v, %d requests", name, err, len(s.asked))
		}
	}
}

func TestUpload(t *testing.T) {
	var ops, files, picture string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			return
		}
		ops, files = r.FormValue("operations"), r.FormValue("map")
		f, _, err := r.FormFile("0")
		if err != nil {
			t.Error(err)
			return
		}
		b, _ := io.ReadAll(f)
		picture = string(b)
		_, _ = io.WriteString(w, `{"data":{"submitSceneDraft":{"id":"9"}}}`)
	}))
	defer srv.Close()
	id, err := NewClient(srv.URL).SubmitSceneDraft(bg, SceneDraftInput{Title: "x", Image: []byte("picture")})
	if err != nil || id != "9" || picture != "picture" || files != `{"0":["variables.input.image"]}` {
		t.Fatalf("%q %v; got %q, %s", id, err, picture, files)
	}
	if !strings.Contains(ops, `"variables":{"input":{"fingerprints":[],"image":null,"performers":[],"title":"x"}}`) {
		t.Errorf("operations = %s", ops)
	}
}

func TestSubmitFingerprintsInBatches(t *testing.T) {
	answer := func(n int) string {
		return `{"data":{"submitFingerprints":[` + strings.TrimSuffix(strings.Repeat(`{"hash":"a","scene_id":"1","error":null},`, n), ",") + `]}}`
	}
	subs := slices.Repeat([]FingerprintSubmission{{"1", Hash{OSHash, "a"}, 1}}, 1001)
	s := newStub(t, answer(1000), answer(1))
	if got, err := s.SubmitFingerprints(bg, subs); err != nil || len(got) != 1001 || len(s.asked) != 2 {
		t.Errorf("%d results in %d requests, %v", len(got), len(s.asked), err)
	}
	s = newStub(t, answer(1000), `{"errors":[{"message":"no"}]}`)
	if got, err := s.SubmitFingerprints(bg, subs); err == nil || len(got) != 1000 {
		t.Errorf("a failing second request: %d results, %v", len(got), err)
	}
}

func TestMutationAnsweringFalse(t *testing.T) {
	s := newStub(t, `{"data":{"destroyDraft":false}}`)
	if err := s.DeleteDraft(bg, "1"); err == nil {
		t.Error("false passed for success")
	}
	s = newStub(t, `{"data":{"sceneCreate":null}}`)
	if _, err := s.CreateScene(bg, fullScene()); err == nil {
		t.Error("null passed for a scene")
	}
}

func TestDrafts(t *testing.T) {
	var d Draft
	err := json.Unmarshal([]byte(`{"id":"1","data":{"__typename":"SceneDraft","title":"x",
		"studio":{"__typename":"Studio","id":"s","name":"S"},
		"performers":[{"__typename":"DraftEntity","name":"P","entity_id":null}],
		"tags":[{"__typename":"DraftEntity","name":"T","entity_id":"t"}]}}`), &d)
	if err != nil || d.Data.Performer != nil || d.Data.Scene == nil {
		t.Fatalf("%+v %v", d, err)
	}
	got := []DraftEntity{*d.Data.Scene.Studio, d.Data.Scene.Performers[0], d.Data.Scene.Tags[0]}
	if want := []DraftEntity{{"s", "S", true}, {"", "P", false}, {"t", "T", false}}; !reflect.DeepEqual(got, want) {
		t.Errorf("entities = %+v", got)
	}
}

func TestInviteUses(t *testing.T) {
	for want, o := range map[string]InviteOptions{
		`{"input":{"keys":1,"uses":1}}`:          {},
		`{"input":{"keys":2,"ttl":60,"uses":5}}`: {Codes: 2, Uses: 5, TTL: time.Minute},
		`{"input":{"keys":1}}`:                   {Uses: UnlimitedUses},
	} {
		s := newStub(t, `{"data":{"generateInviteCodes":["1"]}}`)
		if _, err := s.CreateInviteCodes(bg, o); err != nil || s.vars(t) != want {
			t.Errorf("sent %s, want %s (%v)", s.vars(t), want, err)
		}
	}
}

func TestForbiddenOnAWrite(t *testing.T) {
	s := newStub(t, `{"errors":[{"message":"not authorized"}],"data":null}`)
	if err := s.DeleteScene(bg, "1"); !errors.Is(err, ErrForbidden) {
		t.Errorf("err = %v", err)
	}
}

func TestAmendEditDropsRepeats(t *testing.T) {
	s := newStub(t, `{"data":{"amendEdit":{"id":"1"}}}`)
	if _, err := s.AmendEdit(bg, "1", EditAmendment{Reason: "x", Added: map[string][]int{"urls": {2, 1, 2}}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.vars(t), `"indices":[1,2]`) {
		t.Errorf("sent %s", s.vars(t))
	}
}
