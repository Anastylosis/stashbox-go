package stashbox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/validator"
)

// See docs/testing.md: every request a test sends is checked against the
// schema of the stash-box release this module targets.

const targetSchema = "testdata/schema/" + TestedStashBoxVersion

var (
	schema         *ast.Schema
	schemaMu       sync.Mutex
	schemaFailures = map[string]string{}
)

func TestMain(m *testing.M) {
	var err error
	if schema, err = loadSchema(targetSchema); err != nil {
		fmt.Fprintln(os.Stderr, "loading schema:", err)
		os.Exit(2)
	}
	http.DefaultTransport = schemaCheckingTransport{next: http.DefaultTransport}
	code := m.Run()
	for _, q := range slices.Sorted(maps.Keys(schemaFailures)) {
		fmt.Fprintf(os.Stderr, "\nnot valid against %s: %s\n%s\n", targetSchema, schemaFailures[q], q)
		code = 1
	}
	os.Exit(code)
}

func loadSchema(dir string) (*ast.Schema, error) {
	var sources []*ast.Source
	err := filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".graphql" {
			return err
		}
		b, err := os.ReadFile(path)
		// stash-box spells some defaults False, which GraphQL does not allow.
		input := strings.ReplaceAll(string(b), "= False", "= false")
		sources = append(sources, &ast.Source{Name: path, Input: input})
		return err
	})
	if err != nil {
		return nil, err
	}
	return gqlparser.LoadSchema(sources...)
}

type schemaCheckingTransport struct{ next http.RoundTripper }

func (t schemaCheckingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		_ = r.Body.Close()
		r.Body = io.NopCloser(bytes.NewReader(body))
		var req graphqlRequest
		if json.Unmarshal(operations(r.Header.Get("Content-Type"), body), &req) == nil && !strings.Contains(req.Query, "notAField") {
			if msg := validateRequest(req.Query, req.Variables); msg != "" {
				schemaMu.Lock()
				schemaFailures[req.Query] = msg
				schemaMu.Unlock()
			}
		}
	}
	return t.next.RoundTrip(r)
}

// operations is the GraphQL request in body, taken out of an upload if need be.
func operations(contentType string, body []byte) []byte {
	kind, params, _ := mime.ParseMediaType(contentType)
	if kind != "multipart/form-data" {
		return body
	}
	form, err := multipart.NewReader(bytes.NewReader(body), params["boundary"]).ReadForm(1 << 20)
	if err != nil {
		return nil
	}
	return []byte(form.Value["operations"][0])
}

func validateRequest(query string, vars map[string]any) string {
	doc, errs := gqlparser.LoadQueryWithRules(schema, query, nil)
	if len(errs) > 0 {
		return errs.Error()
	}
	for _, op := range doc.Operations {
		if _, err := validator.VariableValues(schema, op, vars); err != nil {
			return err.Error()
		}
	}
	return ""
}

func TestSchemaCheckCatchesMistakes(t *testing.T) {
	if validateRequest(`{ version { version nonsense } }`, nil) == "" {
		t.Error("an unknown field validated")
	}
	if validateRequest(`query($i: TagQueryInput!) { queryTags(input: $i) { count } }`, map[string]any{"i": map[string]any{"nonsense": 1}}) == "" {
		t.Error("an unknown input field validated")
	}
	if msg := validateRequest(`{ version { version } }`, nil); msg != "" {
		t.Errorf("a valid query failed: %s", msg)
	}
}

func deprecated(f *ast.FieldDefinition) bool { return f.Directives.ForName("deprecated") != nil }

// Every field a selection asks for lands in its Go type at every depth, and
// the Go type names nothing the selection leaves out.
func TestSelectionsMatchTheirTypes(t *testing.T) {
	for _, c := range selections {
		checkSelection(t, c.typ, parseSelection(t, c.typ, c.selection), c.goType)
	}
}

var selections = []struct {
	typ, selection string
	goType         reflect.Type
}{
	{"Scene", SceneFields, reflect.TypeFor[Scene]()},
	{"Performer", PerformerFields, reflect.TypeFor[Performer]()},
	{"Studio", StudioFields, reflect.TypeFor[Studio]()},
	{"Tag", TagFields, reflect.TypeFor[Tag]()},
	{"Site", siteFields, reflect.TypeFor[Site]()},
	{"Version", versionFields, reflect.TypeFor[Version]()},
	{"StashBoxConfig", configFields, reflect.TypeFor[Config]()},
	{"Edit", editFields, reflect.TypeFor[Edit]()},
	{"EditComment", editCommentFields, reflect.TypeFor[EditComment]()},
	{"SceneEdit", sceneEditFields, reflect.TypeFor[SceneEdit]()},
	{"PerformerEdit", performerEditFields, reflect.TypeFor[PerformerEdit]()},
	{"StudioEdit", studioEditFields, reflect.TypeFor[StudioEdit]()},
	{"TagEdit", tagEditFields, reflect.TypeFor[TagEdit]()},
	{"Draft", draftFields, reflect.TypeFor[Draft]()},
	{"SceneDraft", sceneDraftFields, reflect.TypeFor[SceneDraft]()},
	{"PerformerDraft", performerDraftFields, reflect.TypeFor[PerformerDraft]()},
	{"User", accountFields, reflect.TypeFor[Account]()},
	{"Notification", notificationFields, reflect.TypeFor[Notification]()},
	{"UnreadNotificationCount", unreadFields, reflect.TypeFor[UnreadCount]()},
	{"ModAudit", auditFields, reflect.TypeFor[Audit]()},
	{"FingerprintClustersResult", clusterFields, reflect.TypeFor[Clusters]()},
	{"FingerprintSubmissionResult", submissionFields, reflect.TypeFor[SubmissionResult]()},
	{"SiteFavicon", faviconFields, reflect.TypeFor[Favicon]()},
}

// unions are the types decoded by __typename into one Go type per member.
var unions = map[reflect.Type]map[string]reflect.Type{
	reflect.TypeFor[EditDetails](): {"SceneEdit": reflect.TypeFor[SceneEdit](), "PerformerEdit": reflect.TypeFor[PerformerEdit](),
		"StudioEdit": reflect.TypeFor[StudioEdit](), "TagEdit": reflect.TypeFor[TagEdit]()},
	reflect.TypeFor[DraftData](): {"SceneDraft": reflect.TypeFor[SceneDraft](), "PerformerDraft": reflect.TypeFor[PerformerDraft]()},
}

// flatten merges the fragments of a union into one list of fields.
func flatten(set ast.SelectionSet) []*ast.Field {
	var out []*ast.Field
	seen := map[string]bool{}
	for _, s := range set {
		fields := []*ast.Field{}
		switch s := s.(type) {
		case *ast.Field:
			fields = append(fields, s)
		case *ast.InlineFragment:
			fields = flatten(s.SelectionSet)
		}
		for _, f := range fields {
			if !seen[f.Alias] {
				seen[f.Alias] = true
				out = append(out, f)
			}
		}
	}
	return out
}

func jsonFields(typ reflect.Type) map[string]reflect.Type {
	fields := map[string]reflect.Type{}
	for f := range typ.Fields() {
		if f.Anonymous {
			maps.Copy(fields, jsonFields(f.Type))
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		fields[name] = f.Type
	}
	return fields
}

func parseSelection(t *testing.T, typ, selection string) ast.SelectionSet {
	t.Helper()
	doc, err := parser.ParseQuery(&ast.Source{Input: "fragment f on " + typ + " {" + selection + "}"})
	if err != nil {
		t.Fatalf("%s: %v", typ, err)
	}
	return doc.Fragments[0].SelectionSet
}

func checkSelection(t *testing.T, path string, set ast.SelectionSet, typ reflect.Type) {
	t.Helper()
	for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice {
		typ = typ.Elem()
	}
	if typ == reflect.TypeFor[DraftEntity]() {
		return // decoded by hand; see TestDrafts
	}
	if members, ok := unions[typ]; ok {
		for _, s := range set {
			if f, ok := s.(*ast.InlineFragment); ok {
				checkSelection(t, path+"."+f.TypeCondition, f.SelectionSet, members[f.TypeCondition])
			}
		}
		return
	}
	fields := jsonFields(typ)
	for _, f := range flatten(set) {
		goField, ok := fields[f.Alias]
		if !ok {
			t.Errorf("%s.%s is selected but not decoded", path, f.Name)
			continue
		}
		delete(fields, f.Alias)
		if len(f.SelectionSet) > 0 {
			checkSelection(t, path+"."+f.Name, f.SelectionSet, goField)
		}
	}
	for name := range fields {
		t.Errorf("%s.%s is in the Go type but not selected", path, name)
	}
}

// Every non-deprecated field of each object type is selected, or left out for
// the reason given.
func TestSelectionsCoverTheSchema(t *testing.T) {
	const (
		byTarget = "FindEdits with TargetID"
		whole    = "the record's present list with the additions and removals applied"
	)
	excluded := map[string]string{
		"SceneEdit.urls":          whole,
		"SceneEdit.performers":    whole,
		"SceneEdit.tags":          whole,
		"SceneEdit.images":        whole,
		"SceneEdit.fingerprints":  whole,
		"PerformerEdit.aliases":   whole,
		"PerformerEdit.urls":      whole,
		"PerformerEdit.images":    whole,
		"PerformerEdit.tattoos":   whole,
		"PerformerEdit.piercings": whole,
		"StudioEdit.urls":         whole,
		"StudioEdit.images":       whole,
		"TagEdit.aliases":         whole,
		"EditComment.edit":        "the edit it is read from; notifications select it",
		"User.api_key":            "a secret nobody should fetch by accident; RegenerateAPIKey returns one",
		"Scene.edits":             byTarget,
		"Performer.edits":         byTarget,
		"Tag.edits":               byTarget,
		"Performer.scenes":        "FindScenes with PerformerIDs; this one stops at 10",
		"Performer.studios":       "PerformerStudios",
		"Studio.sub_studios":      "FindStudios with ParentIDs",
		"Studio.performers":       "FindPerformers with StudioID",
	}
	for _, c := range selections {
		chosen := map[string]bool{}
		for _, s := range parseSelection(t, c.typ, c.selection) {
			chosen[s.(*ast.Field).Name] = true
		}
		for _, f := range schema.Types[c.typ].Fields {
			if name := c.typ + "." + f.Name; !deprecated(f) && !chosen[f.Name] && excluded[name] == "" {
				t.Errorf("%s is neither selected nor excluded with a reason", name)
			}
		}
	}
}

// Every filter of each query can be set, or is left out for the reason given.
func TestFiltersCoverTheSchema(t *testing.T) {
	const ignored = "stash-box accepts and ignores it"
	excluded := map[string]string{
		"SceneQueryInput.production_date":       ignored,
		"SceneQueryInput.alias":                 ignored,
		"PerformerQueryInput.alias":             ignored,
		"PerformerQueryInput.eye_color":         ignored,
		"PerformerQueryInput.hair_color":        ignored,
		"PerformerQueryInput.height":            ignored,
		"PerformerQueryInput.cup_size":          ignored,
		"PerformerQueryInput.band_size":         ignored,
		"PerformerQueryInput.waist_size":        ignored,
		"PerformerQueryInput.hip_size":          ignored,
		"PerformerQueryInput.breast_type":       ignored,
		"PerformerQueryInput.career_start_year": ignored,
		"PerformerQueryInput.career_end_year":   ignored,
		"PerformerQueryInput.tattoos":           ignored,
		"PerformerQueryInput.piercings":         ignored,
		"TagQueryInput.text":                    ignored,
		"EditQueryInput.vote_count":             ignored,
	}
	yes := true
	ids := &IDFilter{IDs: []string{"a"}}
	str, num, date := &StringFilter{Value: "x"}, &IntFilter{Value: 1}, &DateFilter{Value: "2020"}
	for _, c := range []struct {
		typ    string
		filter interface {
			input() (map[string]any, error)
		}
	}{
		{"SceneQueryInput", SceneFilter{Title: "x", URL: "x", Code: str, ReleaseDate: date, StudioIDs: ids, NetworkID: "x", TagIDs: ids,
			PerformerIDs: ids, Fingerprints: []string{"a"}, Favorites: FavoriteAny, SubmittedByMe: true, Sort: SceneByTitle, Direction: Ascending}},
		{"PerformerQueryInput", PerformerFilter{Name: "x", NameOrDisambiguation: "x", Disambiguation: str, URL: "x", Gender: Male, BirthDate: date,
			DeathDate: date, BirthYear: num, Age: num, Ethnicity: "ASIAN", Country: str, IsFavorite: &yes, PerformedWith: "x", StudioID: "x",
			Sort: PerformerByName, Direction: Ascending}},
		{"StudioQueryInput", StudioFilter{Name: "x", AnyName: "x", URL: "x", ParentIDs: ids, HasParent: &yes, IsFavorite: &yes, Sort: StudioByName, Direction: Ascending}},
		{"EditQueryInput", EditFilter{UserID: "x", Status: EditPending, Operation: OpCreate, Applied: &yes, TargetType: TargetScene, TargetID: "x",
			Favorites: true, MyVote: NotVoted, Bot: &yes, NotMine: true, Sort: EditByClosed, Direction: Ascending}},
		{"TagQueryInput", TagFilter{Name: "x", NameOrAlias: "x", CategoryID: "x", Sort: TagByName, Direction: Ascending}},
	} {
		in, err := c.filter.input()
		if err != nil {
			t.Fatalf("%s: %v", c.typ, err)
		}
		in["page"], in["per_page"] = 1, 1
		for _, f := range schema.Types[c.typ].Fields {
			_, sent := in[f.Name]
			if name := c.typ + "." + f.Name; !sent && f.Directives.ForName("deprecated") == nil && excluded[name] == "" {
				t.Errorf("%s cannot be set", name)
			}
		}
	}
}

// The sort sent when a filter names none is the server's own default.
func TestDefaultSorts(t *testing.T) {
	for typ, filter := range map[string]interface {
		input() (map[string]any, error)
	}{"SceneQueryInput": SceneFilter{}, "PerformerQueryInput": PerformerFilter{}, "StudioQueryInput": StudioFilter{},
		"TagQueryInput": TagFilter{}, "EditQueryInput": EditFilter{}} {
		in, _ := filter.input()
		for _, name := range []string{"sort", "direction"} {
			if want := schema.Types[typ].Fields.ForName(name).DefaultValue.Raw; fmt.Sprint(in[name]) != want {
				t.Errorf("%s.%s is %v, the server's default is %s", typ, name, in[name], want)
			}
		}
	}
}

// Every type of a notification is told apart.
func TestNotificationKindsMatchTheUnion(t *testing.T) {
	union := schema.Types["NotificationData"].Types
	for _, name := range union {
		if notificationKinds[name] == "" {
			t.Errorf("%s is not known", name)
		}
	}
	if len(union) != len(notificationKinds) {
		t.Errorf("%d kinds, the server has %d", len(notificationKinds), len(union))
	}
}

// Each set of Go constants names exactly the values of the server's enum.
func TestConstantsMatchTheEnums(t *testing.T) {
	src := sources(t)
	for goType, enum := range map[string]string{
		"SceneSort": "SceneSortEnum", "PerformerSort": "PerformerSortEnum", "StudioSort": "StudioSortEnum", "TagSort": "TagSortEnum",
		"Gender": "GenderFilterEnum", "Algorithm": "FingerprintAlgorithm", "Favorites": "FavoriteFilter", "Direction": "SortDirectionEnum",
		"Operation": "OperationEnum", "EditStatus": "VoteStatusEnum", "TargetType": "TargetTypeEnum", "Vote": "VoteTypeEnum",
		"EditSort": "EditSortEnum", "MyVote": "UserVotedFilterEnum", "Claim": "FingerprintSubmissionType", "EmailChange": "UserChangeEmailStatus",
		"AuditAction": "ModAuditActionEnum", "NotificationType": "NotificationEnum", "NotificationLevel": "NotificationLevel",
		"Ethnicity": "EthnicityFilterEnum", "EyeColor": "EyeColorEnum", "HairColor": "HairColorEnum", "BreastType": "BreastTypeEnum",
		"TagGroup": "TagGroupEnum", "SiteType": "ValidSiteTypeEnum", "Role": "RoleEnum",
	} {
		var got, want []string
		for _, m := range regexp.MustCompile(`(?m)^\s+\w+\s+`+goType+`\s+= "(\w+)"`).FindAllStringSubmatch(src, -1) {
			got = append(got, m[1])
		}
		for _, v := range schema.Types[enum].EnumValues {
			want = append(want, v.Name)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s has %v, %s has %v", goType, got, enum, want)
		}
	}
}

// sources is the module's own code, without tests and comment lines.
func sources(t *testing.T) string {
	t.Helper()
	files, _ := filepath.Glob("*.go")
	var src strings.Builder
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(b)) {
			if !strings.HasPrefix(strings.TrimSpace(line), "//") {
				src.WriteString(line)
			}
		}
	}
	return src.String()
}

// The README's coverage sentence matches the root fields the code names.
func TestREADMECoverageIsCurrent(t *testing.T) {
	src := sources(t)
	count := func(def *ast.Definition) (wrapped, total int) {
		for _, f := range def.Fields {
			if deprecated(f) || strings.HasPrefix(f.Name, "__") {
				continue
			}
			total++
			if regexp.MustCompile(`"` + f.Name + `"`).MatchString(src) {
				wrapped++
			}
		}
		return
	}
	qw, qt := count(schema.Query)
	mw, mt := count(schema.Mutation)
	want := fmt.Sprintf("**%d of stash-box's %d queries and %d of its %d mutations**", qw, qt, mw, mt)
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), want) {
		t.Errorf("README.md should say %s", want)
	}
}
