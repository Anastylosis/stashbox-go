package stashbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Draft is an unfinished submission. Its owner turns it into an edit, on the
// website or with the DraftID of [SceneDetails] or [PerformerDetails].
type Draft struct {
	ID      string    `json:"id"`
	Created time.Time `json:"created"`
	Expires time.Time `json:"expires"`
	// Data is what was submitted.
	Data DraftData `json:"data"`
}

// DraftData is the content of a [Draft]; one of the two is set.
type DraftData struct {
	Scene     *SceneDraft
	Performer *PerformerDraft
}

// UnmarshalJSON picks the field by __typename.
func (d *DraftData) UnmarshalJSON(b []byte) error {
	*d = DraftData{}
	switch t, err := typename(b); t {
	case "SceneDraft":
		return json.Unmarshal(b, &d.Scene)
	case "PerformerDraft":
		return json.Unmarshal(b, &d.Performer)
	default:
		return err
	}
}

// SceneDraft is a submitted scene, as it was sent.
type SceneDraft struct {
	// ID is the scene this updates, empty for a new one.
	ID             string             `json:"id"`
	Title          string             `json:"title"`
	Code           string             `json:"code"`
	Details        string             `json:"details"`
	Director       string             `json:"director"`
	URLs           []string           `json:"urls"`
	ReleaseDate    string             `json:"date"`
	ProductionDate string             `json:"production_date"`
	Studio         *DraftEntity       `json:"studio"`
	Performers     []DraftEntity      `json:"performers"`
	Tags           []DraftEntity      `json:"tags"`
	Image          *Image             `json:"image"`
	Fingerprints   []DraftFingerprint `json:"fingerprints"`
}

// DraftEntity is a record a draft refers to.
type DraftEntity struct {
	// ID is empty when the draft only gave a name.
	ID   string
	Name string
	// Known: the server has this record, and Name is its present name.
	Known bool
}

// UnmarshalJSON reads either a record or a bare name.
func (e *DraftEntity) UnmarshalJSON(b []byte) error {
	var v struct {
		Type     string `json:"__typename"`
		ID       string `json:"id"`
		EntityID string `json:"entity_id"`
		Name     string `json:"name"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*e = DraftEntity{ID: v.ID + v.EntityID, Name: v.Name, Known: v.Type != "DraftEntity"}
	return nil
}

// PerformerDraft is a submitted performer, as it was sent.
type PerformerDraft struct {
	// ID is the performer this updates, empty for a new one.
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Disambiguation  string   `json:"disambiguation"`
	Aliases         string   `json:"aliases"`
	Gender          string   `json:"gender"`
	BirthDate       string   `json:"birthdate"`
	DeathDate       string   `json:"deathdate"`
	URLs            []string `json:"urls"`
	Ethnicity       string   `json:"ethnicity"`
	Country         string   `json:"country"`
	EyeColor        string   `json:"eye_color"`
	HairColor       string   `json:"hair_color"`
	Height          string   `json:"height"`
	Measurements    string   `json:"measurements"`
	BreastType      string   `json:"breast_type"`
	Tattoos         string   `json:"tattoos"`
	Piercings       string   `json:"piercings"`
	CareerStartYear int      `json:"career_start_year"`
	CareerEndYear   int      `json:"career_end_year"`
	Image           *Image   `json:"image"`
}

// draftEntityFields renames the bare name's id, which GraphQL will not merge
// with a record's: only the latter is non-null.
const (
	draftEntityFields = ` __typename ... on DraftEntity { name entity_id: id } `

	sceneDraftFields = ` id title code details director urls date production_date
		studio {` + draftEntityFields + ` ... on Studio { id name } }
		performers {` + draftEntityFields + ` ... on Performer { id name } }
		tags {` + draftEntityFields + ` ... on Tag { id name } }
		image {` + imageFields + `} fingerprints {` + draftFingerprintFields + `} `
	performerDraftFields = ` id name disambiguation aliases gender birthdate deathdate urls ethnicity country
		eye_color hair_color height measurements breast_type tattoos piercings career_start_year career_end_year
		image {` + imageFields + `} `
	draftFields = ` id created expires data { __typename
		... on SceneDraft {` + sceneDraftFields + `}
		... on PerformerDraft {` + performerDraftFields + `} } `
)

// DraftRef points a draft at a record, by id if known and by name.
type DraftRef struct {
	Name string `json:"name"`
	ID   string `json:"id,omitempty"`
}

// SceneDraftInput is a scene to submit as a draft.
type SceneDraftInput struct {
	// ID is the stash-box scene this updates, empty for a new one.
	ID       string
	Title    string
	Code     string
	Details  string
	Director string
	URLs     []string
	// ReleaseDate and ProductionDate are "2020-05-01", "2020-05" or "2020".
	ReleaseDate    string
	ProductionDate string
	// Studio with an id the server does not know makes the draft, and the list
	// of all drafts, unreadable until it is deleted. Leave out an unsure id.
	Studio     *DraftRef
	Performers []DraftRef
	// Tags without an id are looked up by name and alias.
	Tags         []DraftRef
	Fingerprints []FingerprintInput
	// Image is a picture file of at most 10 MiB.
	Image []byte
}

func (s SceneDraftInput) input() (map[string]any, error) {
	d := newDetails(forCreate)
	d.texts(map[string]string{"id": s.ID, "title": s.Title, "code": s.Code, "details": s.Details, "director": s.Director})
	d.date("date", &s.ReleaseDate)
	d.date("production_date", &s.ProductionDate)
	putList(d, "urls", s.URLs)
	if s.Studio != nil {
		d.m["studio"] = s.Studio
		d.refs("studio", []DraftRef{*s.Studio})
	}
	d.refs("performers", s.Performers)
	d.m["performers"] = append([]DraftRef{}, s.Performers...)
	d.refs("tags", s.Tags)
	putList(d, "tags", s.Tags)
	if slices.ContainsFunc(s.Fingerprints, func(f FingerprintInput) bool { return len(f.UserIDs) > 0 }) {
		d.fail("fingerprints: a draft does not keep UserIDs")
	}
	prints, err := fingerprintInputs(append([]FingerprintInput{}, s.Fingerprints...))
	if err != nil {
		d.fail("fingerprints: %w", err)
	}
	d.m["fingerprints"] = prints
	return d.input()
}

func (d *details) texts(fields map[string]string) {
	for name, v := range fields {
		d.text(name, &v)
	}
}

func (d *details) refs(name string, refs []DraftRef) {
	for _, r := range refs {
		if strings.TrimSpace(r.Name) == "" {
			d.fail("%s has an entry without a name", name)
		}
	}
}

// PerformerDraftInput is a performer to submit as a draft. All but the career
// years is free text.
type PerformerDraftInput struct {
	// ID is the stash-box performer this updates, empty for a new one.
	ID string
	// Name is required.
	Name            string
	Disambiguation  string
	Aliases         string
	Gender          string
	BirthDate       string
	DeathDate       string
	URLs            []string
	Ethnicity       string
	Country         string
	EyeColor        string
	HairColor       string
	Height          string
	Measurements    string
	BreastType      string
	Tattoos         string
	Piercings       string
	CareerStartYear int
	CareerEndYear   int
	// Image is a picture file of at most 10 MiB.
	Image []byte
}

func (p PerformerDraftInput) input() (map[string]any, error) {
	d := newDetails(forCreate)
	d.name("name", &p.Name)
	d.texts(map[string]string{"id": p.ID, "disambiguation": p.Disambiguation, "aliases": p.Aliases, "gender": p.Gender,
		"birthdate": p.BirthDate, "deathdate": p.DeathDate, "ethnicity": p.Ethnicity, "country": p.Country, "eye_color": p.EyeColor,
		"hair_color": p.HairColor, "height": p.Height, "measurements": p.Measurements, "breast_type": p.BreastType,
		"tattoos": p.Tattoos, "piercings": p.Piercings})
	putList(d, "urls", p.URLs)
	d.number("career_start_year", &p.CareerStartYear)
	d.number("career_end_year", &p.CareerEndYear)
	return d.input()
}

// SubmitSceneDraft stores a scene as a draft and returns the draft's id. It
// takes the EDIT role.
func (c *Client) SubmitSceneDraft(ctx context.Context, draft SceneDraftInput) (id string, err error) {
	in, err := draft.input()
	if err != nil {
		return "", err
	}
	return c.submitDraft(ctx, "submitSceneDraft", "SceneDraftInput", in, draft.Image)
}

// SubmitPerformerDraft stores a performer as a draft and returns the draft's
// id. It takes the EDIT role.
func (c *Client) SubmitPerformerDraft(ctx context.Context, draft PerformerDraftInput) (id string, err error) {
	in, err := draft.input()
	if err != nil {
		return "", err
	}
	return c.submitDraft(ctx, "submitPerformerDraft", "PerformerDraftInput", in, draft.Image)
}

func (c *Client) submitDraft(ctx context.Context, root, inputType string, in map[string]any, image []byte) (string, error) {
	r, err := uploadInput[*struct {
		ID string `json:"id"`
	}](ctx, c, root, inputType, ` id `, in, "image", image)
	if err != nil {
		return "", err
	}
	if r == nil || r.ID == "" {
		return "", fmt.Errorf("stashbox: %s: the server returned no id", root)
	}
	return r.ID, nil
}

// FindDraft returns one of the user's drafts. Another user's is not found.
func (c *Client) FindDraft(ctx context.Context, id string) (draft *Draft, found bool, err error) {
	return findOne[Draft](ctx, c, "findDraft", "id", "ID", draftFields, id)
}

// FindDrafts returns all of the user's drafts.
func (c *Client) FindDrafts(ctx context.Context) ([]Draft, error) {
	return result[[]Draft](ctx, c, "findDrafts", `{ findDrafts {`+draftFields+`} }`, nil, "findDrafts")
}

// DeleteDraft removes one of the user's drafts.
func (c *Client) DeleteDraft(ctx context.Context, id string) error {
	if err := notBlank("destroyDraft", "id", id); err != nil {
		return err
	}
	return do(ctx, c, "destroyDraft", "id: ID!", map[string]any{"id": id})
}

// ExistingSceneQuery describes a scene that may already be on the server.
type ExistingSceneQuery struct {
	// Title and StudioID count only together.
	Title        string
	StudioID     string
	Fingerprints []Hash
}

// FindExistingScenes returns the scenes and the pending edits with the same
// title and studio or with any of the fingerprints. The edits include changes to
// existing records, so check their Operation; there the title's case counts.
func (c *Client) FindExistingScenes(ctx context.Context, query ExistingSceneQuery) ([]Scene, []Edit, error) {
	const root = "queryExistingScene"
	if (query.Title == "") != (query.StudioID == "") {
		return nil, nil, fmt.Errorf("stashbox: %s: Title and StudioID count only together", root)
	}
	if query.Title == "" && len(query.Fingerprints) == 0 {
		return nil, nil, fmt.Errorf("stashbox: %s: nothing to look for", root)
	}
	prints := []map[string]any{}
	for _, h := range query.Fingerprints {
		if err := h.check(); err != nil {
			return nil, nil, fmt.Errorf("stashbox: %s: %w", root, err)
		}
		prints = append(prints, map[string]any{"algorithm": h.Algorithm, "hash": h.Value, "duration": 0})
	}
	in := map[string]any{"fingerprints": prints}
	if query.Title != "" {
		in["title"], in["studio_id"] = query.Title, query.StudioID
	}
	r, err := result[struct {
		Scenes []Scene `json:"scenes"`
		Edits  []Edit  `json:"edits"`
	}](ctx, c, root, `query($input: QueryExistingSceneInput!) { `+root+`(input: $input) { scenes {`+c.sceneFields+`} edits {`+editFields+`} } }`,
		map[string]any{"input": in}, root)
	return r.Scenes, r.Edits, err
}

// ExistingPerformerQuery describes a performer that may already be on the server.
type ExistingPerformerQuery struct {
	// Name and Disambiguation must both match, an empty one included. Pending
	// edits are matched by name alone.
	Name           string
	Disambiguation string
	URLs           []string
}

// FindExistingPerformers returns the performers and the pending edits with the
// same name or with any of the links. Deleted performers are among them. The
// edits include changes to existing records, so check their Operation; there the
// name's case counts.
func (c *Client) FindExistingPerformers(ctx context.Context, query ExistingPerformerQuery) ([]Performer, []Edit, error) {
	const root = "queryExistingPerformer"
	if query.Name == "" && len(query.URLs) == 0 {
		return nil, nil, errors.New("stashbox: " + root + ": nothing to look for")
	}
	in := map[string]any{"urls": append([]string{}, query.URLs...)}
	if query.Name != "" {
		in["name"] = query.Name
	}
	if query.Disambiguation != "" {
		in["disambiguation"] = query.Disambiguation
	}
	r, err := result[struct {
		Performers []Performer `json:"performers"`
		Edits      []Edit      `json:"edits"`
	}](ctx, c, root, `query($input: QueryExistingPerformerInput!) { `+root+`(input: $input) { performers {`+c.performerFields+`} edits {`+editFields+`} } }`,
		map[string]any{"input": in}, root)
	return r.Performers, r.Edits, err
}
