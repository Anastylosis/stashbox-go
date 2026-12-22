package stashbox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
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
		if json.Unmarshal(body, &req) == nil && !strings.Contains(req.Query, "notAField") {
			if msg := validateRequest(req.Query, req.Variables); msg != "" {
				schemaMu.Lock()
				schemaFailures[req.Query] = msg
				schemaMu.Unlock()
			}
		}
	}
	return t.next.RoundTrip(r)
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
	fields := map[string]reflect.Type{}
	for f := range typ.Fields() {
		fields[f.Tag.Get("json")] = f.Type
	}
	for _, s := range set {
		f := s.(*ast.Field)
		goField, ok := fields[f.Name]
		if !ok {
			t.Errorf("%s.%s is selected but not decoded", path, f.Name)
			continue
		}
		delete(fields, f.Name)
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
	excluded := map[string]string{
		"Scene.edits":        "to come with the edits",
		"Performer.edits":    "to come with the edits",
		"Tag.edits":          "to come with the edits",
		"Performer.scenes":   "FindScenes with PerformerIDs; this one stops at 10",
		"Performer.studios":  "PerformerStudios",
		"Studio.sub_studios": "FindStudios with ParentIDs",
		"Studio.performers":  "FindPerformers with StudioID",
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

// Each set of Go constants names exactly the values of the server's enum.
func TestConstantsMatchTheEnums(t *testing.T) {
	src := sources(t)
	for goType, enum := range map[string]string{
		"SceneSort": "SceneSortEnum", "PerformerSort": "PerformerSortEnum", "StudioSort": "StudioSortEnum", "TagSort": "TagSortEnum",
		"Gender": "GenderFilterEnum", "Algorithm": "FingerprintAlgorithm", "Favorites": "FavoriteFilter", "Direction": "SortDirectionEnum",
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
