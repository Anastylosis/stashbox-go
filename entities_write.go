package stashbox

import "context"

// PerformerDetails is what a performer is given when created, updated or
// edited. Nil leaves a field alone; a pointer to the zero value, or an empty
// list, clears it. A list replaces the whole of the present one.
type PerformerDetails struct {
	Name           *string
	Disambiguation *string
	Gender         *Gender
	// BirthDate and DeathDate are "2020-05-01", "2020-05" or "2020".
	BirthDate *string
	DeathDate *string
	// Ethnicity, EyeColor, HairColor and BreastType are stash-box's enum
	// values, such as "BLACK". Country is a two-letter code.
	Ethnicity *string
	Country   *string
	EyeColor  *string
	HairColor *string
	// Height is in centimetres.
	Height          *int
	CupSize         *string
	BandSize        *int
	WaistSize       *int
	HipSize         *int
	BreastType      *string
	CareerStartYear *int
	CareerEndYear   *int

	Aliases   []string
	URLs      []URLInput
	Tattoos   []BodyModification
	Piercings []BodyModification
	ImageIDs  []string

	// DraftID, for edits, is the [Draft] this came from.
	DraftID *string
}

func (p PerformerDetails) input(mode writeMode) (map[string]any, error) {
	d := newDetails(mode)
	d.name("name", p.Name)
	d.text("disambiguation", p.Disambiguation)
	d.ref("gender", deref(p.Gender))
	d.date("birthdate", p.BirthDate)
	d.date("deathdate", p.DeathDate)
	d.ref("ethnicity", p.Ethnicity)
	d.text("country", p.Country)
	d.ref("eye_color", p.EyeColor)
	d.ref("hair_color", p.HairColor)
	d.number("height", p.Height)
	d.text("cup_size", p.CupSize)
	d.number("band_size", p.BandSize)
	d.number("waist_size", p.WaistSize)
	d.number("hip_size", p.HipSize)
	d.ref("breast_type", p.BreastType)
	d.number("career_start_year", p.CareerStartYear)
	d.number("career_end_year", p.CareerEndYear)
	putList(d, "aliases", p.Aliases)
	d.urls(p.URLs)
	d.bodyMods("tattoos", p.Tattoos)
	d.bodyMods("piercings", p.Piercings)
	d.ids("image_ids", p.ImageIDs)
	d.draft(p.DraftID)
	return d.input()
}

// CreatePerformer adds a performer without an edit, which takes the MODIFY
// role. Name is required.
func (c *Client) CreatePerformer(ctx context.Context, performer PerformerDetails) (*Performer, error) {
	in, err := performer.input(forCreate)
	if err != nil {
		return nil, err
	}
	return mutateRecord[Performer](ctx, c, "performerCreate", "PerformerCreateInput", c.performerFields, in)
}

// UpdatePerformer changes a performer without an edit, which takes the MODIFY
// role. It replaces every list, so all of them must be given.
func (c *Client) UpdatePerformer(ctx context.Context, id string, performer PerformerDetails) (*Performer, error) {
	in, err := performer.input(forUpdate)
	if in, err = withID(id, in, err); err != nil {
		return nil, err
	}
	return mutateRecord[Performer](ctx, c, "performerUpdate", "PerformerUpdateInput", c.performerFields, in)
}

// DeletePerformer removes a performer for good, which takes the MODIFY role.
// An edit with [OpDestroy] only marks it deleted.
func (c *Client) DeletePerformer(ctx context.Context, id string) error {
	return c.destroy(ctx, "performerDestroy", "PerformerDestroyInput", id)
}

// SetPerformerFavorite adds a performer to the user's favorites or takes it off.
func (c *Client) SetPerformerFavorite(ctx context.Context, id string, favorite bool) error {
	return c.favorite(ctx, "favoritePerformer", id, favorite)
}

func (c *Client) favorite(ctx context.Context, root, id string, favorite bool) error {
	if err := notBlank(root, "id", id); err != nil {
		return err
	}
	return do(ctx, c, root, "id: ID!, favorite: Boolean!", map[string]any{"id": id, "favorite": favorite})
}

// StudioDetails is what a studio is given when created, updated or edited. Nil
// leaves a field alone; a pointer to "", or an empty list, clears it. A list
// replaces the whole of the present one.
type StudioDetails struct {
	Name     *string
	ParentID *string

	Aliases  []string
	URLs     []URLInput
	ImageIDs []string
}

func (s StudioDetails) input(mode writeMode) (map[string]any, error) {
	d := newDetails(mode)
	d.name("name", s.Name)
	d.ref("parent_id", s.ParentID)
	putList(d, "aliases", s.Aliases)
	d.urls(s.URLs)
	d.ids("image_ids", s.ImageIDs)
	return d.input()
}

// CreateStudio adds a studio without an edit, which takes the MODIFY role.
// Name is required.
func (c *Client) CreateStudio(ctx context.Context, studio StudioDetails) (*Studio, error) {
	in, err := studio.input(forCreate)
	if err != nil {
		return nil, err
	}
	return mutateRecord[Studio](ctx, c, "studioCreate", "StudioCreateInput", c.studioFields, in)
}

// UpdateStudio changes a studio without an edit, which takes the MODIFY role.
// It replaces every list, so all of them must be given.
func (c *Client) UpdateStudio(ctx context.Context, id string, studio StudioDetails) (*Studio, error) {
	in, err := studio.input(forUpdate)
	if in, err = withID(id, in, err); err != nil {
		return nil, err
	}
	return mutateRecord[Studio](ctx, c, "studioUpdate", "StudioUpdateInput", c.studioFields, in)
}

// DeleteStudio removes a studio for good, which takes the MODIFY role. An edit
// with [OpDestroy] only marks it deleted.
func (c *Client) DeleteStudio(ctx context.Context, id string) error {
	return c.destroy(ctx, "studioDestroy", "StudioDestroyInput", id)
}

// SetStudioFavorite adds a studio to the user's favorites or takes it off.
func (c *Client) SetStudioFavorite(ctx context.Context, id string, favorite bool) error {
	return c.favorite(ctx, "favoriteStudio", id, favorite)
}

// TagDetails is what a tag is given when created, updated or edited. Nil
// leaves a field alone; a pointer to "", or an empty list, clears it. A list
// replaces the whole of the present one.
type TagDetails struct {
	Name        *string
	Description *string
	CategoryID  *string

	Aliases []string
}

func (t TagDetails) input(mode writeMode) (map[string]any, error) {
	d := newDetails(mode)
	d.name("name", t.Name)
	if mode == forUpdate && t.Description == nil {
		d.fail("description is nil, and a direct update would clear it; pass the present one")
	}
	d.text("description", t.Description)
	d.ref("category_id", t.CategoryID)
	putList(d, "aliases", t.Aliases)
	return d.input()
}

// CreateTag adds a tag without an edit, which takes the MODIFY role. Name is
// required.
func (c *Client) CreateTag(ctx context.Context, tag TagDetails) (*Tag, error) {
	in, err := tag.input(forCreate)
	if err != nil {
		return nil, err
	}
	return mutateRecord[Tag](ctx, c, "tagCreate", "TagCreateInput", c.tagFields, in)
}

// UpdateTag changes a tag without an edit, which takes the MODIFY role. It
// replaces the description and the aliases, so both must be given.
func (c *Client) UpdateTag(ctx context.Context, id string, tag TagDetails) (*Tag, error) {
	in, err := tag.input(forUpdate)
	if in, err = withID(id, in, err); err != nil {
		return nil, err
	}
	return mutateRecord[Tag](ctx, c, "tagUpdate", "TagUpdateInput", c.tagFields, in)
}

// DeleteTag removes a tag for good, which takes the MODIFY role. An edit with
// [OpDestroy] only marks it deleted.
func (c *Client) DeleteTag(ctx context.Context, id string) error {
	return c.destroy(ctx, "tagDestroy", "TagDestroyInput", id)
}

// TagCategoryInput is a tag category to create, or the changes to one: empty
// fields are then left alone.
type TagCategoryInput struct {
	Name        string   `json:"name,omitempty"`
	Group       TagGroup `json:"group,omitempty"`
	Description string   `json:"description,omitempty"`
}

// CreateTagCategory adds a tag category; admins only. Name and Group are required.
func (c *Client) CreateTagCategory(ctx context.Context, category TagCategoryInput) (*TagCategory, error) {
	if err := notBlank("tagCategoryCreate", "name", category.Name, "group", string(category.Group)); err != nil {
		return nil, err
	}
	return mutateRecord[TagCategory](ctx, c, "tagCategoryCreate", "TagCategoryCreateInput", tagCategoryFields, category)
}

// UpdateTagCategory changes the fields of a tag category that are set; admins only.
func (c *Client) UpdateTagCategory(ctx context.Context, id string, category TagCategoryInput) (*TagCategory, error) {
	if err := notBlank("tagCategoryUpdate", "id", id); err != nil {
		return nil, err
	}
	return mutateRecord[TagCategory](ctx, c, "tagCategoryUpdate", "TagCategoryUpdateInput", tagCategoryFields, struct {
		ID string `json:"id"`
		TagCategoryInput
	}{id, category})
}

// DeleteTagCategory removes a tag category; admins only.
func (c *Client) DeleteTagCategory(ctx context.Context, id string) error {
	return c.destroy(ctx, "tagCategoryDestroy", "TagCategoryDestroyInput", id)
}
