package stashbox

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"slices"
	"strings"
	"time"
)

// UserRef names a [User].
type UserRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Operation is what an edit does.
type Operation string

// The operations. OpDestroy marks a record deleted; OpMerge does so to the sources
// and redirects them to the target.
const (
	OpCreate  Operation = "CREATE"
	OpModify  Operation = "MODIFY"
	OpDestroy Operation = "DESTROY"
	OpMerge   Operation = "MERGE"
)

// EditStatus is where an edit stands.
type EditStatus string

// The statuses. Failed is an edit that was accepted but could not be applied;
// a comment on it says why.
const (
	EditPending           EditStatus = "PENDING"
	EditAccepted          EditStatus = "ACCEPTED"
	EditRejected          EditStatus = "REJECTED"
	EditImmediateAccepted EditStatus = "IMMEDIATE_ACCEPTED"
	EditImmediateRejected EditStatus = "IMMEDIATE_REJECTED"
	EditFailed            EditStatus = "FAILED"
	EditCanceled          EditStatus = "CANCELED"
)

// TargetType is the kind of record an edit is about.
type TargetType string

// The target types.
const (
	TargetScene     TargetType = "SCENE"
	TargetStudio    TargetType = "STUDIO"
	TargetPerformer TargetType = "PERFORMER"
	TargetTag       TargetType = "TAG"
)

// Vote is a vote on an edit.
type Vote string

// The votes. The last two only show up in results, for [Client.ApproveEdit]
// and for a moderator's [Client.CancelEdit].
const (
	VoteAbstain         Vote = "ABSTAIN"
	VoteAccept          Vote = "ACCEPT"
	VoteReject          Vote = "REJECT"
	VoteImmediateAccept Vote = "IMMEDIATE_ACCEPT"
	VoteImmediateReject Vote = "IMMEDIATE_REJECT"
)

// Edit is a proposed change.
type Edit struct {
	ID string `json:"id"`
	// User is nil when the account is gone.
	User *UserRef `json:"user"`
	// Target is nil for a new record until the edit is applied.
	Target       *EditTarget  `json:"target"`
	TargetType   TargetType   `json:"target_type"`
	MergeSources []EditTarget `json:"merge_sources"`
	Operation    Operation    `json:"operation"`
	Bot          bool         `json:"bot"`
	// Details has the new values and OldDetails those they replace. A field
	// empty in Details but set in OldDetails is being cleared.
	Details    *EditDetails `json:"details"`
	OldDetails *EditDetails `json:"old_details"`
	// Options is set for performers only.
	Options  *AliasOptions `json:"options"`
	Comments []EditComment `json:"comments"`
	Votes    []EditVote    `json:"votes"`
	// VoteCount is accepting minus rejecting votes.
	VoteCount int `json:"vote_count"`
	// Destructive edits stay open for a minimum time however the votes fall.
	Destructive bool       `json:"destructive"`
	Status      EditStatus `json:"status"`
	Applied     bool       `json:"applied"`
	UpdateCount int        `json:"update_count"`
	Updatable   bool       `json:"updatable"`
	Created     time.Time  `json:"created"`
	// Updated, Closed and Expires are nil until they apply.
	Updated *time.Time `json:"updated"`
	Closed  *time.Time `json:"closed"`
	Expires *time.Time `json:"expires"`
}

// EditTarget names the record an edit is about.
type EditTarget struct {
	// Kind is "Scene", "Performer", "Studio" or "Tag".
	Kind string `json:"__typename"`
	ID   string `json:"id"`
	// Title is for scenes, Name for the others.
	Title   string `json:"title"`
	Name    string `json:"name"`
	Deleted bool   `json:"deleted"`
}

// AliasOptions says what an edit does to the names a performer is credited
// under. Nil means the server's default: false for the first, true for the
// second.
type AliasOptions struct {
	// SetModifyAliases credits the old name on scenes when Name changes.
	SetModifyAliases *bool `json:"set_modify_aliases,omitempty"`
	// SetMergeAliases credits merged performers under their old names.
	SetMergeAliases *bool `json:"set_merge_aliases,omitempty"`
}

// EditComment is a comment on an edit.
type EditComment struct {
	ID      string    `json:"id"`
	User    *UserRef  `json:"user"`
	Date    time.Time `json:"date"`
	Comment string    `json:"comment"`
	// Updated is set when a moderator changed the text.
	Updated *time.Time `json:"updated"`
	// Hidden comments are shown to moderators and their author only.
	Hidden bool `json:"hidden"`
}

// EditVote is a user's vote on an edit.
type EditVote struct {
	User *UserRef  `json:"user"`
	Date time.Time `json:"date"`
	Vote Vote      `json:"vote"`
}

// EditDetails are the values of an edit; only the one for its target type is set.
type EditDetails struct {
	Scene     *SceneEdit
	Performer *PerformerEdit
	Studio    *StudioEdit
	Tag       *TagEdit
}

// UnmarshalJSON picks the field by __typename.
func (d *EditDetails) UnmarshalJSON(b []byte) error {
	*d = EditDetails{}
	switch t, err := typename(b); t {
	case "SceneEdit":
		return json.Unmarshal(b, &d.Scene)
	case "PerformerEdit":
		return json.Unmarshal(b, &d.Performer)
	case "StudioEdit":
		return json.Unmarshal(b, &d.Studio)
	case "TagEdit":
		return json.Unmarshal(b, &d.Tag)
	default:
		return err
	}
}

func typename(b []byte) (string, error) {
	var t struct {
		Name string `json:"__typename"`
	}
	err := json.Unmarshal(b, &t)
	return t.Name, err
}

// SceneEdit is the scene part of an [EditDetails].
type SceneEdit struct {
	Title               string             `json:"title"`
	Details             string             `json:"details"`
	ReleaseDate         string             `json:"date"`
	ProductionDate      string             `json:"production_date"`
	Studio              *StudioRef         `json:"studio"`
	Duration            int                `json:"duration"`
	Director            string             `json:"director"`
	Code                string             `json:"code"`
	AddedURLs           []URL              `json:"added_urls"`
	RemovedURLs         []URL              `json:"removed_urls"`
	AddedPerformers     []Appearance       `json:"added_performers"`
	RemovedPerformers   []Appearance       `json:"removed_performers"`
	AddedTags           []TagRef           `json:"added_tags"`
	RemovedTags         []TagRef           `json:"removed_tags"`
	AddedImages         []Image            `json:"added_images"`
	RemovedImages       []Image            `json:"removed_images"`
	AddedFingerprints   []DraftFingerprint `json:"added_fingerprints"`
	RemovedFingerprints []DraftFingerprint `json:"removed_fingerprints"`
	DraftID             string             `json:"draft_id"`
}

// DraftFingerprint is a file's hash and length in an edit or a draft.
type DraftFingerprint struct {
	Hash      string    `json:"hash"`
	Algorithm Algorithm `json:"algorithm"`
	Duration  int       `json:"duration"`
}

// PerformerEdit is the performer part of an [EditDetails].
type PerformerEdit struct {
	Name             string             `json:"name"`
	Disambiguation   string             `json:"disambiguation"`
	Gender           Gender             `json:"gender"`
	BirthDate        string             `json:"birthdate"`
	DeathDate        string             `json:"deathdate"`
	Ethnicity        string             `json:"ethnicity"`
	Country          string             `json:"country"`
	EyeColor         string             `json:"eye_color"`
	HairColor        string             `json:"hair_color"`
	Height           int                `json:"height"`
	CupSize          string             `json:"cup_size"`
	BandSize         int                `json:"band_size"`
	WaistSize        int                `json:"waist_size"`
	HipSize          int                `json:"hip_size"`
	BreastType       string             `json:"breast_type"`
	CareerStartYear  int                `json:"career_start_year"`
	CareerEndYear    int                `json:"career_end_year"`
	AddedAliases     []string           `json:"added_aliases"`
	RemovedAliases   []string           `json:"removed_aliases"`
	AddedURLs        []URL              `json:"added_urls"`
	RemovedURLs      []URL              `json:"removed_urls"`
	AddedTattoos     []BodyModification `json:"added_tattoos"`
	RemovedTattoos   []BodyModification `json:"removed_tattoos"`
	AddedPiercings   []BodyModification `json:"added_piercings"`
	RemovedPiercings []BodyModification `json:"removed_piercings"`
	AddedImages      []Image            `json:"added_images"`
	RemovedImages    []Image            `json:"removed_images"`
	DraftID          string             `json:"draft_id"`
}

// StudioEdit is the studio part of an [EditDetails].
type StudioEdit struct {
	Name           string     `json:"name"`
	Parent         *StudioRef `json:"parent"`
	AddedAliases   []string   `json:"added_aliases"`
	RemovedAliases []string   `json:"removed_aliases"`
	AddedURLs      []URL      `json:"added_urls"`
	RemovedURLs    []URL      `json:"removed_urls"`
	AddedImages    []Image    `json:"added_images"`
	RemovedImages  []Image    `json:"removed_images"`
}

// TagEdit is the tag part of an [EditDetails].
type TagEdit struct {
	Name           string       `json:"name"`
	Description    string       `json:"description"`
	Category       *TagCategory `json:"category"`
	AddedAliases   []string     `json:"added_aliases"`
	RemovedAliases []string     `json:"removed_aliases"`
}

const (
	userRefFields     = ` id name `
	editCommentFields = ` id user {` + userRefFields + `} date comment updated hidden `
	editTargetFields  = ` __typename
		... on Scene { id title deleted }
		... on Performer { id name deleted }
		... on Studio { id name deleted }
		... on Tag { id name deleted } `

	draftFingerprintFields = ` hash algorithm duration `
	appearanceFields       = ` performer { id name disambiguation gender deleted } as `
	bodyModFields          = ` location description `

	sceneEditFields = ` title details date production_date studio { id name } duration director code
		added_urls {` + urlFields + `} removed_urls {` + urlFields + `}
		added_performers {` + appearanceFields + `} removed_performers {` + appearanceFields + `}
		added_tags { id name } removed_tags { id name }
		added_images {` + imageFields + `} removed_images {` + imageFields + `}
		added_fingerprints {` + draftFingerprintFields + `} removed_fingerprints {` + draftFingerprintFields + `}
		draft_id `
	performerEditFields = ` name disambiguation gender birthdate deathdate ethnicity country eye_color hair_color height
		cup_size band_size waist_size hip_size breast_type career_start_year career_end_year
		added_aliases removed_aliases
		added_urls {` + urlFields + `} removed_urls {` + urlFields + `}
		added_tattoos {` + bodyModFields + `} removed_tattoos {` + bodyModFields + `}
		added_piercings {` + bodyModFields + `} removed_piercings {` + bodyModFields + `}
		added_images {` + imageFields + `} removed_images {` + imageFields + `}
		draft_id `
	studioEditFields = ` name parent { id name } added_aliases removed_aliases
		added_urls {` + urlFields + `} removed_urls {` + urlFields + `}
		added_images {` + imageFields + `} removed_images {` + imageFields + `} `
	tagEditFields = ` name description category {` + tagCategoryFields + `} added_aliases removed_aliases `

	editDetailsFields = ` __typename
		... on SceneEdit {` + sceneEditFields + `}
		... on PerformerEdit {` + performerEditFields + `}
		... on StudioEdit {` + studioEditFields + `}
		... on TagEdit {` + tagEditFields + `} `

	editFields = ` id user {` + userRefFields + `} target {` + editTargetFields + `} target_type
		merge_sources {` + editTargetFields + `} operation bot
		details {` + editDetailsFields + `} old_details {` + editDetailsFields + `}
		options { set_modify_aliases set_merge_aliases }
		comments {` + editCommentFields + `} votes { user {` + userRefFields + `} date vote }
		vote_count destructive status applied update_count updatable created updated closed expires `
)

// EditRequest is what every kind of edit has in common.
type EditRequest struct {
	Operation Operation
	// TargetID is the record to change; empty for OpCreate.
	TargetID string
	// MergeSourceIDs, for OpMerge, are the records to fold into the target.
	MergeSourceIDs []string
	// Comment explains the edit to those who vote on it.
	Comment string
	// Bot marks an automated edit, which takes the BOT role.
	Bot bool
}

func (r EditRequest) input() (map[string]any, error) {
	in := map[string]any{"operation": r.Operation}
	switch r.Operation {
	case OpCreate:
		if r.TargetID != "" {
			return nil, fmt.Errorf("stashbox: an edit that creates a record has no TargetID")
		}
	case OpModify, OpDestroy, OpMerge:
		if err := notBlank("edit", "TargetID", r.TargetID); err != nil {
			return nil, err
		}
		in["id"] = r.TargetID
	default:
		return nil, fmt.Errorf("stashbox: unknown edit operation %q", r.Operation)
	}
	if (len(r.MergeSourceIDs) > 0) != (r.Operation == OpMerge) {
		return nil, fmt.Errorf("stashbox: MergeSourceIDs go with OpMerge, and only with it")
	}
	if len(r.MergeSourceIDs) > 0 {
		for _, id := range r.MergeSourceIDs {
			if strings.TrimSpace(id) == "" || id == r.TargetID {
				return nil, fmt.Errorf("stashbox: merge source %q is blank or the target itself", id)
			}
		}
		in["merge_source_ids"] = r.MergeSourceIDs
	}
	if r.Comment != "" {
		in["comment"] = r.Comment
	}
	if r.Bot {
		in["bot"] = true
	}
	return in, nil
}

// submitEdit sends an edit, as a change to the pending edit id unless empty.
func submitEdit(ctx context.Context, c *Client, root, updateRoot, inputType, id string, update bool, r EditRequest,
	details func(writeMode) (map[string]any, error), given bool, options *AliasOptions) (*Edit, error) {
	edit, err := r.input()
	if err != nil {
		return nil, err
	}
	in := map[string]any{"edit": edit}
	if options != nil {
		in["options"] = options
	} else if root == "performerEdit" && r.Operation == OpMerge {
		in["options"] = AliasOptions{} // the defaults apply only within an object
	}
	if update && r.Bot {
		return nil, fmt.Errorf("stashbox: %s: Bot is set when an edit is submitted and cannot be changed", updateRoot)
	}
	switch {
	case r.Operation == OpDestroy && update:
		return nil, fmt.Errorf("stashbox: %s: an edit that destroys a record has nothing to change; this would only drop its votes", updateRoot)
	case r.Operation == OpDestroy && given:
		return nil, fmt.Errorf("stashbox: an edit that destroys a record has no Details")
	case r.Operation == OpDestroy:
	default:
		mode := forChange
		if r.Operation == OpCreate {
			mode = forNew
		}
		d, err := details(mode)
		if err != nil {
			return nil, err
		}
		if r.Operation != OpMerge && len(d) == 0 {
			return nil, fmt.Errorf("stashbox: the edit has no Details")
		}
		in["details"] = d // stash-box crashes on a merge without it
	}
	if !update {
		return mutateRecord[Edit](ctx, c, root, inputType, editFields, in)
	}
	root = updateRoot
	if err := notBlank(root, "edit id", id); err != nil {
		return nil, err
	}
	v, err := result[*Edit](ctx, c, root,
		`mutation($id: ID!, $input: `+inputType+`!) { `+root+`(id: $id, input: $input) {`+editFields+`} }`,
		map[string]any{"id": id, "input": in}, root)
	if err == nil && v == nil {
		return nil, fmt.Errorf("stashbox: %s: the server returned no edit", root)
	}
	return v, err
}

// SubmitSceneEdit proposes a change to a scene, or a new one. It takes the EDIT
// role. Some servers accept new scenes only with a DraftID; see [Config].
func (c *Client) SubmitSceneEdit(ctx context.Context, request EditRequest, details *SceneDetails) (*Edit, error) {
	return c.sceneEdit(ctx, "", false, request, details)
}

// UpdateSceneEdit replaces what the user's own pending edit proposes, which
// drops its votes. Operation and TargetID have to be those of the edit, since
// the server does not check, and Bot cannot be set. A server limits how often this can be done.
func (c *Client) UpdateSceneEdit(ctx context.Context, editID string, request EditRequest, details *SceneDetails) (*Edit, error) {
	return c.sceneEdit(ctx, editID, true, request, details)
}

func (c *Client) sceneEdit(ctx context.Context, id string, update bool, r EditRequest, d *SceneDetails) (*Edit, error) {
	return submitEdit(ctx, c, "sceneEdit", "sceneEditUpdate", "SceneEditInput", id, update, r, orZero(d).input, d != nil, nil)
}

// SubmitPerformerEdit proposes a change to a performer, or a new one. It takes
// the EDIT role. options may be nil.
func (c *Client) SubmitPerformerEdit(ctx context.Context, request EditRequest, details *PerformerDetails, options *AliasOptions) (*Edit, error) {
	return c.performerEdit(ctx, "", false, request, details, options)
}

// UpdatePerformerEdit is [Client.UpdateSceneEdit] for performers.
func (c *Client) UpdatePerformerEdit(ctx context.Context, editID string, request EditRequest, details *PerformerDetails, options *AliasOptions) (*Edit, error) {
	return c.performerEdit(ctx, editID, true, request, details, options)
}

func (c *Client) performerEdit(ctx context.Context, id string, update bool, r EditRequest, d *PerformerDetails, o *AliasOptions) (*Edit, error) {
	return submitEdit(ctx, c, "performerEdit", "performerEditUpdate", "PerformerEditInput", id, update, r, orZero(d).input, d != nil, o)
}

// SubmitStudioEdit proposes a change to a studio, or a new one. It takes the
// EDIT role.
func (c *Client) SubmitStudioEdit(ctx context.Context, request EditRequest, details *StudioDetails) (*Edit, error) {
	return c.studioEdit(ctx, "", false, request, details)
}

// UpdateStudioEdit is [Client.UpdateSceneEdit] for studios.
func (c *Client) UpdateStudioEdit(ctx context.Context, editID string, request EditRequest, details *StudioDetails) (*Edit, error) {
	return c.studioEdit(ctx, editID, true, request, details)
}

func (c *Client) studioEdit(ctx context.Context, id string, update bool, r EditRequest, d *StudioDetails) (*Edit, error) {
	return submitEdit(ctx, c, "studioEdit", "studioEditUpdate", "StudioEditInput", id, update, r, orZero(d).input, d != nil, nil)
}

// SubmitTagEdit proposes a change to a tag, or a new one. It takes the EDIT
// role and on some servers EDIT_TAGS; see [Config]. An OpMerge needs Aliases, all
// that the tag is to have: the server would drop them otherwise.
func (c *Client) SubmitTagEdit(ctx context.Context, request EditRequest, details *TagDetails) (*Edit, error) {
	return c.tagEdit(ctx, "", false, request, details)
}

// UpdateTagEdit is [Client.UpdateSceneEdit] for tags.
func (c *Client) UpdateTagEdit(ctx context.Context, editID string, request EditRequest, details *TagDetails) (*Edit, error) {
	return c.tagEdit(ctx, editID, true, request, details)
}

func (c *Client) tagEdit(ctx context.Context, id string, update bool, r EditRequest, d *TagDetails) (*Edit, error) {
	if r.Operation == OpMerge && (d == nil || d.Aliases == nil) {
		return nil, fmt.Errorf("stashbox: tagEdit: Aliases is nil, and the merge would remove those of the target; pass them all")
	}
	return submitEdit(ctx, c, "tagEdit", "tagEditUpdate", "TagEditInput", id, update, r, orZero(d).input, d != nil, nil)
}

func orZero[T any](p *T) T {
	if p == nil {
		return *new(T)
	}
	return *p
}

// FindEdit returns the edit with this id.
func (c *Client) FindEdit(ctx context.Context, id string) (edit *Edit, found bool, err error) {
	return findOne[Edit](ctx, c, "findEdit", "id", "ID", editFields, id)
}

// EditSort orders edits.
type EditSort string

// The edit orders. Edits never updated or closed count by when they were created.
const (
	EditByCreated EditSort = "CREATED_AT"
	EditByUpdated EditSort = "UPDATED_AT"
	EditByClosed  EditSort = "CLOSED_AT"
)

// MyVote picks edits by how the user voted.
type MyVote string

// The user's votes to look for.
const (
	VotedAbstain MyVote = "ABSTAIN"
	VotedAccept  MyVote = "ACCEPT"
	VotedReject  MyVote = "REJECT"
	NotVoted     MyVote = "NOT_VOTED"
)

// EditFilter narrows an edit query; every field set must match.
type EditFilter struct {
	// UserID is who submitted it.
	UserID     string
	Status     EditStatus
	Operation  Operation
	Applied    *bool
	TargetType TargetType
	// TargetID needs TargetType. It also finds merges from the record, and
	// pending scene edits that add it or set it as studio.
	TargetID string
	// Favorites matches edits touching the user's favorites.
	Favorites bool
	MyVote    MyVote
	Bot       *bool
	// NotMine leaves out the user's own edits, and those of deleted users.
	NotMine bool

	// Sort is by creation and Direction descending unless set.
	Sort      EditSort
	Direction Direction

	// Criteria is merged last into the EditQueryInput sent.
	Criteria map[string]any
}

func (f EditFilter) input() (map[string]any, error) {
	q := newCriteria()
	q.str("user_id", f.UserID)
	q.str("status", string(f.Status))
	q.str("operation", string(f.Operation))
	q.boolean("applied", f.Applied)
	q.str("target_type", string(f.TargetType))
	q.str("target_id", f.TargetID)
	if f.TargetID != "" && f.TargetType == "" {
		q.fail("TargetID needs TargetType")
	}
	if f.Favorites {
		q.m["is_favorite"] = true
	}
	q.str("voted", string(f.MyVote))
	q.boolean("is_bot", f.Bot)
	if f.NotMine {
		q.m["include_user_submitted"] = false
	}
	q.sort(string(f.Sort), string(EditByCreated), f.Direction, Descending)
	return q.input(f.Criteria)
}

// FindEdits returns one page of the edits matching filter and how many match
// in all. page counts from 1; perPage 0 means 25.
func (c *Client) FindEdits(ctx context.Context, filter EditFilter, page, perPage int) ([]Edit, int, error) {
	in, err := filter.input()
	if err != nil {
		return nil, 0, err
	}
	return findPage[Edit](ctx, c, "queryEdits", "edits", "EditQueryInput", editFields, in, page, perPage)
}

// AllEdits walks every edit matching filter, 100 to a request, oldest first
// unless filter sorts. It ends after the first error.
func (c *Client) AllEdits(ctx context.Context, filter EditFilter) iter.Seq2[Edit, error] {
	if filter.Sort == "" && filter.Direction == "" {
		filter.Sort, filter.Direction = EditByCreated, Ascending
	}
	return all(func(e Edit) string { return e.ID }, func(page, perPage int) ([]Edit, int, error) {
		return c.FindEdits(ctx, filter, page, perPage)
	})
}

// VoteOnEdit votes on someone else's pending edit, or changes the user's vote;
// it takes the VOTE role. The vote may close the edit: the edit returned says
// so, and with [EditFailed] that it could not be applied. The immediate votes
// are refused, as the server records them without acting on them.
func (c *Client) VoteOnEdit(ctx context.Context, id string, vote Vote) (*Edit, error) {
	if err := notBlank("editVote", "id", id); err != nil {
		return nil, err
	}
	if !slices.Contains([]Vote{VoteAbstain, VoteAccept, VoteReject}, vote) {
		return nil, fmt.Errorf("stashbox: editVote: %q is not a vote to cast; see ApproveEdit and CancelEdit", vote)
	}
	return mutateRecord[Edit](ctx, c, "editVote", "EditVoteInput", editFields, map[string]any{"id": id, "vote": vote})
}

// CommentOnEdit adds a comment.
func (c *Client) CommentOnEdit(ctx context.Context, id, comment string) (*Edit, error) {
	if err := notBlank("editComment", "id", id, "comment", comment); err != nil {
		return nil, err
	}
	return mutateRecord[Edit](ctx, c, "editComment", "EditCommentInput", editFields, map[string]any{"id": id, "comment": comment})
}

// UpdateEditComment replaces a comment's text; moderators only. reason goes to
// the audit log and may be empty.
func (c *Client) UpdateEditComment(ctx context.Context, commentID, comment, reason string) (*EditComment, error) {
	if err := notBlank("updateEditComment", "id", commentID, "comment", comment); err != nil {
		return nil, err
	}
	in := map[string]any{"id": commentID, "comment": comment}
	if reason != "" {
		in["reason"] = reason
	}
	return mutateRecord[EditComment](ctx, c, "updateEditComment", "UpdateEditCommentInput", editCommentFields, in)
}

// HideEditComment hides a comment or shows it again; moderators only. The
// oldest comment on an edit cannot be hidden. reason goes to the audit log and
// may be empty.
func (c *Client) HideEditComment(ctx context.Context, commentID string, hidden bool, reason string) (*EditComment, error) {
	if err := notBlank("hideEditComment", "id", commentID); err != nil {
		return nil, err
	}
	in := map[string]any{"id": commentID, "hidden": hidden}
	if reason != "" {
		in["reason"] = reason
	}
	return mutateRecord[EditComment](ctx, c, "hideEditComment", "HideEditCommentInput", editCommentFields, in)
}

// ApproveEdit applies a pending edit at once; moderators only. Check the
// result: when applying fails there is no error, only [EditFailed].
func (c *Client) ApproveEdit(ctx context.Context, id string) (*Edit, error) {
	return c.editByID(ctx, "approveEdit", "ApproveEditInput", id)
}

// CancelEdit withdraws the user's own pending edit, or rejects someone else's
// at once for a moderator.
func (c *Client) CancelEdit(ctx context.Context, id string) (*Edit, error) {
	return c.editByID(ctx, "cancelEdit", "CancelEditInput", id)
}

func (c *Client) editByID(ctx context.Context, root, inputType, id string) (*Edit, error) {
	if err := notBlank(root, "id", id); err != nil {
		return nil, err
	}
	return mutateRecord[Edit](ctx, c, root, inputType, editFields, map[string]any{"id": id})
}

// DeleteEdit removes a closed edit for good; moderators only. What it changed
// stays changed. The audit log keeps the reason, which is required.
func (c *Client) DeleteEdit(ctx context.Context, id, reason string) error {
	if err := notBlank("deleteEdit", "id", id, "reason", reason); err != nil {
		return err
	}
	return doInput(ctx, c, "deleteEdit", "DeleteEditInput", map[string]any{"id": id, "reason": reason})
}

// EditAmendment takes parts out of the record of a closed edit.
type EditAmendment struct {
	// Reason goes to the audit log and is required.
	Reason string
	// Fields are single values to take out, by their name in stash-box's data,
	// such as "title".
	Fields []string
	// Added and Removed are positions in the lists of additions and removals,
	// by list name, such as "urls".
	Added   map[string][]int
	Removed map[string][]int
}

// AmendEdit takes parts out of a closed edit, such as a link that should not
// be public; moderators only. What the edit changed stays changed. The server
// ignores names and positions it does not know, so check the result.
func (c *Client) AmendEdit(ctx context.Context, id string, amendment EditAmendment) (*Edit, error) {
	if err := notBlank("amendEdit", "id", id, "reason", amendment.Reason); err != nil {
		return nil, err
	}
	in := map[string]any{"id": id, "reason": amendment.Reason}
	if len(amendment.Fields) > 0 {
		in["remove_fields"] = amendment.Fields
	}
	for name, lists := range map[string]map[string][]int{"remove_added_items": amendment.Added, "remove_removed_items": amendment.Removed} {
		var items []map[string]any
		for field, indices := range lists {
			if len(indices) == 0 {
				continue
			}
			// The server removes one item per entry, so a repeat takes a neighbour.
			indices = slices.Compact(slices.Sorted(slices.Values(indices)))
			items = append(items, map[string]any{"field": field, "indices": indices})
		}
		if len(items) > 0 {
			in[name] = items
		}
	}
	if len(in) == 2 {
		return nil, fmt.Errorf("stashbox: amendEdit: nothing to take out")
	}
	return mutateRecord[Edit](ctx, c, "amendEdit", "AmendEditInput", editFields, in)
}
