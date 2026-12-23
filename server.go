package stashbox

import (
	"context"
	"errors"
)

// Version is the server's build.
type Version struct {
	Version   string `json:"version"`
	Hash      string `json:"hash"`
	BuildTime string `json:"build_time"`
	BuildType string `json:"build_type"`
}

const versionFields = ` version hash build_time build_type `

// Version returns the server's version.
func (c *Client) Version(ctx context.Context) (Version, error) {
	return result[Version](ctx, c, "version", `{ version {`+versionFields+`} }`, nil, "version")
}

// Config is the part of the server's settings it shows to users.
type Config struct {
	HostURL           string `json:"host_url"`
	RequireInvite     bool   `json:"require_invite"`
	RequireActivation bool   `json:"require_activation"`
	// VotePromotionThreshold is how many accepted edits earn the VOTE role.
	VotePromotionThreshold int `json:"vote_promotion_threshold"`
	// VoteApplicationThreshold is how many votes apply an edit at once.
	VoteApplicationThreshold int `json:"vote_application_threshold"`
	// VotingPeriod and MinDestructiveVotingPeriod are in seconds.
	VotingPeriod               int    `json:"voting_period"`
	MinDestructiveVotingPeriod int    `json:"min_destructive_voting_period"`
	VoteCronInterval           string `json:"vote_cron_interval"`
	GuidelinesURL              string `json:"guidelines_url"`
	// RequireSceneDraft: new scenes must be submitted from a draft.
	RequireSceneDraft bool `json:"require_scene_draft"`
	// EditUpdateLimit is how often a pending edit may be changed.
	EditUpdateLimit int `json:"edit_update_limit"`
	// RequireTagRole: editing tags takes the EDIT_TAGS role.
	RequireTagRole bool `json:"require_tag_role"`
}

const configFields = ` host_url require_invite require_activation vote_promotion_threshold
	vote_application_threshold voting_period min_destructive_voting_period vote_cron_interval
	guidelines_url require_scene_draft edit_update_limit require_tag_role `

// Config returns the server's public settings. It needs no API key.
func (c *Client) Config(ctx context.Context) (Config, error) {
	return result[Config](ctx, c, "getConfig", `{ getConfig {`+configFields+`} }`, nil, "getConfig")
}

// Role is something a user may do.
type Role string

// The roles. RoleAdmin includes every other one, and any role includes RoleRead.
const (
	RoleRead          Role = "READ"
	RoleVote          Role = "VOTE"
	RoleEdit          Role = "EDIT"
	RoleModify        Role = "MODIFY"
	RoleModerate      Role = "MODERATE"
	RoleAdmin         Role = "ADMIN"
	RoleInvite        Role = "INVITE"
	RoleManageInvites Role = "MANAGE_INVITES"
	RoleBot           Role = "BOT"
	RoleReadOnly      Role = "READ_ONLY"
	RoleEditTags      Role = "EDIT_TAGS"
)

// CurrentUser is the owner of the API key.
type CurrentUser struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Roles []Role `json:"roles"`
	Email string `json:"email"`
}

// Me returns the owner of the API key, which makes it a check of the key too.
func (c *Client) Me(ctx context.Context) (CurrentUser, error) {
	me, err := result[*CurrentUser](ctx, c, "me", `{ me { id name roles email } }`, nil, "me")
	if err == nil && me == nil {
		err = errors.New("stashbox: me: the server names no user for this key")
	}
	if err != nil {
		return CurrentUser{}, err
	}
	return *me, nil
}
