package stashbox

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Each call sends exactly this. What TestLookups and the filter tests cover is
// not repeated.
func TestSent(t *testing.T) {
	hash := Hash{OSHash, "a"}
	modify := EditRequest{Operation: OpModify, TargetID: "t"}
	for _, c := range []struct {
		want string
		call func(*Client) error
	}{
		{`findEdit(id: $v) {"v":"x"}`, func(c *Client) error { _, _, err := c.FindEdit(bg, "x"); return err }},
		{`findUser(id: $v) {"v":"x"}`, func(c *Client) error { _, _, err := c.FindUser(bg, "x"); return err }},
		{`findUser(username: $v) {"v":"x"}`, func(c *Client) error { _, _, err := c.FindUserByName(bg, "x"); return err }},
		{`findUser(id: $v) {"v":"x"}`, func(c *Client) error { _, _, err := c.FindAccount(bg, "x"); return err }},
		{`findDraft(id: $v) {"v":"x"}`, func(c *Client) error { _, _, err := c.FindDraft(bg, "x"); return err }},
		{`queryUsers(input: $input) {"input":{"name":"x","page":2,"per_page":5}}`, func(c *Client) error {
			_, _, err := c.FindAccounts(bg, AccountFilter{NameOrEmail: "x"}, 2, 5)
			return err
		}},
		{`queryNotifications(input: $input) {"input":{"page":1,"per_page":5,"type":"UPDATED_EDIT","unread_only":true}}`, func(c *Client) error {
			_, _, err := c.FindNotifications(bg, NotificationFilter{Type: NotifyUpdatedEdit, UnreadOnly: true}, 1, 5)
			return err
		}},
		{`queryNotifications(input: $input) {"input":{"page":1,"unread_only":false}}`, func(c *Client) error { _, _, err := c.FindNotifications(bg, NotificationFilter{}, 1, 0); return err }},
		{`queryEdits(input: $input) {"input":{"direction":"DESC","include_user_submitted":false,"page":1,"sort":"CREATED_AT","target_id":"t","target_type":"TAG"}}`, func(c *Client) error {
			_, _, err := c.FindEdits(bg, EditFilter{TargetType: TargetTag, TargetID: "t", NotMine: true}, 1, 0)
			return err
		}},
		{`queryPerformers(input: $input) {"input":{"birthdate":{"modifier":"EQUALS","value":"2001-01-01"},"deathdate":{"modifier":"EQUALS","value":"2002-02-02"},"direction":"DESC","name":"n","names":"d","page":1,"sort":"CREATED_AT"}}`, func(c *Client) error {
			_, _, err := c.FindPerformers(bg, PerformerFilter{Name: "n", NameOrDisambiguation: "d", BirthDate: &DateFilter{Equals, "2001-01-01"}, DeathDate: &DateFilter{Equals, "2002-02-02"}}, 1, 0)
			return err
		}},
		{`fingerprintClusters(input: $input) {"input":{"distance":4,"scene_id":"s"}}`, func(c *Client) error { _, err := c.FingerprintClusters(bg, "s", 4); return err }},
		{`fetchSiteFavicons(url: $url) {"url":"https://site.test"}`, func(c *Client) error { _, err := c.FetchFavicons(bg, "https://site.test"); return err }},
		{`performerDestroy(input: $input) {"input":{"id":"x"}}`, func(c *Client) error { return c.DeletePerformer(bg, "x") }},
		{`studioDestroy(input: $input) {"input":{"id":"x"}}`, func(c *Client) error { return c.DeleteStudio(bg, "x") }},
		{`tagDestroy(input: $input) {"input":{"id":"x"}}`, func(c *Client) error { return c.DeleteTag(bg, "x") }},
		{`sceneDestroy(input: $input) {"input":{"id":"x"}}`, func(c *Client) error { return c.DeleteScene(bg, "x") }},
		{`userDestroy(input: $input) {"input":{"id":"x"}}`, func(c *Client) error { return c.DeleteUser(bg, "x") }},
		{`siteDestroy(input: $input) {"input":{"id":"x"}}`, func(c *Client) error { return c.DeleteSite(bg, "x") }},
		{`siteCategoryDestroy(input: $input) {"input":{"id":3}}`, func(c *Client) error { return c.DeleteSiteCategory(bg, 3) }},
		{`tagCategoryDestroy(input: $input) {"input":{"id":"x"}}`, func(c *Client) error { return c.DeleteTagCategory(bg, "x") }},
		{`imageDestroy(input: $input) {"input":{"id":"x"}}`, func(c *Client) error { return c.DeleteImage(bg, "x") }},
		{`destroyDraft(id: $id) {"id":"x"}`, func(c *Client) error { return c.DeleteDraft(bg, "x") }},
		{`deleteEdit(input: $input) {"input":{"id":"x","reason":"why"}}`, func(c *Client) error { return c.DeleteEdit(bg, "x", "why") }},
		{`editVote(input: $input) {"input":{"id":"x","vote":"ACCEPT"}}`, func(c *Client) error { _, err := c.VoteOnEdit(bg, "x", VoteAccept); return err }},
		{`editComment(input: $input) {"input":{"comment":"hello","id":"x"}}`, func(c *Client) error { _, err := c.CommentOnEdit(bg, "x", "hello"); return err }},
		{`approveEdit(input: $input) {"input":{"id":"x"}}`, func(c *Client) error { _, err := c.ApproveEdit(bg, "x"); return err }},
		{`cancelEdit(input: $input) {"input":{"id":"x"}}`, func(c *Client) error { _, err := c.CancelEdit(bg, "x"); return err }},
		{`hideEditComment(input: $input) {"input":{"hidden":true,"id":"x","reason":"why"}}`, func(c *Client) error { _, err := c.HideEditComment(bg, "x", true, "why"); return err }},
		{`sceneEditUpdate(id: $id, input: $input) {"id":"e","input":{"details":{"duration":null,"title":"x"},"edit":{"id":"t","operation":"MODIFY"}}}`, func(c *Client) error {
			_, err := c.UpdateSceneEdit(bg, "e", modify, &SceneDetails{Title: new("x"), Duration: new(0)})
			return err
		}},
		{`performerEditUpdate(id: $id, input: $input) {"id":"e","input":{"details":{"name":"x"},"edit":{"id":"t","operation":"MODIFY"}}}`, func(c *Client) error {
			_, err := c.UpdatePerformerEdit(bg, "e", modify, &PerformerDetails{Name: new("x")}, nil)
			return err
		}},
		{`studioEditUpdate(id: $id, input: $input) {"id":"e","input":{"details":{"name":"x"},"edit":{"id":"t","operation":"MODIFY"}}}`, func(c *Client) error {
			_, err := c.UpdateStudioEdit(bg, "e", modify, &StudioDetails{Name: new("x")})
			return err
		}},
		{`tagEditUpdate(id: $id, input: $input) {"id":"e","input":{"details":{"name":"x"},"edit":{"id":"t","operation":"MODIFY"}}}`, func(c *Client) error {
			_, err := c.UpdateTagEdit(bg, "e", modify, &TagDetails{Name: new("x")})
			return err
		}},
		{`performerEdit(input: $input) {"input":{"details":{},"edit":{"id":"t","merge_source_ids":["s"],"operation":"MERGE"},"options":{}}}`, func(c *Client) error {
			_, err := c.SubmitPerformerEdit(bg, EditRequest{Operation: OpMerge, TargetID: "t", MergeSourceIDs: []string{"s"}}, nil, nil)
			return err
		}},
		{`sceneEdit(input: $input) {"input":{"details":{"title":"x"},"edit":{"operation":"CREATE"}}}`, func(c *Client) error {
			_, err := c.SubmitSceneEdit(bg, EditRequest{Operation: OpCreate}, &SceneDetails{Title: new("x"), Duration: new(0)})
			return err
		}},
		{`submitFingerprint(input: $input) {"input":{"fingerprint":{"algorithm":"OSHASH","duration":5,"hash":"a"},"scene_id":"s"}}`, func(c *Client) error {
			return c.SubmitFingerprint(bg, "s", FingerprintInput{Hash: hash, Duration: 5}, ClaimMatch)
		}},
		{`submitFingerprint(input: $input) {"input":{"fingerprint":{"algorithm":"OSHASH","duration":1,"hash":"a"},"scene_id":"s","vote":"REMOVE"}}`, func(c *Client) error {
			return c.SubmitFingerprint(bg, "s", FingerprintInput{Hash: hash}, ClaimWithdraw)
		}},
		{`sceneMoveFingerprintSubmissions(input: $input) {"input":{"fingerprints":[{"algorithm":"OSHASH","hash":"a"}],"source_scene_id":"from","target_scene_id":"to"}}`, func(c *Client) error { return c.MoveFingerprints(bg, "from", "to", []Hash{hash}) }},
		{`favoritePerformer(id: $id, favorite: $favorite) {"favorite":true,"id":"x"}`, func(c *Client) error { return c.SetPerformerFavorite(bg, "x", true) }},
		{`favoritePerformer(id: $id, favorite: $favorite) {"favorite":false,"id":"x"}`, func(c *Client) error { return c.SetPerformerFavorite(bg, "x", false) }},
		{`favoriteStudio(id: $id, favorite: $favorite) {"favorite":true,"id":"x"}`, func(c *Client) error { return c.SetStudioFavorite(bg, "x", true) }},
		{`markNotificationsRead(notification: $notification)`, func(c *Client) error { return c.MarkAllNotificationsRead(bg) }},
		{`markNotificationsRead(notification: $notification) {"notification":{"id":"e","type":"UPDATED_EDIT"}}`, func(c *Client) error {
			return c.MarkNotificationRead(bg, Notification{Data: NotificationData{Kind: "UpdatedEdit", Edit: &EditRef{ID: "e"}}})
		}},
		{`updateNotificationSubscriptions(subscriptions: $subscriptions) {"subscriptions":[]}`, func(c *Client) error { return c.SetNotificationSubscriptions(bg) }},
		{`updateNotificationSubscriptions(subscriptions: $subscriptions) {"subscriptions":["UPDATED_EDIT"]}`, func(c *Client) error { return c.SetNotificationSubscriptions(bg, NotifyUpdatedEdit) }},
		{`getUnreadNotificationCount`, func(c *Client) error { _, err := c.UnreadNotifications(bg); return err }},
		{`generateInviteCodes(input: $input) {"input":{"keys":2,"ttl":3600,"uses":3}}`, func(c *Client) error { _, err := c.CreateInviteCodes(bg, InviteOptions{2, 3, time.Hour}); return err }},
		{`rescindInviteCode(code: $code) {"code":"code"}`, func(c *Client) error { return c.RevokeInviteCode(bg, "code") }},
		{`grantInvite(input: $input) {"input":{"amount":2,"user_id":"u"}}`, func(c *Client) error { _, err := c.GrantInviteTokens(bg, "u", 2); return err }},
		{`revokeInvite(input: $input) {"input":{"amount":2,"user_id":"u"}}`, func(c *Client) error { _, err := c.RevokeInviteTokens(bg, "u", 2); return err }},
		{`regenerateAPIKey(userID: $id) {"id":"u"}`, func(c *Client) error { _, err := c.RegenerateAPIKey(bg, "u"); return err }},
		{`newUser(input: $input) {"input":{"email":"a@rig.test","invite_key":"code"}}`, func(c *Client) error { _, err := c.Register(bg, "a@rig.test", "code"); return err }},
		{`activateNewUser(input: $input) {"input":{"activation_key":"key","name":"name","password":"password"}}`, func(c *Client) error { _, err := c.Activate(bg, "key", "name", "password"); return err }},
		{`resetPassword(input: $input) {"input":{"email":"a@rig.test"}}`, func(c *Client) error { return c.RequestPasswordReset(bg, "a@rig.test") }},
		{`changePassword(input: $input) {"input":{"new_password":"password","reset_key":"key"}}`, func(c *Client) error { return c.ResetPassword(bg, "key", "password") }},
		{`changePassword(input: $input) {"input":{"existing_password":"old","new_password":"new"}}`, func(c *Client) error { return c.ChangePassword(bg, "old", "new") }},
		{`requestChangeEmail`, func(c *Client) error { _, err := c.RequestEmailChange(bg); return err }},
		{`validateChangeEmail(token: $token, email: $email) {"email":"b@rig.test","token":"token"}`, func(c *Client) error { _, err := c.ValidateEmailChange(bg, "token", "b@rig.test"); return err }},
		{`confirmChangeEmail(token: $token) {"token":"token"}`, func(c *Client) error { _, err := c.ConfirmEmailChange(bg, "token"); return err }},
		{`imageCreate(input: $input) {"input":{"url":"https://site.test/a.jpg"}}`, func(c *Client) error {
			_, err := c.CreateImage(bg, ImageInput{URL: "https://site.test/a.jpg"})
			return err
		}},
	} {
		s := newStub(t, `{"data":{}}`)
		_ = c.call(s.Client)
		if len(s.asked) != 1 {
			t.Errorf("%s: %d requests", c.want, len(s.asked))
			continue
		}
		root, vars, _ := strings.Cut(c.want, ` {"`)
		if vars != "" {
			vars = `{"` + vars
		}
		if got := s.vars(t); got != vars && (got != "null" || vars != "") || !strings.Contains(s.asked[0].Query, " "+root) {
			t.Errorf("want %s\nsent %s %s", c.want, strings.Join(strings.Fields(s.asked[0].Query), " "), got)
		}
	}
}

func TestEditDetailsByType(t *testing.T) {
	for name, set := range map[string]func(EditDetails) bool{
		"SceneEdit": func(d EditDetails) bool {
			return d.Scene != nil && d.Performer == nil && d.Studio == nil && d.Tag == nil
		},
		"PerformerEdit": func(d EditDetails) bool {
			return d.Performer != nil && d.Scene == nil && d.Studio == nil && d.Tag == nil
		},
		"StudioEdit": func(d EditDetails) bool {
			return d.Studio != nil && d.Scene == nil && d.Performer == nil && d.Tag == nil
		},
		"TagEdit": func(d EditDetails) bool {
			return d.Tag != nil && d.Scene == nil && d.Performer == nil && d.Studio == nil
		},
	} {
		var d EditDetails
		if err := json.Unmarshal([]byte(`{"__typename":"`+name+`"}`), &d); err != nil || !set(d) {
			t.Errorf("%s: %+v %v", name, d, err)
		}
	}
}
