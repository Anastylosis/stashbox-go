package stashbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// stub answers every request with the bodies in turn, repeating the last, and
// records what was asked.
type stub struct {
	*Client
	asked []graphqlRequest
}

func newStub(t *testing.T, bodies ...string) *stub {
	t.Helper()
	s := &stub{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req graphqlRequest
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(operations(r.Header.Get("Content-Type"), body), &req); err != nil {
			t.Errorf("request body: %v", err)
		}
		s.asked = append(s.asked, req)
		_, _ = io.WriteString(w, bodies[min(len(s.asked), len(bodies))-1])
	}))
	t.Cleanup(srv.Close)
	s.Client = NewClient(srv.URL)
	return s
}

func (s *stub) vars(t *testing.T) string {
	t.Helper()
	if len(s.asked) == 0 {
		t.Fatal("nothing was sent")
	}
	b, _ := json.Marshal(s.asked[len(s.asked)-1].Variables)
	return string(b)
}

func TestEndpoint(t *testing.T) {
	for _, in := range []string{"https://box.test", "https://box.test/", "https://box.test/graphql", "https://box.test/graphql/"} {
		if got := NewClient(in).Endpoint(); got != "https://box.test/graphql" {
			t.Errorf("%s → %s", in, got)
		}
	}
}

func TestStatusErrors(t *testing.T) {
	for _, c := range []struct {
		status    int
		body      string
		is        error
		retryable bool
	}{
		{401, "", ErrUnauthorized, false},
		{403, "blocked", ErrForbidden, false},
		{429, "slow down", ErrRateLimited, true},
		{429, `{"errors":[{"message":"slow down"}]}`, ErrRateLimited, true},
		{502, "", nil, true},
		{503, "", nil, true},
		{504, "", nil, true},
		{500, "", nil, false},
		{200, `{"errors":[{"message":"not authorized","path":["findScene"]}],"data":{"findScene":null}}`, ErrForbidden, false},
		{200, `{"errors":[{"message":"other"}],"data":null}`, nil, false},
		{422, `{"errors":[{"message":"Cannot query field"}],"data":null}`, nil, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(c.status)
			_, _ = io.WriteString(w, c.body)
		}))
		_, _, err := NewClient(srv.URL).FindScene(context.Background(), "1")
		srv.Close()
		if err == nil {
			t.Errorf("%d %s: no error", c.status, c.body)
			continue
		}
		for _, s := range []error{ErrUnauthorized, ErrForbidden, ErrRateLimited} {
			if errors.Is(err, s) != (c.is != nil && errors.Is(s, c.is)) {
				t.Errorf("%d: errors.Is(%v, %v) = %v", c.status, err, s, errors.Is(err, s))
			}
		}
		if IsRetryable(err) != c.retryable {
			t.Errorf("%d: retryable = %v", c.status, !c.retryable)
		}
		var h *HTTPError
		if errors.As(err, &h) && h.RetryAfter != 7*time.Second {
			t.Errorf("%d: RetryAfter = %v", c.status, h.RetryAfter)
		}
		var a *APIError
		if errors.As(err, &a) && a.RetryAfter != 7*time.Second {
			t.Errorf("%d: RetryAfter = %v", c.status, a.RetryAfter)
		}
	}
	if IsRetryable(nil) || IsRetryable(context.Canceled) || !IsRetryable(context.DeadlineExceeded) || !IsRetryable(os.ErrDeadlineExceeded) {
		t.Error("IsRetryable on nil, a context error or a network timeout")
	}
}

// A redirect may not carry the key to another host or turn the POST into a GET.
func TestRedirects(t *testing.T) {
	var leaked atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { leaked.Store(true) }))
	defer other.Close()
	for _, c := range []struct {
		status int
		to     string
		ok     bool
	}{{307, other.URL + "/graphql", false}, {302, "/moved", false}, {308, "/moved", true}} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/moved" {
				_, _ = io.WriteString(w, `{"data":{"version":{"version":"v1"}}}`)
				return
			}
			http.Redirect(w, r, c.to, c.status)
		}))
		_, err := NewClient(srv.URL, WithAPIKey("secret")).Version(context.Background())
		srv.Close()
		if (err == nil) != c.ok {
			t.Errorf("%d to %s: %v", c.status, c.to, err)
		}
		if !c.ok && !errors.Is(err, ErrRedirect) {
			t.Errorf("%d to %s: not an ErrRedirect: %v", c.status, c.to, err)
		}
	}
	if leaked.Load() {
		t.Error("the request reached another host")
	}
}

// A caller's client that hands redirects back gets the same error.
func TestRedirectHandedBack(t *testing.T) {
	srv := httptest.NewServer(http.RedirectHandler("/moved", http.StatusTemporaryRedirect))
	defer srv.Close()
	hc := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if _, err := NewClient(srv.URL, WithHTTPClient(hc)).Version(context.Background()); !errors.Is(err, ErrRedirect) {
		t.Errorf("err = %v", err)
	}
}

// The key is scrubbed from every part of a GraphQL error.
func TestErrorDetailsHideTheKey(t *testing.T) {
	s := newStub(t, `{"errors":[{"message":"bad s3cret","path":["a","s3cret",1],"extensions":{"x":{"y":["s3cret"]}}}]}`)
	WithAPIKey("s3cret")(s.Client)
	_, err := s.Version(context.Background())
	var a *APIError
	if !errors.As(err, &a) || a.Errors[0].Extensions == nil || strings.Contains(fmt.Sprintf("%v %+v", err, a.Errors), "s3cret") {
		t.Errorf("%v %+v", err, a)
	}
}

// Over https the key may not fall back to cleartext, and an upgrade to https
// must stay on the host.
func TestRedirectSchemes(t *testing.T) {
	var got []string
	next := ""
	hc := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		got = append(got, r.URL.String()+" "+r.Header.Get("ApiKey"))
		w := httptest.NewRecorder()
		if next != "" {
			http.Redirect(w, r, next, http.StatusPermanentRedirect)
			next = ""
		} else {
			_, _ = io.WriteString(w, `{"data":{"version":{"version":"v1"}}}`)
		}
		return w.Result(), nil
	})}
	for _, c := range []struct {
		from, to string
		ok       bool
	}{
		{"https://a.test", "http://a.test/graphql", false},
		{"http://a.test", "https://b.test/graphql", false},
		{"http://a.test", "https://a.test/graphql", true},
	} {
		got, next = nil, c.to
		_, err := NewClient(c.from, WithAPIKey("secret"), WithHTTPClient(hc)).Version(context.Background())
		want := []string{c.from + "/graphql secret"}
		if c.ok {
			want = append(want, c.to+" secret")
		}
		if (err == nil) != c.ok || !c.ok && !errors.Is(err, ErrRedirect) || !reflect.DeepEqual(got, want) {
			t.Errorf("%s to %s: %v, asked %q", c.from, c.to, err, got)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestErrorDetails(t *testing.T) {
	if d := retryAfter(time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)); d < 59*time.Minute || d > time.Hour {
		t.Errorf("a date an hour away gives %v", d)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, "a%2Fb "+strings.Repeat("x", 10*maxErrorBody))
	}))
	defer srv.Close()
	_, err := NewClient(srv.URL, WithAPIKey("a/b")).Version(context.Background())
	var h *HTTPError
	if !errors.As(err, &h) || len(h.Body) != maxErrorBody || strings.Contains(h.Body, "a%2Fb") {
		t.Errorf("err = %.80v", err)
	}
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	defer slow.Close()
	_, err = NewClient(slow.URL, WithHTTPClient(&http.Client{Timeout: 20 * time.Millisecond})).Version(context.Background())
	if !IsRetryable(err) {
		t.Errorf("a timeout is not retryable: %v", err)
	}
}

func TestUserAgent(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.UserAgent()
		_, _ = io.WriteString(w, `{"data":{"me":null}}`)
	}))
	defer srv.Close()
	if _, err := NewClient(srv.URL, WithUserAgent("example/1.2")).Me(context.Background()); err == nil {
		t.Error("no user and no error")
	}
	if got != "example/1.2" {
		t.Errorf("User-Agent = %q", got)
	}
}

func TestResponseCap(t *testing.T) {
	s := newStub(t, `{"data":{"version":{"version":"`+strings.Repeat("x", 100)+`"}}}`)
	WithMaxResponseBytes(50)(s.Client)
	if _, err := s.Version(context.Background()); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Errorf("err = %v", err)
	}
}

// Every method, found by reflection, reports a broken server and keeps the
// API key out of the error.
func TestSweepOfEveryMethod(t *testing.T) {
	const key = "sweep-secret"
	broken := map[string]func(http.ResponseWriter){
		"graphql error": func(w http.ResponseWriter) { _, _ = io.WriteString(w, `{"errors":[{"message":"no `+key+`"}]}`) },
		"http 500":      func(w http.ResponseWriter) { http.Error(w, "broke on "+key, http.StatusInternalServerError) },
		"http 401":      func(w http.ResponseWriter) { http.Error(w, "bad "+key, http.StatusUnauthorized) },
		"not json":      func(w http.ResponseWriter) { _, _ = io.WriteString(w, "<html>"+key) },
		"no data":       func(w http.ResponseWriter) { _, _ = io.WriteString(w, `{}`) },
		"empty data":    func(w http.ResponseWriter) { _, _ = io.WriteString(w, `{"data":{}}`) },
	}
	args := map[reflect.Type]any{
		reflect.TypeFor[string]():          "1",
		reflect.TypeFor[int]():             1,
		reflect.TypeFor[[]string]():        []string{"1"},
		reflect.TypeFor[[][]Hash]():        [][]Hash{{{OSHash, "a"}}},
		reflect.TypeFor[PerformerSearch](): PerformerSearch{Term: "x"},
		reflect.TypeFor[SceneSearch]():     SceneSearch{Term: "x"},
		reflect.TypeFor[StudioSearch]():    StudioSearch{Term: "x"},
		reflect.TypeFor[TagSearch]():       TagSearch{Term: "x"},
		reflect.TypeFor[map[string]any]():  map[string]any(nil),

		reflect.TypeFor[[]Hash]():                  []Hash{{OSHash, "a"}},
		reflect.TypeFor[FingerprintInput]():        FingerprintInput{Hash: Hash{OSHash, "a"}, Duration: 1},
		reflect.TypeFor[[]FingerprintSubmission](): []FingerprintSubmission{{SceneID: "1", Hash: Hash{OSHash, "a"}, Duration: 1}},
		reflect.TypeFor[SceneDetails]():            fullScene(),
		reflect.TypeFor[PerformerDetails]():        fullPerformer(),
		reflect.TypeFor[StudioDetails]():           fullStudio(),
		reflect.TypeFor[TagDetails]():              fullTag(),
		reflect.TypeFor[EditRequest]():             EditRequest{Operation: OpModify, TargetID: "1"},
		reflect.TypeFor[*SceneDetails]():           &SceneDetails{Title: new("x")},
		reflect.TypeFor[*PerformerDetails]():       &PerformerDetails{Name: new("x")},
		reflect.TypeFor[*StudioDetails]():          &StudioDetails{Name: new("x")},
		reflect.TypeFor[*TagDetails]():             &TagDetails{Name: new("x")},
		reflect.TypeFor[Vote]():                    VoteAccept,
		reflect.TypeFor[EditAmendment]():           EditAmendment{Reason: "x", Fields: []string{"title"}},
		reflect.TypeFor[PerformerDraftInput]():     PerformerDraftInput{Name: "x"},
		reflect.TypeFor[ExistingSceneQuery]():      ExistingSceneQuery{Fingerprints: []Hash{{OSHash, "a"}}},
		reflect.TypeFor[ExistingPerformerQuery]():  ExistingPerformerQuery{Name: "x"},
		reflect.TypeFor[ImageInput]():              ImageInput{File: []byte("picture")},
		reflect.TypeFor[SiteInput]():               SiteInput{Name: "x", ValidTypes: []SiteType{SiteForScenes}},
		reflect.TypeFor[SiteCategoryInput]():       SiteCategoryInput{Name: "x"},
		reflect.TypeFor[TagCategoryInput]():        TagCategoryInput{Name: "x", Group: TagGroupScene},
		reflect.TypeFor[NewAccount]():              NewAccount{Name: "x", Email: "x@rig.test", Password: "x", Roles: []Role{RoleRead}},
		reflect.TypeFor[AccountUpdate]():           AccountUpdate{Roles: []Role{RoleRead}},
		reflect.TypeFor[Notification]():            Notification{Data: NotificationData{Kind: "UpdatedEdit", Edit: &EditRef{ID: "1"}}},
	}
	typ := reflect.TypeFor[*Client]()
	for m := range typ.Methods() {
		if m.Name == "Endpoint" {
			continue
		}
		for name, answer := range broken {
			if m.Name == "Execute" && name == "empty data" {
				continue
			}
			var asked atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				asked.Add(1)
				answer(w)
			}))
			c := NewClient(srv.URL, WithAPIKey(key))
			in := []reflect.Value{reflect.ValueOf(c), reflect.ValueOf(context.Background())}
			for i := 2; i < m.Type.NumIn(); i++ {
				if v, ok := args[m.Type.In(i)]; ok {
					in = append(in, reflect.ValueOf(v))
				} else {
					in = append(in, reflect.Zero(m.Type.In(i)))
				}
			}
			if m.Name == "Execute" {
				in[2] = reflect.ValueOf("{ version { version } }")
			}
			if m.Name == "MoveFingerprints" {
				in[3] = reflect.ValueOf("2") // two different scenes
			}
			call := m.Func.Call
			if m.Type.IsVariadic() {
				call = m.Func.CallSlice
			}
			out := call(in)
			var err error
			if last := out[len(out)-1]; last.Kind() == reflect.Func {
				for _, e := range last.Seq2() {
					err, _ = e.Interface().(error)
				}
			} else {
				err, _ = last.Interface().(error)
			}
			srv.Close()
			if asked.Load() == 0 {
				t.Errorf("%s: refused its arguments, so nothing was tested: %v", m.Name, err)
			} else if err == nil {
				t.Errorf("%s: %s: no error", m.Name, name)
			} else if errors.Is(err, ErrInvalidArgument) {
				t.Errorf("%s: %s: a broken server counts as an invalid argument: %v", m.Name, name, err)
			} else if strings.Contains(err.Error(), key) {
				t.Errorf("%s: %s: the error holds the key: %v", m.Name, name, err)
			}
		}
	}
}

func ids(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("id%d", i)
	}
	return out
}
