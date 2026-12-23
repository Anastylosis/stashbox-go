package stashbox

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"time"
)

// User is what everyone can see of a user.
type User struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	VoteCount VoteCounts `json:"vote_count"`
	EditCount EditCounts `json:"edit_count"`
}

// VoteCounts counts a user's votes.
type VoteCounts struct {
	Abstain         int `json:"abstain"`
	Accept          int `json:"accept"`
	Reject          int `json:"reject"`
	ImmediateAccept int `json:"immediate_accept"`
	ImmediateReject int `json:"immediate_reject"`
}

// EditCounts counts a user's edits by status, those marked as a bot's apart.
type EditCounts struct {
	Accepted             int `json:"accepted"`
	Rejected             int `json:"rejected"`
	Pending              int `json:"pending"`
	ImmediateAccepted    int `json:"immediate_accepted"`
	ImmediateRejected    int `json:"immediate_rejected"`
	Failed               int `json:"failed"`
	Canceled             int `json:"canceled"`
	AcceptedBot          int `json:"accepted_bot"`
	RejectedBot          int `json:"rejected_bot"`
	PendingBot           int `json:"pending_bot"`
	ImmediateAcceptedBot int `json:"immediate_accepted_bot"`
	ImmediateRejectedBot int `json:"immediate_rejected_bot"`
	FailedBot            int `json:"failed_bot"`
	CanceledBot          int `json:"canceled_bot"`
}

// Account is a user with what only they and admins can see.
type Account struct {
	User
	Roles         []Role             `json:"roles"`
	Email         string             `json:"email"`
	Subscriptions []NotificationType `json:"notification_subscriptions"`
	APICalls      int                `json:"api_calls"`
	InvitedBy     *UserRef           `json:"invited_by"`
	InviteTokens  int                `json:"invite_tokens"`
	InviteCodes   []InviteCode       `json:"invite_codes"`
}

// InviteCode lets someone register.
type InviteCode struct {
	ID string `json:"id"`
	// Uses is how many are left, nil without a limit.
	Uses *int `json:"uses"`
	// Expires is nil for a code that does not.
	Expires *time.Time `json:"expires"`
}

const (
	userFields = ` id name vote_count { abstain accept reject immediate_accept immediate_reject }
		edit_count { accepted rejected pending immediate_accepted immediate_rejected failed canceled
			accepted_bot rejected_bot pending_bot immediate_accepted_bot immediate_rejected_bot failed_bot canceled_bot } `
	accountFields = userFields + ` roles email notification_subscriptions api_calls
		invited_by {` + userRefFields + `} invite_tokens invite_codes { id uses expires } `
)

// FindUser returns the user with this id.
func (c *Client) FindUser(ctx context.Context, id string) (user *User, found bool, err error) {
	return findOne[User](ctx, c, "findUser", "id", "ID", userFields, id)
}

// FindUserByName returns the user with exactly this name, ignoring case.
func (c *Client) FindUserByName(ctx context.Context, name string) (user *User, found bool, err error) {
	return findOne[User](ctx, c, "findUser", "username", "String", userFields, name)
}

// FindAccount returns all of the user with this id: the owner of the API key,
// or anyone for an admin.
func (c *Client) FindAccount(ctx context.Context, id string) (account *Account, found bool, err error) {
	return findOne[Account](ctx, c, "findUser", "id", "ID", accountFields, id)
}

// AccountFilter narrows a user query. stash-box ignores every other filter.
type AccountFilter struct {
	// NameOrEmail matches a part of either.
	NameOrEmail string
}

// FindAccounts returns one page of the users matching filter, by name, and how
// many match in all; admins only. page counts from 1; perPage 0 means 25.
func (c *Client) FindAccounts(ctx context.Context, filter AccountFilter, page, perPage int) ([]Account, int, error) {
	q := newCriteria()
	q.str("name", filter.NameOrEmail)
	if q.err != nil {
		return nil, 0, q.err
	}
	return findPage[Account](ctx, c, "queryUsers", "users", "UserQueryInput", accountFields, q.m, page, perPage)
}

// AllAccounts walks every user matching filter, 100 to a request. It ends after
// the first error.
func (c *Client) AllAccounts(ctx context.Context, filter AccountFilter) iter.Seq2[Account, error] {
	return all(func(a Account) string { return a.ID }, func(page, perPage int) ([]Account, int, error) {
		return c.FindAccounts(ctx, filter, page, perPage)
	})
}

// NewAccount is a user to create.
type NewAccount struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	// Roles are all the user is to have. Nil is refused: without a role an
	// account can do nothing.
	Roles []Role `json:"roles"`
	// InvitedByID is the user to name as the one who invited them.
	InvitedByID string `json:"invited_by_id,omitempty"`
}

// CreateUser adds a user; admins only.
func (c *Client) CreateUser(ctx context.Context, account NewAccount) (*Account, error) {
	if err := notBlank("userCreate", "name", account.Name, "email", account.Email, "password", account.Password); err != nil {
		return nil, err
	}
	if account.Roles == nil {
		return nil, errors.New("stashbox: userCreate: Roles are required")
	}
	return mutateRecord[Account](ctx, c, "userCreate", "UserCreateInput", accountFields, account)
}

// AccountUpdate changes a user. Nil leaves a field alone, but Roles are always
// replaced.
type AccountUpdate struct {
	Name     *string `json:"name,omitempty"`
	Email    *string `json:"email,omitempty"`
	Password *string `json:"password,omitempty"`
	// Roles are all the user is to have. Nil is refused, since stash-box would
	// take every role away.
	Roles []Role `json:"roles"`
}

// UpdateUser changes a user; admins only.
func (c *Client) UpdateUser(ctx context.Context, id string, update AccountUpdate) (*Account, error) {
	if err := notBlank("userUpdate", "id", id); err != nil {
		return nil, err
	}
	if update.Roles == nil {
		return nil, fmt.Errorf("stashbox: userUpdate: Roles is nil, and the server would take every role away; pass them all")
	}
	return mutateRecord[Account](ctx, c, "userUpdate", "UserUpdateInput", accountFields, struct {
		ID string `json:"id"`
		AccountUpdate
	}{id, update})
}

// DeleteUser removes a user; admins only. Their pending edits stay open, with
// no User.
func (c *Client) DeleteUser(ctx context.Context, id string) error {
	return c.destroy(ctx, "userDestroy", "UserDestroyInput", id)
}

// Register starts signing up. The server mails an activation key to the
// address, or returns it when it does not verify addresses; see [Config].
// inviteCode may be empty where none is required. It needs no API key.
func (c *Client) Register(ctx context.Context, email, inviteCode string) (activationKey string, err error) {
	if err := notBlank("newUser", "email", email); err != nil {
		return "", err
	}
	in := map[string]any{"email": email}
	if inviteCode != "" {
		in["invite_key"] = inviteCode
	}
	return result[string](ctx, c, "newUser", `mutation($input: NewUserInput!) { newUser(input: $input) }`, map[string]any{"input": in}, "newUser")
}

// Activate finishes signing up. It needs no API key.
func (c *Client) Activate(ctx context.Context, activationKey, name, password string) (*UserRef, error) {
	if err := notBlank("activateNewUser", "activation key", activationKey, "name", name, "password", password); err != nil {
		return nil, err
	}
	return mutateRecord[UserRef](ctx, c, "activateNewUser", "ActivateNewUserInput", userRefFields,
		map[string]any{"activation_key": activationKey, "name": name, "password": password})
}

// RegenerateAPIKey replaces the API key of a user and returns the new one. An
// empty id means the owner of the present key, which stops working: make a new
// Client. Another user's takes an admin.
func (c *Client) RegenerateAPIKey(ctx context.Context, userID string) (string, error) {
	vars := map[string]any{}
	if userID != "" {
		vars["id"] = userID
	}
	key, err := result[string](ctx, c, "regenerateAPIKey", `mutation($id: ID) { regenerateAPIKey(userID: $id) }`, vars, "regenerateAPIKey")
	if err == nil && key == "" {
		return "", fmt.Errorf("stashbox: regenerateAPIKey: the server returned no key")
	}
	return key, err
}

// RequestPasswordReset has the server mail a reset key. It reports success for
// an address it does not know. It needs no API key.
func (c *Client) RequestPasswordReset(ctx context.Context, email string) error {
	if err := notBlank("resetPassword", "email", email); err != nil {
		return err
	}
	return doInput(ctx, c, "resetPassword", "ResetPasswordInput", map[string]any{"email": email})
}

// ResetPassword sets a new password with the key from
// [Client.RequestPasswordReset]. It needs no API key.
func (c *Client) ResetPassword(ctx context.Context, resetKey, newPassword string) error {
	if err := notBlank("changePassword", "reset key", resetKey, "password", newPassword); err != nil {
		return err
	}
	return doInput(ctx, c, "changePassword", "UserChangePasswordInput", map[string]any{"reset_key": resetKey, "new_password": newPassword})
}

// ChangePassword changes the user's own password.
func (c *Client) ChangePassword(ctx context.Context, existing, newPassword string) error {
	if err := notBlank("changePassword", "existing password", existing, "password", newPassword); err != nil {
		return err
	}
	return doInput(ctx, c, "changePassword", "UserChangePasswordInput", map[string]any{"existing_password": existing, "new_password": newPassword})
}

// EmailChange is how far a change of address has come.
type EmailChange string

// The stages. v0.10.3 sends the first two and the last but one; anything that
// goes wrong comes as an error.
const (
	EmailConfirmOld   EmailChange = "CONFIRM_OLD"
	EmailConfirmNew   EmailChange = "CONFIRM_NEW"
	EmailExpired      EmailChange = "EXPIRED"
	EmailInvalidToken EmailChange = "INVALID_TOKEN"
	EmailChanged      EmailChange = "SUCCESS"
	EmailChangeError  EmailChange = "ERROR"
)

// RequestEmailChange starts changing the user's address: the server mails a
// token to the present one, for [Client.ValidateEmailChange].
func (c *Client) RequestEmailChange(ctx context.Context) (EmailChange, error) {
	return result[EmailChange](ctx, c, "requestChangeEmail", `mutation { requestChangeEmail }`, nil, "requestChangeEmail")
}

// ValidateEmailChange takes the token from the present address and the new
// address, to which the server mails a token for [Client.ConfirmEmailChange].
func (c *Client) ValidateEmailChange(ctx context.Context, token, newEmail string) (EmailChange, error) {
	if err := notBlank("validateChangeEmail", "token", token, "email", newEmail); err != nil {
		return "", err
	}
	return result[EmailChange](ctx, c, "validateChangeEmail",
		`mutation($token: ID!, $email: String!) { validateChangeEmail(token: $token, email: $email) }`,
		map[string]any{"token": token, "email": newEmail}, "validateChangeEmail")
}

// ConfirmEmailChange takes the token from the new address and finishes the change.
func (c *Client) ConfirmEmailChange(ctx context.Context, token string) (EmailChange, error) {
	if err := notBlank("confirmChangeEmail", "token", token); err != nil {
		return "", err
	}
	return result[EmailChange](ctx, c, "confirmChangeEmail",
		`mutation($token: ID!) { confirmChangeEmail(token: $token) }`, map[string]any{"token": token}, "confirmChangeEmail")
}

// The most stash-box does in one call; it silently does less when asked for more.
const (
	maxInviteCodes  = 50
	maxInviteTokens = 10
)

// UnlimitedUses is for InviteOptions.Uses.
const UnlimitedUses = -1

// InviteOptions says what invite codes to make.
type InviteOptions struct {
	// Codes is how many, up to 50; 0 means one.
	Codes int
	// Uses is how often each can be used; 0 means once.
	Uses int
	// TTL is how long they last, in whole seconds; 0 means forever.
	TTL time.Duration
}

// CreateInviteCodes makes invite codes. Each costs one of the user's invite
// tokens, unless they have the INVITE role.
func (c *Client) CreateInviteCodes(ctx context.Context, options InviteOptions) ([]string, error) {
	const root = "generateInviteCodes"
	if options.Codes < 0 || options.Codes > maxInviteCodes {
		return nil, fmt.Errorf("stashbox: %s: %d codes; the server makes 1 to %d at a time", root, options.Codes, maxInviteCodes)
	}
	if options.Uses < UnlimitedUses || options.TTL < 0 || options.TTL > 0 && options.TTL < time.Second {
		return nil, fmt.Errorf("stashbox: %s: Uses or TTL out of range", root)
	}
	in := map[string]any{"keys": max(options.Codes, 1)}
	if options.Uses != UnlimitedUses {
		in["uses"] = max(options.Uses, 1) // left out, it means no limit
	}
	if options.TTL > 0 {
		in["ttl"] = int(options.TTL / time.Second)
	}
	return result[[]string](ctx, c, root, `mutation($input: GenerateInviteCodeInput) { `+root+`(input: $input) }`, map[string]any{"input": in}, root)
}

// RevokeInviteCode removes one of the user's invite codes and gives back the
// token it cost. Another user's takes the MANAGE_INVITES role, and gives nothing
// back.
func (c *Client) RevokeInviteCode(ctx context.Context, code string) error {
	if err := notBlank("rescindInviteCode", "code", code); err != nil {
		return err
	}
	return do(ctx, c, "rescindInviteCode", "code: ID!", map[string]any{"code": code})
}

// GrantInviteTokens gives a user up to 10 invite tokens and returns how many
// they have then. It takes the MANAGE_INVITES role.
func (c *Client) GrantInviteTokens(ctx context.Context, userID string, amount int) (int, error) {
	if amount > maxInviteTokens {
		return 0, fmt.Errorf("stashbox: grantInvite: the server grants at most %d tokens at a time", maxInviteTokens)
	}
	return c.inviteTokens(ctx, "grantInvite", "GrantInviteInput", userID, amount)
}

// RevokeInviteTokens takes invite tokens from a user, down to none, and returns
// how many are left. It takes the MANAGE_INVITES role.
func (c *Client) RevokeInviteTokens(ctx context.Context, userID string, amount int) (int, error) {
	return c.inviteTokens(ctx, "revokeInvite", "RevokeInviteInput", userID, amount)
}

func (c *Client) inviteTokens(ctx context.Context, root, inputType, userID string, amount int) (int, error) {
	if err := notBlank(root, "user id", userID); err != nil {
		return 0, err
	}
	if amount < 1 {
		return 0, fmt.Errorf("stashbox: %s: amount has to be positive", root)
	}
	return result[int](ctx, c, root, `mutation($input: `+inputType+`!) { `+root+`(input: $input) }`,
		map[string]any{"input": map[string]any{"user_id": userID, "amount": amount}}, root)
}
