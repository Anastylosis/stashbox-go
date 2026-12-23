package stashbox

import (
	"context"
	"slices"
	"time"
)

// SceneDetails is what a scene is given when it is created, updated or edited.
// Nil leaves a field alone; a pointer to the zero value, or an empty list,
// clears it. A list replaces the whole of the present one.
type SceneDetails struct {
	Title   *string
	Details *string
	// ReleaseDate and ProductionDate are "2020-05-01", "2020-05" or "2020".
	ReleaseDate    *string
	ProductionDate *string
	StudioID       *string
	// Duration is in seconds.
	Duration *int
	Director *string
	Code     *string

	URLs       []URLInput
	Performers []AppearanceInput
	TagIDs     []string
	ImageIDs   []string
	// Fingerprints cannot be changed by an edit, only given to a new scene.
	Fingerprints []FingerprintInput

	// DraftID, for edits, is the [Draft] this came from.
	DraftID *string
}

func (s SceneDetails) input(mode writeMode) (map[string]any, error) {
	d := newDetails(mode)
	d.text("title", s.Title)
	d.text("details", s.Details)
	d.date("date", s.ReleaseDate)
	d.date("production_date", s.ProductionDate)
	d.ref("studio_id", s.StudioID)
	d.number("duration", s.Duration)
	d.text("director", s.Director)
	d.text("code", s.Code)
	d.urls(s.URLs)
	for _, p := range s.Performers {
		if err := notBlank("performers", "id", p.PerformerID); err != nil {
			d.fail("%w", err)
		}
	}
	putList(d, "performers", s.Performers)
	d.ids("tag_ids", s.TagIDs)
	d.ids("image_ids", s.ImageIDs)
	d.draft(s.DraftID)

	if mode == forCreate && (s.ReleaseDate == nil || *s.ReleaseDate == "") {
		d.fail("date is required")
	}
	if mode == forChange && s.Fingerprints != nil {
		d.fail("an edit cannot change fingerprints; use SubmitFingerprint")
	}
	prints, err := fingerprintInputs(s.Fingerprints)
	if err != nil {
		d.fail("fingerprints: %w", err)
	}
	if mode.edit() && slices.ContainsFunc(s.Fingerprints, func(f FingerprintInput) bool { return len(f.UserIDs) > 0 }) {
		d.fail("fingerprints: an edit submits for its author only, not for UserIDs")
	}
	if !mode.edit() {
		for _, f := range prints {
			f["created"] = time.Now().UTC().Format(time.RFC3339)
		}
		if mode == forCreate && prints == nil {
			prints = []map[string]any{}
		}
	}
	putList(d, "fingerprints", prints)
	return d.input()
}

func fingerprintInputs(prints []FingerprintInput) ([]map[string]any, error) {
	if prints == nil {
		return nil, nil
	}
	out := make([]map[string]any, len(prints))
	for i, f := range prints {
		var err error
		if out[i], err = f.fields(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// CreateScene adds a scene without an edit, which takes the MODIFY role. See
// [Client.SubmitSceneEdit] for proposing one. ReleaseDate is required.
func (c *Client) CreateScene(ctx context.Context, scene SceneDetails) (*Scene, error) {
	in, err := scene.input(forCreate)
	if err != nil {
		return nil, err
	}
	return mutateRecord[Scene](ctx, c, "sceneCreate", "SceneCreateInput", c.sceneFields, in)
}

// UpdateScene changes a scene without an edit, which takes the MODIFY role.
// It replaces every list, so all of them must be given, and it assigns every
// fingerprint to the user or to the UserIDs given: the users who submitted them
// are lost. An edit has neither problem.
func (c *Client) UpdateScene(ctx context.Context, id string, scene SceneDetails) (*Scene, error) {
	in, err := scene.input(forUpdate)
	if in, err = withID(id, in, err); err != nil {
		return nil, err
	}
	return mutateRecord[Scene](ctx, c, "sceneUpdate", "SceneUpdateInput", c.sceneFields, in)
}

// DeleteScene removes a scene for good, which takes the MODIFY role. An edit
// with [OpDestroy] only marks it deleted.
func (c *Client) DeleteScene(ctx context.Context, id string) error {
	return c.destroy(ctx, "sceneDestroy", "SceneDestroyInput", id)
}

func (c *Client) destroy(ctx context.Context, root, inputType, id string) error {
	if err := notBlank(root, "id", id); err != nil {
		return err
	}
	return doInput(ctx, c, root, inputType, map[string]any{"id": id})
}
