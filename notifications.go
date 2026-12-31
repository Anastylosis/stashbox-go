package stashbox

import (
	"context"
	"iter"
	"slices"
	"strings"
	"time"
)

// NotificationType is what a notification is about.
type NotificationType string

// The notification types. NotifyFingerprintMoved comes for phashes only.
const (
	NotifyFavoritePerformerScene NotificationType = "FAVORITE_PERFORMER_SCENE"
	NotifyFavoritePerformerEdit  NotificationType = "FAVORITE_PERFORMER_EDIT"
	NotifyFavoriteStudioScene    NotificationType = "FAVORITE_STUDIO_SCENE"
	NotifyFavoriteStudioEdit     NotificationType = "FAVORITE_STUDIO_EDIT"
	NotifyCommentOwnEdit         NotificationType = "COMMENT_OWN_EDIT"
	NotifyDownvoteOwnEdit        NotificationType = "DOWNVOTE_OWN_EDIT"
	NotifyFailedOwnEdit          NotificationType = "FAILED_OWN_EDIT"
	NotifyCommentCommentedEdit   NotificationType = "COMMENT_COMMENTED_EDIT"
	NotifyCommentVotedEdit       NotificationType = "COMMENT_VOTED_EDIT"
	NotifyUpdatedEdit            NotificationType = "UPDATED_EDIT"
	NotifyFingerprintedSceneEdit NotificationType = "FINGERPRINTED_SCENE_EDIT"
	NotifyFingerprintMoved       NotificationType = "FINGERPRINT_MOVED"
)

// Notification tells the user that something happened.
type Notification struct {
	Created time.Time         `json:"created"`
	Read    bool              `json:"read"`
	Level   NotificationLevel `json:"level"`
	Data    NotificationData  `json:"data"`
}

// NotificationLevel is how pressing a notification is.
type NotificationLevel string

// The levels.
const (
	LevelNormal NotificationLevel = "NORMAL"
	LevelUrgent NotificationLevel = "URGENT"
)

// NotificationData is what a [Notification] is about.
type NotificationData struct {
	// Kind is the name of stash-box's type, such as "CommentOwnEdit".
	Kind string `json:"__typename"`
	// Edit is set for the edit types, and Comment for the comment types.
	Edit    *EditRef             `json:"edit"`
	Comment *NotificationComment `json:"comment"`
	// Scene is set for the types about a favorite's scene.
	Scene *SceneRef `json:"scene"`
	// FromScene, ToScene and Hash are set for NotifyFingerprintMoved.
	FromScene *SceneRef `json:"source_scene"`
	ToScene   *SceneRef `json:"target_scene"`
	Hash      string    `json:"fingerprint_hash"`
}

// NotificationComment is a comment and the edit it was made on.
type NotificationComment struct {
	EditComment
	Edit EditRef `json:"edit"`
}

// EditRef names an [Edit].
type EditRef struct {
	ID         string     `json:"id"`
	TargetType TargetType `json:"target_type"`
	Operation  Operation  `json:"operation"`
	Status     EditStatus `json:"status"`
}

const (
	editRefFields      = ` id target_type operation status `
	notificationFields = ` created read level data { __typename
		... on FavoritePerformerScene { scene {` + sceneRefFields + `} }
		... on FavoritePerformerEdit { edit {` + editRefFields + `} }
		... on FavoriteStudioScene { scene {` + sceneRefFields + `} }
		... on FavoriteStudioEdit { edit {` + editRefFields + `} }
		... on CommentOwnEdit { comment {` + notificationCommentFields + `} }
		... on DownvoteOwnEdit { edit {` + editRefFields + `} }
		... on FailedOwnEdit { edit {` + editRefFields + `} }
		... on CommentCommentedEdit { comment {` + notificationCommentFields + `} }
		... on CommentVotedEdit { comment {` + notificationCommentFields + `} }
		... on UpdatedEdit { edit {` + editRefFields + `} }
		... on FingerprintedSceneEdit { edit {` + editRefFields + `} }
		... on FingerprintMovedScene { source_scene {` + sceneRefFields + `} target_scene {` + sceneRefFields + `} fingerprint_hash } } `
	notificationCommentFields = editCommentFields + ` edit {` + editRefFields + `} `
)

// notificationKinds maps stash-box's data types to its notification types.
var notificationKinds = map[string]NotificationType{
	"FavoritePerformerScene": NotifyFavoritePerformerScene,
	"FavoritePerformerEdit":  NotifyFavoritePerformerEdit,
	"FavoriteStudioScene":    NotifyFavoriteStudioScene,
	"FavoriteStudioEdit":     NotifyFavoriteStudioEdit,
	"CommentOwnEdit":         NotifyCommentOwnEdit,
	"DownvoteOwnEdit":        NotifyDownvoteOwnEdit,
	"FailedOwnEdit":          NotifyFailedOwnEdit,
	"CommentCommentedEdit":   NotifyCommentCommentedEdit,
	"CommentVotedEdit":       NotifyCommentVotedEdit,
	"UpdatedEdit":            NotifyUpdatedEdit,
	"FingerprintedSceneEdit": NotifyFingerprintedSceneEdit,
	"FingerprintMovedScene":  NotifyFingerprintMoved,
}

// Type is the notification's type.
func (n Notification) Type() NotificationType { return notificationKinds[n.Data.Kind] }

// targetID is the id stash-box knows the notification by.
func (n Notification) targetID() string {
	switch {
	case n.Data.Comment != nil:
		return n.Data.Comment.ID
	case n.Data.Edit != nil:
		return n.Data.Edit.ID
	case n.Data.Scene != nil:
		return n.Data.Scene.ID
	case n.Data.FromScene != nil:
		return n.Data.FromScene.ID
	}
	return ""
}

// NotificationFilter narrows a notification query.
type NotificationFilter struct {
	Type       NotificationType
	UnreadOnly bool
}

// FindNotifications returns one page of the user's notifications matching
// filter, newest first, and how many match in all. page counts from 1; perPage 0
// means 25.
func (c *Client) FindNotifications(ctx context.Context, filter NotificationFilter, page, perPage int) ([]Notification, int, error) {
	in := map[string]any{"unread_only": filter.UnreadOnly}
	if filter.Type != "" {
		in["type"] = filter.Type
	}
	return findPage[Notification](ctx, c, "queryNotifications", "notifications", "QueryNotificationsInput", notificationFields, in, page, perPage)
}

// AllNotifications walks every notification matching filter, newest first, 100 to
// a request. It ends after the first error. Marking some as read on the way,
// with UnreadOnly set, makes it miss others: collect them first.
func (c *Client) AllNotifications(ctx context.Context, filter NotificationFilter) iter.Seq2[Notification, error] {
	key := func(n Notification) string { // they have no id of their own
		if n.targetID() == "" {
			return "" // of a kind not known here: never taken for a repeated one
		}
		return strings.Join([]string{n.Data.Kind, n.targetID(), n.Data.Hash, n.Created.String()}, " ")
	}
	return all(key, func(page, perPage int) ([]Notification, int, error) {
		return c.FindNotifications(ctx, filter, page, perPage)
	})
}

// UnreadCount is how many notifications the user has not read.
type UnreadCount struct {
	Total  int `json:"total"`
	Urgent int `json:"urgent"`
}

const unreadFields = ` total urgent `

// UnreadNotifications counts the user's unread notifications.
func (c *Client) UnreadNotifications(ctx context.Context) (UnreadCount, error) {
	return result[UnreadCount](ctx, c, "getUnreadNotificationCount", `{ getUnreadNotificationCount {`+unreadFields+`} }`, nil, "getUnreadNotificationCount")
}

// MarkNotificationRead marks one notification from [Client.FindNotifications]
// as read, together with any other of its type about the same record.
func (c *Client) MarkNotificationRead(ctx context.Context, notification Notification) error {
	kind, id := notification.Type(), notification.targetID()
	if kind == "" || id == "" {
		return refuse("markNotificationsRead: not a notification from FindNotifications")
	}
	return do(ctx, c, "markNotificationsRead", "notification: MarkNotificationReadInput",
		map[string]any{"notification": map[string]any{"type": kind, "id": id}})
}

// MarkAllNotificationsRead marks every notification of the user as read.
func (c *Client) MarkAllNotificationsRead(ctx context.Context) error {
	return do(ctx, c, "markNotificationsRead", "notification: MarkNotificationReadInput", map[string]any{})
}

// SetNotificationSubscriptions replaces the types the user is notified of;
// none turns them all off. The server silently drops those that take a role
// the user lacks, VOTE or EDIT; [Client.FindAccount] shows what it kept.
func (c *Client) SetNotificationSubscriptions(ctx context.Context, kinds ...NotificationType) error {
	if slices.ContainsFunc(kinds, func(k NotificationType) bool { return strings.TrimSpace(string(k)) == "" }) {
		return refuse("updateNotificationSubscriptions: blank type")
	}
	return do(ctx, c, "updateNotificationSubscriptions", "subscriptions: [NotificationEnum!]!",
		map[string]any{"subscriptions": append([]NotificationType{}, kinds...)})
}
