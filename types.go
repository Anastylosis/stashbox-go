package stashbox

import "time"

// URL is a link and the site it belongs to.
type URL struct {
	URL  string  `json:"url"`
	Site SiteRef `json:"site"`
}

// SiteRef names a [Site].
type SiteRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Image is a picture on the server.
type Image struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// StudioRef names a [Studio].
type StudioRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TagRef names a [Tag].
type TagRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PerformerRef names a [Performer].
type PerformerRef struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Disambiguation string `json:"disambiguation"`
	Gender         Gender `json:"gender"`
	// Deleted performers stay on the scenes they were credited on.
	Deleted bool `json:"deleted"`
}

const (
	urlFields   = ` url site { id name } `
	imageFields = ` id url width height `
)

// Scene is a stash-box scene. Text is empty and numbers are 0 where the server
// has no value.
type Scene struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Details string `json:"details"`
	// ReleaseDate and ProductionDate are "2020-05-01", "2020-05" or "2020".
	ReleaseDate    string `json:"release_date"`
	ProductionDate string `json:"production_date"`
	URLs           []URL  `json:"urls"`
	// Studio is nil for a scene without one.
	Studio       *SceneStudio  `json:"studio"`
	Tags         []TagRef      `json:"tags"`
	Images       []Image       `json:"images"`
	Performers   []Appearance  `json:"performers"`
	Fingerprints []Fingerprint `json:"fingerprints"`
	// Duration is in seconds.
	Duration int       `json:"duration"`
	Director string    `json:"director"`
	Code     string    `json:"code"`
	Deleted  bool      `json:"deleted"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
}

// SceneStudio is a scene's studio and that studio's parent.
type SceneStudio struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Parent *StudioRef `json:"parent"`
}

// Appearance is a performer in a scene.
type Appearance struct {
	Performer PerformerRef `json:"performer"`
	// As is the name used in this scene, empty when it is the performer's own.
	As string `json:"as"`
}

// Fingerprint is a file hash users have submitted for a scene.
type Fingerprint struct {
	Hash      string    `json:"hash"`
	Algorithm Algorithm `json:"algorithm"`
	// Duration is that of the submitted files, in seconds.
	Duration    int `json:"duration"`
	Submissions int `json:"submissions"`
	// Reports counts the users who say the hash does not belong here.
	Reports       int       `json:"reports"`
	Created       time.Time `json:"created"`
	Updated       time.Time `json:"updated"`
	UserSubmitted bool      `json:"user_submitted"`
	UserReported  bool      `json:"user_reported"`
}

// Algorithm is a fingerprint algorithm.
type Algorithm string

// The fingerprint algorithms. Lookups ignore MD5.
const (
	MD5    Algorithm = "MD5"
	OSHash Algorithm = "OSHASH"
	PHash  Algorithm = "PHASH"
)

// SceneFields is what scene queries select unless [WithSceneFields] says otherwise.
const SceneFields = ` id title details release_date production_date
	urls {` + urlFields + `}
	studio { id name parent { id name } }
	tags { id name }
	images {` + imageFields + `}
	performers { performer { id name disambiguation gender deleted } as }
	fingerprints { hash algorithm duration submissions reports created updated user_submitted user_reported }
	duration director code deleted created updated `

// Performer is a stash-box performer. Text is empty and numbers are 0 where
// the server has no value.
type Performer struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Disambiguation string   `json:"disambiguation"`
	Aliases        []string `json:"aliases"`
	Gender         Gender   `json:"gender"`
	URLs           []URL    `json:"urls"`
	// BirthDate and DeathDate are "2020-05-01", "2020-05" or "2020".
	BirthDate string    `json:"birth_date"`
	DeathDate string    `json:"death_date"`
	Age       int       `json:"age"`
	Ethnicity Ethnicity `json:"ethnicity"`
	Country   string    `json:"country"`
	EyeColor  EyeColor  `json:"eye_color"`
	HairColor HairColor `json:"hair_color"`
	// Height is in centimetres.
	Height          int                `json:"height"`
	CupSize         string             `json:"cup_size"`
	BandSize        int                `json:"band_size"`
	WaistSize       int                `json:"waist_size"`
	HipSize         int                `json:"hip_size"`
	BreastType      BreastType         `json:"breast_type"`
	CareerStartYear int                `json:"career_start_year"`
	CareerEndYear   int                `json:"career_end_year"`
	Tattoos         []BodyModification `json:"tattoos"`
	Piercings       []BodyModification `json:"piercings"`
	Images          []Image            `json:"images"`
	Deleted         bool               `json:"deleted"`
	SceneCount      int                `json:"scene_count"`
	// MergedIDs are the performers merged into this one.
	MergedIDs []string `json:"merged_ids"`
	// MergedIntoID is the performer that replaced this one, if any.
	MergedIntoID string    `json:"merged_into_id"`
	IsFavorite   bool      `json:"is_favorite"`
	Created      time.Time `json:"created"`
	Updated      time.Time `json:"updated"`
}

// BodyModification is a tattoo or a piercing.
type BodyModification struct {
	Location    string `json:"location"`
	Description string `json:"description,omitempty"` // left out, or the server sees a change
}

// Gender is a performer's gender, empty when unknown.
type Gender string

// The genders.
const (
	Male              Gender = "MALE"
	Female            Gender = "FEMALE"
	TransgenderMale   Gender = "TRANSGENDER_MALE"
	TransgenderFemale Gender = "TRANSGENDER_FEMALE"
	Intersex          Gender = "INTERSEX"
	NonBinary         Gender = "NON_BINARY"
	// UnknownGender finds performers without one; for [PerformerFilter] only.
	UnknownGender Gender = "UNKNOWN"
)

// Ethnicity is a performer's ethnicity, empty when unknown.
type Ethnicity string

// The ethnicities.
const (
	EthnicityCaucasian     Ethnicity = "CAUCASIAN"
	EthnicityBlack         Ethnicity = "BLACK"
	EthnicityAsian         Ethnicity = "ASIAN"
	EthnicityIndian        Ethnicity = "INDIAN"
	EthnicityLatin         Ethnicity = "LATIN"
	EthnicityMiddleEastern Ethnicity = "MIDDLE_EASTERN"
	EthnicityMixed         Ethnicity = "MIXED"
	EthnicityOther         Ethnicity = "OTHER"
	// UnknownEthnicity finds performers without one; for [PerformerFilter] only.
	UnknownEthnicity Ethnicity = "UNKNOWN"
)

// EyeColor is the color of a performer's eyes, empty when unknown.
type EyeColor string

// The eye colors.
const (
	EyesBlue  EyeColor = "BLUE"
	EyesBrown EyeColor = "BROWN"
	EyesGrey  EyeColor = "GREY"
	EyesGreen EyeColor = "GREEN"
	EyesHazel EyeColor = "HAZEL"
	EyesRed   EyeColor = "RED"
)

// HairColor is the color of a performer's hair, empty when unknown.
type HairColor string

// The hair colors.
const (
	HairBlonde   HairColor = "BLONDE"
	HairBrunette HairColor = "BRUNETTE"
	HairBlack    HairColor = "BLACK"
	HairRed      HairColor = "RED"
	HairAuburn   HairColor = "AUBURN"
	HairGrey     HairColor = "GREY"
	HairBald     HairColor = "BALD"
	HairVarious  HairColor = "VARIOUS"
	HairWhite    HairColor = "WHITE"
	HairOther    HairColor = "OTHER"
)

// BreastType says whether breasts are natural, empty when unknown.
type BreastType string

// The breast types.
const (
	BreastsNatural       BreastType = "NATURAL"
	BreastsFake          BreastType = "FAKE"
	BreastsNotApplicable BreastType = "NA"
)

// PerformerFields is what performer queries select unless
// [WithPerformerFields] says otherwise.
const PerformerFields = ` id name disambiguation aliases gender
	urls {` + urlFields + `}
	birth_date death_date age ethnicity country eye_color hair_color height
	cup_size band_size waist_size hip_size breast_type career_start_year career_end_year
	tattoos { location description }
	piercings { location description }
	images {` + imageFields + `}
	deleted scene_count merged_ids merged_into_id is_favorite created updated `

// Studio is a stash-box studio.
type Studio struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
	URLs    []URL    `json:"urls"`
	// Parent is nil for a studio without one.
	Parent     *StudioRef `json:"parent"`
	Images     []Image    `json:"images"`
	Deleted    bool       `json:"deleted"`
	IsFavorite bool       `json:"is_favorite"`
	Created    time.Time  `json:"created"`
	Updated    time.Time  `json:"updated"`
}

// StudioFields is what studio queries select unless [WithStudioFields] says
// otherwise.
const StudioFields = ` id name aliases
	urls {` + urlFields + `}
	parent { id name }
	images {` + imageFields + `}
	deleted is_favorite created updated `

// Tag is a stash-box tag.
type Tag struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Aliases     []string `json:"aliases"`
	Deleted     bool     `json:"deleted"`
	// Category is nil for a tag without one.
	Category *TagCategory `json:"category"`
	Created  time.Time    `json:"created"`
	Updated  time.Time    `json:"updated"`
}

// TagCategory groups tags.
type TagCategory struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Group       TagGroup `json:"group"`
	Description string   `json:"description"`
}

// TagGroup is the broad kind of a [TagCategory].
type TagGroup string

// The tag groups.
const (
	TagGroupPeople TagGroup = "PEOPLE"
	TagGroupScene  TagGroup = "SCENE"
	TagGroupAction TagGroup = "ACTION"
)

const tagCategoryFields = ` id name group description `

// TagFields is what tag queries select unless [WithTagFields] says otherwise.
const TagFields = ` id name description aliases deleted
	category {` + tagCategoryFields + `}
	created updated `

// Site is an external site that links point to.
type Site struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	URL         string `json:"url"`
	// Regex picks the canonical part out of a link to this site.
	Regex      string     `json:"regex"`
	ValidTypes []SiteType `json:"valid_types"`
	Icon       string     `json:"icon"`
	// Category is nil for a site without one.
	Category    *SiteCategory `json:"category"`
	Highlighted bool          `json:"highlighted"`
	Created     time.Time     `json:"created"`
	Updated     time.Time     `json:"updated"`
}

// SiteType is a kind of record whose links may use a [Site].
type SiteType string

// The site types.
const (
	SiteForPerformers SiteType = "PERFORMER"
	SiteForScenes     SiteType = "SCENE"
	SiteForStudios    SiteType = "STUDIO"
)

// SiteCategory groups sites.
type SiteCategory struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SortOrder   int    `json:"sort_order"`
}

const (
	siteCategoryFields = ` id name description sort_order `
	siteFields         = ` id name description url regex valid_types icon
	category {` + siteCategoryFields + `}
	highlighted created updated `
)

// SceneRef names a [Scene].
type SceneRef struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

const sceneRefFields = ` id title `
