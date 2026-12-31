//go:build integration

package stashbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// These write to the rig and take away again what they made, save for edits:
// stash-box deletes only closed ones, and keeps an audit of each.

const rigPassword = "Rig-pass-9271-xyz"

func cleanup(t *testing.T, what string, f func() error) {
	t.Helper()
	t.Cleanup(func() {
		if err := f(); err != nil {
			t.Errorf("cleaning up %s: %v", what, err)
		}
	})
}

// newUser makes an account with these roles and a client for it.
func newUser(t *testing.T, admin *Client, name string, roles ...Role) (*Client, string) {
	t.Helper()
	u, err := admin.CreateUser(bg, NewAccount{Name: name, Email: name + "@rig.test", Password: rigPassword, Roles: append(roles, RoleRead)})
	check(t, err)
	cleanup(t, name, func() error { return admin.DeleteUser(bg, u.ID) })
	key, err := admin.RegenerateAPIKey(bg, u.ID)
	check(t, err)
	return NewClient(os.Getenv("STASHBOX_URL"), WithAPIKey(key)), u.ID
}

func newScene(t *testing.T, c *Client, d SceneDetails) *Scene {
	t.Helper()
	if d.ReleaseDate == nil {
		d.ReleaseDate = new("2021-02-03")
	}
	s, err := c.CreateScene(bg, d)
	check(t, err)
	cleanup(t, "scene", func() error { return c.DeleteScene(bg, s.ID) })
	return s
}

func picture(t *testing.T, shade uint8) []byte {
	t.Helper()
	m := image.NewGray(image.Rect(0, 0, 32, 20))
	m.SetGray(1, 1, color.Gray{shade})
	var b bytes.Buffer
	check(t, png.Encode(&b, m))
	return b.Bytes()
}

func TestLiveSceneWrites(t *testing.T) {
	c := rig(t)
	img, err := c.CreateImage(bg, ImageInput{File: picture(t, 1)})
	check(t, err)
	cleanup(t, "image", func() error { return c.DeleteImage(bg, img.ID) })
	if img.Width != 32 || img.Height != 20 {
		t.Errorf("image = %+v", img)
	}
	if again, err := c.CreateImage(bg, ImageInput{File: picture(t, 1)}); err != nil || again.ID != img.ID {
		t.Errorf("same picture again = %+v %v", again, err)
	}
	full := SceneDetails{Title: new("Write"), Details: new("d"), ReleaseDate: new("2020-05"), ProductionDate: new("2020"), StudioID: new(env("STUDIO")),
		Duration: new(60), Director: new("D"), Code: new("C"), URLs: []URLInput{{"https://site.rig.test/w", env("SITE")}},
		Performers: []AppearanceInput{{env("PERFORMER"), "Riggy"}}, TagIDs: []string{env("TAG")}, ImageIDs: []string{img.ID},
		Fingerprints: []FingerprintInput{{Hash: Hash{OSHash, "00000000000000c1"}, Duration: 61}}}
	s := newScene(t, c, full)
	if s.Title != "Write" || s.ReleaseDate != "2020-05" || s.ProductionDate != "2020" || s.Studio == nil || s.Duration != 60 || len(s.URLs) != 1 ||
		len(s.Performers) != 1 || s.Performers[0].As != "Riggy" || len(s.Tags) != 1 || len(s.Images) != 1 || len(s.Fingerprints) != 1 {
		t.Errorf("created %+v", s)
	}

	s, err = c.UpdateScene(bg, s.ID, SceneDetails{Title: new("Written"), URLs: []URLInput{}, Performers: []AppearanceInput{},
		TagIDs: []string{env("OTHER_TAG")}, ImageIDs: []string{img.ID}, Fingerprints: full.Fingerprints})
	check(t, err)
	if s.Title != "Written" || s.Code != "C" || s.Studio == nil || len(s.URLs) != 0 || len(s.Performers) != 0 || len(s.Tags) != 1 || len(s.Images) != 1 {
		t.Errorf("updated %+v", s)
	}
}

func TestLiveEntityWrites(t *testing.T) {
	c := rig(t)
	d := fullPerformer()
	d.Name, d.Disambiguation, d.Height, d.ImageIDs = new("Write Performer"), new("w"), new(171), []string{}
	d.URLs = []URLInput{{"https://site.rig.test/wp", env("SITE")}}
	d.CareerStartYear, d.CareerEndYear, d.DeathDate = new(2001), new(2002), new("2021")
	d.BirthDate = new("1990")
	p, err := c.CreatePerformer(bg, d)
	check(t, err)
	cleanup(t, "performer", func() error { return c.DeletePerformer(bg, p.ID) })
	if p.Name != "Write Performer" || p.Height != 171 || p.BirthDate != "1990" || p.DeathDate != "2021" || len(p.Tattoos) != 1 || len(p.URLs) != 1 {
		t.Errorf("created %+v", p)
	}
	p, err = c.UpdatePerformer(bg, p.ID, PerformerDetails{Country: new(""), Aliases: []string{"other"}, URLs: []URLInput{},
		Tattoos: []BodyModification{}, Piercings: []BodyModification{}, ImageIDs: []string{}})
	check(t, err)
	if p.Name != "Write Performer" || p.Height != 171 || p.Country != "" || !reflect.DeepEqual(p.Aliases, []string{"other"}) || len(p.Tattoos) != 0 {
		t.Errorf("updated %+v", p)
	}
	for _, want := range []bool{true, false} {
		check(t, c.SetPerformerFavorite(bg, p.ID, want))
		if p, _, err := c.FindPerformer(bg, p.ID); err != nil || p.IsFavorite != want {
			t.Errorf("favorite = %v, want %v (%v)", p.IsFavorite, want, err)
		}
	}

	st, err := c.CreateStudio(bg, StudioDetails{Name: new("Write Studio"), ParentID: new(env("NETWORK")), Aliases: []string{"ws"}})
	check(t, err)
	cleanup(t, "studio", func() error { return c.DeleteStudio(bg, st.ID) })
	st, err = c.UpdateStudio(bg, st.ID, StudioDetails{Name: new("Written Studio"), Aliases: []string{}, URLs: []URLInput{}, ImageIDs: []string{}})
	check(t, err)
	if st.Name != "Written Studio" || st.Parent == nil || len(st.Aliases) != 0 {
		t.Errorf("studio = %+v", st)
	}
	check(t, c.SetStudioFavorite(bg, st.ID, true))
	check(t, c.SetStudioFavorite(bg, st.ID, false))

	cat, err := c.CreateTagCategory(bg, TagCategoryInput{Name: "Write Category", Group: TagGroupAction})
	check(t, err)
	cleanup(t, "tag category", func() error { return c.DeleteTagCategory(bg, cat.ID) })
	cat, err = c.UpdateTagCategory(bg, cat.ID, TagCategoryInput{Name: "Written Category"})
	if err != nil || cat.Name != "Written Category" || cat.Group != TagGroupAction {
		t.Errorf("tag category = %+v %v", cat, err)
	}
	tag, err := c.CreateTag(bg, TagDetails{Name: new("write tag"), Description: new("x"), CategoryID: new(cat.ID)})
	check(t, err)
	cleanup(t, "tag", func() error { return c.DeleteTag(bg, tag.ID) })
	tag, err = c.UpdateTag(bg, tag.ID, TagDetails{Description: new("y"), Aliases: []string{"wt"}})
	if err != nil || tag.Name != "write tag" || tag.Description != "y" || len(tag.Aliases) != 1 {
		t.Errorf("tag = %+v %v", tag, err)
	}
}

func TestLiveSiteWrites(t *testing.T) {
	c := rig(t)
	cat, err := c.CreateSiteCategory(bg, SiteCategoryInput{Name: "Write Sites", Description: "x"})
	check(t, err)
	cleanup(t, "site category", func() error { return c.DeleteSiteCategory(bg, cat.ID) })
	cat, err = c.UpdateSiteCategory(bg, cat.ID, SiteCategoryInput{Name: "Written Sites", SortOrder: new(3)})
	if err != nil || cat.Name != "Written Sites" || cat.SortOrder != 3 || cat.Description != "x" {
		t.Errorf("category = %+v %v", cat, err)
	}
	icons, err := c.FetchFavicons(bg, "http://mailpit:8025/")
	if err != nil || len(icons) == 0 || !strings.HasPrefix(icons[0].Image, "data:") {
		t.Errorf("favicons = %d %v", len(icons), err)
	}
	s, err := c.CreateSite(bg, SiteInput{Name: "Write Site", URL: "https://w.rig.test", ValidTypes: []SiteType{SiteForScenes}, CategoryID: cat.ID,
		Favicon: new("data:image/png;base64,iVBORw0KGgo=")})
	check(t, err)
	cleanup(t, "site", func() error { return c.DeleteSite(bg, s.ID) })
	if s.Category == nil || s.Category.ID != cat.ID {
		t.Errorf("site = %+v", s)
	}
	s, err = c.UpdateSite(bg, s.ID, SiteInput{Name: "Written Site", ValidTypes: []SiteType{SiteForStudios}, Favicon: new("")})
	if err != nil || s.Name != "Written Site" || s.URL != "" || s.Category != nil {
		t.Errorf("site = %+v %v", s, err)
	}
}

func TestLiveFingerprintWrites(t *testing.T) {
	c := rig(t)
	a, b := newScene(t, c, SceneDetails{Title: new("Prints A")}), newScene(t, c, SceneDetails{Title: new("Prints B")})
	os1, ph1, ph2 := Hash{OSHash, "00000000000000d1"}, Hash{PHash, "0f0f0f0f0f0f0f0f"}, Hash{PHash, "0f0f0f0f0f0f0f0c"}
	check(t, c.SubmitFingerprint(bg, a.ID, FingerprintInput{Hash: os1, Duration: 60}, ClaimMatch))
	got, err := c.SubmitFingerprints(bg, []FingerprintSubmission{{a.ID, ph1, 60}, {b.ID, ph2, 61}, {noID, os1, 1}})
	check(t, err)
	if len(got) != 3 || got[0].Error != "" || got[1].Error != "" || got[2].Error == "" {
		t.Errorf("results = %+v", got)
	}
	reports := func(id string) (n, wrong int) {
		s, _, err := c.FindScene(bg, id)
		check(t, err)
		for _, f := range s.Fingerprints {
			n++
			wrong += f.Reports
		}
		return
	}
	if n, _ := reports(a.ID); n != 2 {
		t.Errorf("%d fingerprints", n)
	}
	cl, err := c.FingerprintClusters(bg, a.ID, 4)
	check(t, err)
	if len(cl.Clusters) != 1 || len(cl.Clusters[0].Members) != 2 || len(cl.Clusters[0].Members[0].Scenes) != 1 {
		t.Errorf("clusters = %+v", cl)
	}
	user, _ := newUser(t, c, "rigprints", RoleEdit)
	check(t, user.SubmitFingerprint(bg, a.ID, FingerprintInput{Hash: os1, Duration: 60}, ClaimWrong))
	if _, wrong := reports(a.ID); wrong != 1 {
		t.Errorf("%d reports", wrong)
	}
	check(t, user.SubmitFingerprint(bg, a.ID, FingerprintInput{Hash: os1, Duration: 60}, ClaimWithdraw))
	if _, wrong := reports(a.ID); wrong != 0 {
		t.Errorf("%d reports after withdrawing", wrong)
	}
	check(t, c.MoveFingerprints(bg, a.ID, b.ID, []Hash{os1}))
	check(t, c.DeleteFingerprints(bg, b.ID, []Hash{ph2}))
	na, _ := reports(a.ID)
	if nb, _ := reports(b.ID); na != 1 || nb != 1 {
		t.Errorf("after moving one and deleting another: %d and %d", na, nb)
	}
}

func TestLiveEdits(t *testing.T) {
	admin := rig(t)
	editor, editorID := newUser(t, admin, "rigeditor", RoleEdit)
	voter, _ := newUser(t, admin, "rigvoter", RoleEdit, RoleVote)
	s := newScene(t, admin, SceneDetails{Title: new("Before"), Code: new("X"), StudioID: new(env("STUDIO")), TagIDs: []string{env("TAG")}})
	change := EditRequest{Operation: OpModify, TargetID: s.ID, Comment: "why"}

	e, err := editor.SubmitSceneEdit(bg, change, &SceneDetails{Title: new("After"), Code: new(""), StudioID: new(""), TagIDs: []string{env("OTHER_TAG")}})
	check(t, err)
	if e.Status != EditPending || e.User == nil || e.User.ID != editorID || e.Target == nil || e.Target.Kind != "Scene" || e.Target.Title != "Before" ||
		len(e.Comments) != 1 || e.Expires == nil || !e.Updatable || e.TargetType != TargetScene {
		t.Errorf("edit = %+v", e)
	}
	if d := e.Details.Scene; d.Title != "After" || len(d.AddedTags) != 1 || len(d.RemovedTags) != 1 || e.OldDetails.Scene.Code != "X" {
		t.Errorf("details = %+v, old = %+v", d, e.OldDetails.Scene)
	}
	if _, err := editor.VoteOnEdit(bg, e.ID, VoteAccept); err == nil {
		t.Error("voted without the role on one's own edit")
	}
	e, err = editor.UpdateSceneEdit(bg, e.ID, change, &SceneDetails{Title: new("Later"), Details: new("kept"), Code: new(""), StudioID: new("")})
	check(t, err)
	if e.UpdateCount != 1 || e.Details.Scene.Title != "Later" || len(e.Details.Scene.AddedTags) != 0 {
		t.Errorf("updated edit = %+v %+v", e, e.Details.Scene)
	}
	e, err = voter.CommentOnEdit(bg, e.ID, "a remark")
	check(t, err)
	remark := e.Comments[slices.IndexFunc(e.Comments, func(c EditComment) bool { return c.Comment == "a remark" })]
	c2, err := admin.UpdateEditComment(bg, remark.ID, "a better remark", "typo")
	if err != nil || c2.Comment != "a better remark" || c2.Updated == nil {
		t.Errorf("comment = %+v %v", c2, err)
	}
	if c2, err = admin.HideEditComment(bg, remark.ID, true, ""); err != nil || !c2.Hidden {
		t.Errorf("comment = %+v %v", c2, err)
	}

	found, n, err := admin.FindEdits(bg, EditFilter{UserID: editorID, Status: EditPending, Operation: OpModify, Applied: new(false),
		TargetType: TargetScene, TargetID: s.ID, MyVote: NotVoted, Bot: new(false), NotMine: true}, 1, 5)
	if err != nil || n != 1 || len(found) != 1 || found[0].ID != e.ID {
		t.Errorf("found %d %v", n, err)
	}

	e, err = voter.VoteOnEdit(bg, e.ID, VoteAccept)
	check(t, err)
	if len(e.Votes) != 1 || e.VoteCount != 1 {
		t.Errorf("voted: %+v", e)
	}
	if e.Status == EditPending {
		e, err = admin.ApproveEdit(bg, e.ID)
		check(t, err)
	}
	if !e.Applied || e.Closed == nil {
		t.Errorf("approved: %s, applied %v", e.Status, e.Applied)
	}
	after, _, err := admin.FindScene(bg, s.ID)
	check(t, err)
	if after.Title != "Later" || after.Code != "" || after.Studio != nil || len(after.Tags) != 1 {
		t.Errorf("null in an edit does not clear: %+v", after)
	}

	e, err = admin.AmendEdit(bg, e.ID, EditAmendment{Reason: "tidy", Fields: []string{"title"}})
	check(t, err)
	if d := e.Details.Scene; d.Title != "" || d.Details != "kept" {
		t.Errorf("amended = %+v", d)
	}
	check(t, admin.DeleteEdit(bg, e.ID, "tidy"))
	if _, found, err := admin.FindEdit(bg, e.ID); found || err != nil {
		t.Errorf("deleted edit: %v %v", found, err)
	}
	for _, action := range []AuditAction{AuditEditDeleted, AuditEditAmended, AuditCommentUpdated, AuditCommentHidden} {
		if a, n, err := admin.FindAudits(bg, AuditFilter{Action: action}, 1, 1); err != nil || n == 0 || a[0].Action != action || !json.Valid([]byte(a[0].Data)) {
			t.Errorf("%s: %d %+v %v", action, n, a, err)
		}
	}

	e, err = editor.SubmitSceneEdit(bg, change, &SceneDetails{Title: new("Never")})
	check(t, err)
	if e, err = editor.CancelEdit(bg, e.ID); err != nil || e.Status != EditCanceled {
		t.Errorf("canceled = %+v %v", e, err)
	}
	e, err = editor.SubmitSceneEdit(bg, change, &SceneDetails{Title: new("Never")})
	check(t, err)
	if e, err = admin.CancelEdit(bg, e.ID); err != nil || e.Status != EditImmediateRejected {
		t.Errorf("rejected = %+v %v", e, err)
	}
	n = 0
	for _, err := range admin.AllEdits(bg, EditFilter{UserID: editorID}) {
		check(t, err)
		n++
	}
	if n != 2 {
		t.Errorf("walked %d edits", n)
	}
}

func TestLiveEditKinds(t *testing.T) {
	c := rig(t)
	apply := func(e *Edit, err error) string {
		t.Helper()
		check(t, err)
		e, err = c.ApproveEdit(bg, e.ID)
		check(t, err)
		if !e.Applied || e.Target == nil {
			t.Fatalf("not applied: %+v", e)
		}
		return e.Target.ID
	}
	create := EditRequest{Operation: OpCreate}
	d := fullPerformer()
	d.Name, d.URLs, d.ImageIDs, d.CareerStartYear, d.CareerEndYear = new("Edit Performer"), nil, nil, new(2001), new(2002)
	d.BirthDate, d.DeathDate = new("1990"), new("2021")
	p := apply(c.SubmitPerformerEdit(bg, create, &d, nil))
	cleanup(t, "performer", func() error { return c.DeletePerformer(bg, p) })
	d.Name = new("Edit Double")
	other := apply(c.SubmitPerformerEdit(bg, create, &d, nil))
	cleanup(t, "performer", func() error { return c.DeletePerformer(bg, other) })
	e, err := c.SubmitPerformerEdit(bg, EditRequest{Operation: OpMerge, TargetID: p, MergeSourceIDs: []string{other}}, nil, &AliasOptions{SetMergeAliases: new(false)})
	check(t, err)
	if len(e.MergeSources) != 1 || e.MergeSources[0].Name != "Edit Double" || e.Options == nil || *e.Options.SetMergeAliases || !e.Destructive {
		t.Errorf("merge = %+v", e)
	}
	apply(e, nil)
	if got, _, err := c.FindPerformer(bg, other); err != nil || !got.Deleted || got.MergedIntoID != p {
		t.Errorf("merged = %+v %v", got, err)
	}

	e, err = c.SubmitPerformerEdit(bg, EditRequest{Operation: OpMerge, TargetID: p, MergeSourceIDs: []string{env("UNKNOWN_PERFORMER")}}, nil, nil)
	check(t, err)
	if e.Options == nil || e.Options.SetMergeAliases == nil || !*e.Options.SetMergeAliases {
		t.Errorf("default options = %+v", e.Options)
	}
	_, err = c.CancelEdit(bg, e.ID)
	check(t, err)

	inked := newInked(t, c)
	if _, err := c.SubmitPerformerEdit(bg, EditRequest{Operation: OpModify, TargetID: inked.ID}, &PerformerDetails{Tattoos: inked.Tattoos}, nil); err == nil {
		t.Error("sending a tattoo back unchanged counts as a change")
	}

	st := apply(c.SubmitStudioEdit(bg, create, &StudioDetails{Name: new("Edit Studio"), ParentID: new(env("NETWORK")), Aliases: []string{"es"}}))
	cleanup(t, "studio", func() error { return c.DeleteStudio(bg, st) })
	e, err = c.SubmitStudioEdit(bg, EditRequest{Operation: OpModify, TargetID: st}, &StudioDetails{Name: new("Edited"), ParentID: new("")})
	check(t, err)
	if e.OldDetails.Studio == nil || e.OldDetails.Studio.Parent == nil {
		t.Errorf("old = %+v", e.OldDetails.Studio)
	}
	apply(c.UpdateStudioEdit(bg, e.ID, EditRequest{Operation: OpModify, TargetID: st}, &StudioDetails{ParentID: new("")}))
	if got, _, err := c.FindStudio(bg, st); err != nil || got.Name != "Edit Studio" || got.Parent != nil {
		t.Errorf("studio = %+v %v", got, err)
	}

	tag := apply(c.SubmitTagEdit(bg, create, &TagDetails{Name: new("edit tag"), CategoryID: new(env("TAG_CATEGORY"))}))
	cleanup(t, "tag", func() error { return c.DeleteTag(bg, tag) })
	apply(c.SubmitTagEdit(bg, EditRequest{Operation: OpDestroy, TargetID: tag}, nil))
	if got, _, err := c.FindTag(bg, tag); err != nil || !got.Deleted {
		t.Errorf("tag = %+v %v", got, err)
	}
}

func TestLiveDrafts(t *testing.T) {
	c := rig(t)
	in := SceneDraftInput{ID: env("SCENE"), Title: "Drafted", URLs: []string{"https://site.rig.test/d"}, ReleaseDate: "2020", ProductionDate: "2019",
		Studio: &DraftRef{Name: "Nobody's Studio"}, Performers: []DraftRef{{ID: env("PERFORMER"), Name: "old name"}, {Name: "Somebody"}},
		Tags: []DraftRef{{Name: "rig alias"}, {Name: "unheard of"}}, Image: picture(t, 2),
		Fingerprints: []FingerprintInput{{Hash: Hash{OSHash, "00000000000000e1"}, Duration: 5}}}
	id, err := c.SubmitSceneDraft(bg, in)
	check(t, err)
	d, found, err := c.FindDraft(bg, id)
	if err != nil || !found || d.Data.Scene == nil || d.Expires.IsZero() {
		t.Fatalf("draft = %+v %v %v", d, found, err)
	}
	s := d.Data.Scene
	if s.Title != "Drafted" || s.Studio == nil || s.Studio.Known || s.Studio.Name != "Nobody's Studio" || s.Image == nil || s.Image.Width != 32 ||
		len(s.Fingerprints) != 1 || len(s.URLs) != 1 || s.ProductionDate != "2019" {
		t.Errorf("draft = %+v", s)
	}
	if want := []DraftEntity{{env("PERFORMER"), "Rig Performer", true}, {"", "Somebody", false}}; !reflect.DeepEqual(s.Performers, want) {
		t.Errorf("performers = %+v", s.Performers)
	}
	if want := []DraftEntity{{env("TAG"), "rig tag", true}, {"", "unheard of", false}}; !reflect.DeepEqual(s.Tags, want) {
		t.Errorf("tags = %+v", s.Tags)
	}
	pid, err := c.SubmitPerformerDraft(bg, PerformerDraftInput{Name: "Drafted", Measurements: "34C-26-36", CareerStartYear: 2001, URLs: []string{"https://site.rig.test/p"}})
	check(t, err)
	all, err := c.FindDrafts(bg)
	if err != nil || len(all) != 2 {
		t.Errorf("%d drafts, %v", len(all), err)
	}
	if p, _, err := c.FindDraft(bg, pid); err != nil || p.Data.Performer == nil || p.Data.Performer.Measurements != "34C-26-36" {
		t.Errorf("draft = %+v %v", p, err)
	}
	other, _ := newUser(t, c, "rigdrafts", RoleEdit)
	if _, found, err := other.FindDraft(bg, id); found || err != nil {
		t.Errorf("another user's draft: %v %v", found, err)
	}
	check(t, c.DeleteDraft(bg, id))
	check(t, c.DeleteDraft(bg, pid))
	if _, found, err := c.FindDraft(bg, id); found || err != nil {
		t.Errorf("deleted draft: %v %v", found, err)
	}

	// The trap documented at SceneDraftInput.Studio.
	in.Studio, in.Image = &DraftRef{Name: "Lost", ID: noID}, nil
	id, err = c.SubmitSceneDraft(bg, in)
	check(t, err)
	if _, _, err := c.FindDraft(bg, id); err == nil {
		t.Error("a draft with an unknown studio id can be read now")
	}
	if _, err := c.FindDrafts(bg); err == nil {
		t.Error("drafts can be listed despite an unknown studio id now")
	}
	check(t, c.DeleteDraft(bg, id))
}

func TestLiveExisting(t *testing.T) {
	c := rig(t)
	scenes, edits, err := c.FindExistingScenes(bg, ExistingSceneQuery{Title: "Rig Scene", StudioID: env("STUDIO")})
	if err != nil || len(scenes) != 1 || len(edits) != 0 {
		t.Errorf("by title: %d %d %v", len(scenes), len(edits), err)
	}
	scenes, _, err = c.FindExistingScenes(bg, ExistingSceneQuery{Fingerprints: []Hash{{OSHash, "00000000000000b2"}}})
	if err != nil || len(scenes) != 1 || scenes[0].ID != env("LOOSE_SCENE") {
		t.Errorf("by fingerprint: %+v %v", scenes, err)
	}
	e, err := c.SubmitPerformerEdit(bg, EditRequest{Operation: OpCreate}, &PerformerDetails{Name: new("Rig Unknown")}, nil)
	check(t, err)
	performers, edits, err := c.FindExistingPerformers(bg, ExistingPerformerQuery{Name: "Rig Unknown"})
	if err != nil || len(performers) != 1 || len(edits) != 1 || edits[0].ID != e.ID {
		t.Errorf("by name: %d %d %v", len(performers), len(edits), err)
	}
	_, err = c.CancelEdit(bg, e.ID)
	check(t, err)
	performers, _, err = c.FindExistingPerformers(bg, ExistingPerformerQuery{URLs: []string{"https://site.rig.test/performer"}})
	if err != nil || len(performers) != 1 {
		t.Errorf("by link: %d %v", len(performers), err)
	}
}

func TestLiveImageFromURL(t *testing.T) {
	c := rig(t)
	img, err := c.CreateImage(bg, ImageInput{URL: "https://site.rig.test/picture.jpg"})
	check(t, err)
	if img.ID == "" || img.Width != 0 {
		t.Errorf("image = %+v", img)
	}
	check(t, c.DeleteImage(bg, img.ID))
}

// mail returns the key in the newest mail to this address, once it is there.
func mail(t *testing.T, to string) string {
	t.Helper()
	get := func(path string, v any) {
		resp, err := http.Get(env("MAIL") + path)
		check(t, err)
		defer func() { _ = resp.Body.Close() }()
		check(t, json.NewDecoder(resp.Body).Decode(v))
	}
	for range 50 {
		var found struct{ Messages []struct{ ID string } }
		get("/api/v1/search?query="+url.QueryEscape("to:"+to+" is:unread"), &found)
		if len(found.Messages) > 0 {
			var m struct{ Text string }
			get("/api/v1/message/"+found.Messages[0].ID, &m) // this marks it read
			key := regexp.MustCompile(`[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}`).FindString(m.Text)
			if key == "" {
				t.Fatalf("no key in %q", m.Text)
			}
			return key
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("no mail to %s", to)
	return ""
}

func TestLiveUsers(t *testing.T) {
	admin := rig(t)
	anon := NewClient(os.Getenv("STASHBOX_URL"))
	user, id := newUser(t, admin, "riguser", RoleVote)
	stamp := fmt.Sprint(time.Now().UnixNano())

	a, found, err := user.FindAccount(bg, id)
	if err != nil || !found || a.Name != "riguser" || a.Email != "riguser@rig.test" || !slices.Contains(a.Roles, RoleVote) {
		t.Errorf("account = %+v %v", a, err)
	}
	if u, found, err := user.FindUserByName(bg, "RIGADMIN"); err != nil || !found || u.Name != "rigadmin" {
		t.Errorf("by name = %+v %v %v", u, found, err)
	}
	if _, found, err := user.FindUser(bg, noID); found || err != nil {
		t.Errorf("nobody: %v %v", found, err)
	}
	me, err := admin.Me(bg)
	check(t, err)
	if _, _, err = user.FindAccount(bg, me.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("someone else's account: %v", err)
	}
	if _, n, err := admin.FindAccounts(bg, AccountFilter{NameOrEmail: "riguser@rig"}, 1, 5); err != nil || n != 1 {
		t.Errorf("by email: %d %v", n, err)
	}
	n := 0
	for _, err := range admin.AllAccounts(bg, AccountFilter{}) {
		check(t, err)
		n++
	}
	if n < 3 {
		t.Errorf("%d accounts", n)
	}
	a, err = admin.UpdateUser(bg, id, AccountUpdate{Name: new("riguser2"), Roles: []Role{RoleRead, RoleEdit}})
	if err != nil || a.Name != "riguser2" || a.Email != "riguser@rig.test" || slices.Contains(a.Roles, RoleVote) {
		t.Errorf("updated = %+v %v", a, err)
	}

	check(t, user.ChangePassword(bg, rigPassword, rigPassword+"1"))
	if err := user.ChangePassword(bg, rigPassword, rigPassword+"2"); err == nil {
		t.Error("the old password still worked")
	}
	check(t, anon.RequestPasswordReset(bg, "riguser@rig.test"))
	check(t, anon.ResetPassword(bg, mail(t, "riguser@rig.test"), rigPassword+"3"))
	check(t, user.ChangePassword(bg, rigPassword+"3", rigPassword))
	check(t, anon.RequestPasswordReset(bg, "nobody@rig.test"))

	stage, err := user.RequestEmailChange(bg)
	if err != nil || stage != EmailConfirmOld {
		t.Errorf("stage %q %v", stage, err)
	}
	moved := "moved" + stamp + "@rig.test"
	stage, err = user.ValidateEmailChange(bg, mail(t, "riguser@rig.test"), moved)
	if err != nil || stage != EmailConfirmNew {
		t.Errorf("stage %q %v", stage, err)
	}
	stage, err = user.ConfirmEmailChange(bg, mail(t, moved))
	if err != nil || stage != EmailChanged {
		t.Errorf("stage %q %v", stage, err)
	}
	if _, err = user.ConfirmEmailChange(bg, noID); err == nil {
		t.Error("a wrong token passed")
	}

	key, err := user.RegenerateAPIKey(bg, "")
	check(t, err)
	if _, err := user.Me(bg); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("the old key: %v", err)
	}
	if _, err := NewClient(os.Getenv("STASHBOX_URL"), WithAPIKey(key)).Me(bg); err != nil {
		t.Errorf("the new key: %v", err)
	}
}

func TestLiveInvitesAndSignup(t *testing.T) {
	admin := rig(t)
	anon := NewClient(os.Getenv("STASHBOX_URL"))
	user, id := newUser(t, admin, "riginviter")
	if n, err := admin.GrantInviteTokens(bg, id, 3); err != nil || n != 3 {
		t.Errorf("granted: %d %v", n, err)
	}
	if n, err := admin.RevokeInviteTokens(bg, id, 1); err != nil || n != 2 {
		t.Errorf("revoked: %d %v", n, err)
	}
	codes, err := user.CreateInviteCodes(bg, InviteOptions{Codes: 2, TTL: time.Hour})
	if err != nil || len(codes) != 2 {
		t.Fatalf("codes = %v %v", codes, err)
	}
	a, _, err := user.FindAccount(bg, id)
	check(t, err)
	if a.InviteTokens != 0 || len(a.InviteCodes) != 2 || a.InviteCodes[0].Uses == nil || *a.InviteCodes[0].Uses != 1 || a.InviteCodes[0].Expires == nil {
		t.Errorf("account = %+v", a)
	}
	check(t, user.RevokeInviteCode(bg, codes[0]))
	if a, _, err = user.FindAccount(bg, id); err != nil || a.InviteTokens != 1 || len(a.InviteCodes) != 1 {
		t.Errorf("after revoking = %+v %v", a, err)
	}
	forever, err := admin.CreateInviteCodes(bg, InviteOptions{Uses: UnlimitedUses})
	check(t, err)
	me, err := admin.Me(bg)
	check(t, err)
	a, _, err = admin.FindAccount(bg, me.ID)
	check(t, err)
	if len(a.InviteCodes) != 1 || a.InviteCodes[0].Uses != nil || a.InviteCodes[0].Expires != nil {
		t.Errorf("unlimited code = %+v", a.InviteCodes)
	}
	check(t, admin.RevokeInviteCode(bg, forever[0]))

	key, err := anon.Register(bg, "rignewcomer@rig.test", codes[1])
	if err != nil || key == "" {
		t.Fatalf("activation key %q %v", key, err)
	}
	u, err := anon.Activate(bg, key, "rignewcomer", rigPassword)
	check(t, err)
	if u.Name != "rignewcomer" {
		t.Errorf("user = %+v", u)
	}
	check(t, admin.DeleteUser(bg, u.ID))
}

func TestLiveNotifications(t *testing.T) {
	admin := rig(t)
	user, id := newUser(t, admin, "rignotified", RoleEdit, RoleVote)
	s := newScene(t, admin, SceneDetails{Title: new("Notify")})
	check(t, user.SetNotificationSubscriptions(bg, NotifyCommentOwnEdit, NotifyFailedOwnEdit, NotifyFingerprintMoved))
	a, _, err := user.FindAccount(bg, id)
	if err != nil || len(a.Subscriptions) != 3 {
		t.Errorf("subscriptions = %v %v", a.Subscriptions, err)
	}
	e, err := user.SubmitSceneEdit(bg, EditRequest{Operation: OpModify, TargetID: s.ID}, &SceneDetails{Title: new("Notified")})
	check(t, err)
	_, err = admin.CommentOnEdit(bg, e.ID, "look here")
	check(t, err)
	var list []Notification
	for range 50 {
		var n int
		if list, n, err = user.FindNotifications(bg, NotificationFilter{UnreadOnly: true}, 1, 10); err != nil || n > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	check(t, err)
	if len(list) != 1 || list[0].Type() != NotifyCommentOwnEdit || list[0].Data.Comment.Comment != "look here" || list[0].Data.Comment.Edit.ID != e.ID || list[0].Read {
		t.Fatalf("notifications = %+v", list)
	}
	if n, err := user.UnreadNotifications(bg); err != nil || n.Total != 1 {
		t.Errorf("unread = %+v %v", n, err)
	}
	check(t, user.MarkNotificationRead(bg, list[0]))
	if n, err := user.UnreadNotifications(bg); err != nil || n.Total != 0 {
		t.Errorf("unread = %+v %v", n, err)
	}
	if list, n, err := user.FindNotifications(bg, NotificationFilter{Type: NotifyCommentOwnEdit}, 1, 10); err != nil || n != 1 || !list[0].Read {
		t.Errorf("read ones = %+v %v", list, err)
	}

	moved := Hash{PHash, "00ff00ff00ff00f1"} // the server tells of phashes only
	check(t, user.SubmitFingerprint(bg, s.ID, FingerprintInput{Hash: moved, Duration: 9}, ClaimMatch))
	to := newScene(t, admin, SceneDetails{Title: new("Notify To")})
	check(t, admin.MoveFingerprints(bg, s.ID, to.ID, []Hash{moved}))
	for range 30 {
		if list, _, err = user.FindNotifications(bg, NotificationFilter{Type: NotifyFingerprintMoved, UnreadOnly: true}, 1, 10); err != nil || len(list) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	check(t, err)
	if len(list) != 1 || list[0].Data.FromScene.ID != s.ID || list[0].Data.ToScene.ID != to.ID || list[0].Data.Hash != moved.Value {
		t.Errorf("moved = %+v", list)
	} else {
		check(t, user.MarkNotificationRead(bg, list[0]))
	}
	var all []NotificationType
	for n, err := range user.AllNotifications(bg, NotificationFilter{}) {
		check(t, err)
		all = append(all, n.Type())
	}
	if len(all) != 2 || all[0] != NotifyFingerprintMoved || all[1] != NotifyCommentOwnEdit {
		t.Errorf("all notifications, newest first = %v", all)
	}
	check(t, user.MarkAllNotificationsRead(bg))
	if n, err := user.UnreadNotifications(bg); err != nil || n.Total != 0 {
		t.Errorf("unread = %+v %v", n, err)
	}
	_, err = user.CancelEdit(bg, e.ID)
	check(t, err)
}

// What the docs say the server does with calls the library refuses or warns
// about. A failure here means the server changed and the library can relax.
func TestLiveWriteTraps(t *testing.T) {
	c := rig(t)
	raw := func(q string, vars map[string]any) string {
		t.Helper()
		r, err := c.Execute(bg, q, vars)
		check(t, err)
		return string(r)
	}
	s := newScene(t, c, SceneDetails{Title: new("Trap"), TagIDs: []string{env("TAG")}, URLs: []URLInput{{"https://site.rig.test/t", env("SITE")}}})

	raw(`mutation($i: SceneUpdateInput!) { sceneUpdate(input: $i) { id } }`, map[string]any{"i": map[string]any{"id": s.ID, "title": "Trapped", "code": nil}})
	if got, _, err := c.FindScene(bg, s.ID); err != nil || len(got.Tags) != 0 || len(got.URLs) != 0 {
		t.Errorf("a direct update keeps the lists it is not given: %+v %v", got, err)
	}

	hash := Hash{OSHash, "00000000000000c9"}
	check(t, c.SubmitFingerprint(bg, noID, FingerprintInput{Hash: hash, Duration: 5}, ClaimMatch))
	raw(`mutation($i: FingerprintSubmission!) { submitFingerprint(input: $i) }`, map[string]any{"i": map[string]any{"scene_id": s.ID,
		"fingerprint": map[string]any{"algorithm": "OSHASH", "hash": hash.Value, "duration": 0}}})
	if got, _, err := c.FindScene(bg, s.ID); err != nil || len(got.Fingerprints) != 0 {
		t.Errorf("a fingerprint without a duration is stored: %+v %v", got, err)
	}

	editor, _ := newUser(t, c, "rigtrapped", RoleEdit)
	e, err := editor.SubmitSceneEdit(bg, EditRequest{Operation: OpModify, TargetID: s.ID}, &SceneDetails{Title: new("Trap edit")})
	check(t, err)
	raw(`mutation($i: EditVoteInput!) { editVote(input: $i) { id } }`, map[string]any{"i": map[string]any{"id": e.ID, "vote": VoteImmediateAccept}})
	e, _, err = c.FindEdit(bg, e.ID)
	check(t, err)
	if e.Status != EditPending || e.Applied {
		t.Errorf("an immediate vote acts: %s", e.Status)
	}
	_, err = editor.CancelEdit(bg, e.ID)
	check(t, err)

	if got := raw(`mutation { generateInviteCodes(input: {keys: 51}) }`, nil); strings.Count(got, `"`) != 2+2*50 {
		t.Errorf("51 invite codes asked, got %s", got)
	}
	me, err := c.Me(bg)
	check(t, err)
	a, _, err := c.FindAccount(bg, me.ID)
	check(t, err)
	if len(a.InviteCodes) != 50 || a.InviteCodes[0].Uses != nil {
		t.Errorf("%d codes, uses %v", len(a.InviteCodes), a.InviteCodes[0].Uses)
	}
	for _, code := range a.InviteCodes {
		check(t, c.RevokeInviteCode(bg, code.ID))
	}
}

func newInked(t *testing.T, c *Client) *Performer {
	t.Helper()
	p, err := c.CreatePerformer(bg, PerformerDetails{Name: new("Inked"), Tattoos: []BodyModification{{Location: "arm"}}})
	check(t, err)
	cleanup(t, "performer", func() error { return c.DeletePerformer(bg, p.ID) })
	return p
}
