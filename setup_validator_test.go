package podcasts

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/beamfall/plugin-sdk"
)

// probeServer is an httptest Podcast Index that answers every request with
// reply and records each request URI and auth key header.
type probeServer struct {
	mu   sync.Mutex
	uris []string
	keys []string
}

func newProbeServer(t *testing.T, reply func(http.ResponseWriter)) (*probeServer, httptestDoer) {
	t.Helper()
	s := &probeServer{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.uris = append(s.uris, r.URL.RequestURI())
		s.keys = append(s.keys, r.Header.Get("X-Auth-Key"))
		s.mu.Unlock()
		reply(w)
	}))
	t.Cleanup(server.Close)
	return s, httptestDoer{server: server}
}

func (s *probeServer) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.uris...)
}

func bodyReply(code int, body string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body)
	}
}

// testValidator builds a validator on its own policy and clock, so tests never
// share the process budget and retries do not sleep.
func testValidator(doer Doer) *SetupValidator {
	clock := &fakeClock{t: fixtureEpoch}
	v := NewSetupValidator(doer)
	v.policy = newPIPolicy(clock.now, clock.sleep, func(time.Duration) time.Duration { return 0 })
	return v
}

func setupInput(pairs ...string) sdk.LibrarySetupInput {
	var in sdk.LibrarySetupInput
	for i := 0; i+1 < len(pairs); i += 2 {
		in.Values = append(in.Values, sdk.LibrarySetupValue{Name: pairs[i], Value: pairs[i+1]})
	}
	return in
}

func TestSetupValidatorRefusesRejectedKey(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply func(http.ResponseWriter)
	}{
		{"unauthorized", bodyReply(http.StatusUnauthorized, `{"status":"false","description":"Authorization header doesn't match"}`)},
		{"forbidden", bodyReply(http.StatusForbidden, ``)},
		{"status false", bodyReply(http.StatusOK, `{"status":"false","feeds":[]}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, doer := newProbeServer(t, tc.reply)
			got := testValidator(doer).ValidateLibrarySetup(context.Background(), "podcasts",
				setupInput(podcastIndexKeyField, "BADKEY", podcastIndexSecretField, "bad-secret"))
			want := []sdk.LibrarySetupRefusal{{Field: podcastIndexKeyField, Index: -1, Code: sdk.SetupRefusalRejected}}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("refusals = %+v, want %+v", got, want)
			}
			if n := len(server.requests()); n != 1 {
				t.Fatalf("requests = %d, want exactly one signed call", n)
			}
			for _, r := range got {
				if strings.Contains(r.Field+r.Code, "BADKEY") || strings.Contains(r.Field+r.Code, "bad-secret") {
					t.Fatalf("refusal echoes a credential: %+v", r)
				}
			}
		})
	}
}

func TestSetupValidatorAcceptsGoodKeyWithOneSignedCall(t *testing.T) {
	server, doer := newProbeServer(t, bodyReply(http.StatusOK, piFixture))
	got := testValidator(doer).ValidateLibrarySetup(context.Background(), "podcasts",
		setupInput(podcastIndexKeyField, " GOODKEY ", podcastIndexSecretField, "good-secret"))
	if got != nil {
		t.Fatalf("refusals = %+v, want none", got)
	}
	if uris := server.requests(); len(uris) != 1 || uris[0] != "/api/1.0/search/byterm?q=beamfall&max=1" {
		t.Fatalf("requests = %q, want one /api/1.0/search/byterm?q=beamfall&max=1", uris)
	}
	if server.keys[0] != "GOODKEY" {
		t.Fatalf("X-Auth-Key = %q, want the trimmed key", server.keys[0])
	}
}

func TestSetupValidatorSkippedCredentialsMakeNoRequest(t *testing.T) {
	server, doer := newProbeServer(t, bodyReply(http.StatusUnauthorized, ``))
	for _, in := range []sdk.LibrarySetupInput{
		{},
		setupInput("feeds", "https://example.com/feed.xml"),
		setupInput(podcastIndexKeyField, "  ", podcastIndexSecretField, ""),
	} {
		if got := testValidator(doer).ValidateLibrarySetup(context.Background(), "podcasts", in); got != nil {
			t.Fatalf("refusals for %+v = %+v, want none", in, got)
		}
	}
	if n := len(server.requests()); n != 0 {
		t.Fatalf("requests = %d, want none when credentials are skipped", n)
	}
}

func TestSetupValidatorRefusesHalfPair(t *testing.T) {
	server, doer := newProbeServer(t, bodyReply(http.StatusOK, piFixture))
	v := testValidator(doer)
	got := v.ValidateLibrarySetup(context.Background(), "podcasts", setupInput(podcastIndexKeyField, "KEY"))
	want := []sdk.LibrarySetupRefusal{{Field: podcastIndexSecretField, Index: -1, Code: sdk.SetupRefusalRequired}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("key only: refusals = %+v, want %+v", got, want)
	}
	got = v.ValidateLibrarySetup(context.Background(), "podcasts", setupInput(podcastIndexSecretField, "secret"))
	want = []sdk.LibrarySetupRefusal{{Field: podcastIndexKeyField, Index: -1, Code: sdk.SetupRefusalRequired}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("secret only: refusals = %+v, want %+v", got, want)
	}
	if n := len(server.requests()); n != 0 {
		t.Fatalf("requests = %d, want none for half a pair", n)
	}
}

func TestSetupValidatorDoesNotRefuseWhenUpstreamUnavailable(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply func(http.ResponseWriter)
	}{
		{"server error", bodyReply(http.StatusBadGateway, ``)},
		{"rate limited", statusReply(http.StatusTooManyRequests, "120")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, doer := newProbeServer(t, tc.reply)
			got := testValidator(doer).ValidateLibrarySetup(context.Background(), "podcasts",
				setupInput(podcastIndexKeyField, "KEY", podcastIndexSecretField, "secret"))
			if got != nil {
				t.Fatalf("refusals = %+v, want none: an unavailable upstream is not a bad key", got)
			}
		})
	}
}

func TestSetupValidatorIgnoresOtherLibraryTypes(t *testing.T) {
	server, doer := newProbeServer(t, bodyReply(http.StatusUnauthorized, ``))
	got := testValidator(doer).ValidateLibrarySetup(context.Background(), "other",
		setupInput(podcastIndexKeyField, "KEY", podcastIndexSecretField, "secret"))
	if got != nil || len(server.requests()) != 0 {
		t.Fatalf("refusals = %+v, requests = %d; want none for another type", got, len(server.requests()))
	}
}

func TestSetupValidatorRefusalsSurviveSanitize(t *testing.T) {
	spec, ok := sdk.LibraryTypeByID(Bundle(), "podcasts")
	if !ok {
		t.Fatal("podcasts Library type missing")
	}
	refusals := []sdk.LibrarySetupRefusal{
		{Field: podcastIndexKeyField, Index: -1, Code: sdk.SetupRefusalRejected},
		{Field: podcastIndexSecretField, Index: -1, Code: sdk.SetupRefusalRequired},
	}
	if got := sdk.SanitizeLibrarySetupRefusals(spec.Setup, refusals); !reflect.DeepEqual(got, refusals) {
		t.Fatalf("sanitized = %+v, want the refusals unchanged (fields declared, codes in vocabulary)", got)
	}
}

var _ sdk.LibrarySetupValidator = (*SetupValidator)(nil)

// rejectingDoer is a plain Doer (no status visible) whose host fetcher reports
// refused credentials by wrapping ErrCredentialsRejected.
type rejectingDoer struct{ calls int }

func (d *rejectingDoer) FetchDocument(context.Context, string, map[string]string) ([]byte, error) {
	d.calls++
	return nil, fmt.Errorf("host fetch: %w", ErrCredentialsRejected)
}

func TestSetupValidatorRefusesWhenPlainDoerReportsRejection(t *testing.T) {
	doer := &rejectingDoer{}
	got := testValidator(doer).ValidateLibrarySetup(context.Background(), "podcasts",
		setupInput(podcastIndexKeyField, "KEY", podcastIndexSecretField, "secret"))
	want := []sdk.LibrarySetupRefusal{{Field: podcastIndexKeyField, Index: -1, Code: sdk.SetupRefusalRejected}}
	if !reflect.DeepEqual(got, want) || doer.calls != 1 {
		t.Fatalf("refusals = %+v after %d calls, want %+v after one", got, doer.calls, want)
	}
}

func TestClientVerifyWithoutCredentialsSendsNothing(t *testing.T) {
	server, doer := newProbeServer(t, bodyReply(http.StatusOK, piFixture))
	c, _ := testClient(doer)
	c.key = ""
	if err := c.Verify(context.Background()); !errors.Is(err, ErrMissingCredentials) {
		t.Fatalf("Verify = %v, want ErrMissingCredentials", err)
	}
	if n := len(server.requests()); n != 0 {
		t.Fatalf("requests = %d, want none", n)
	}
}

func TestClientVerifySignsTheProbe(t *testing.T) {
	doer := &fakeDoer{body: []byte(piFixture)}
	c, _ := testClient(doer)
	if err := c.Verify(context.Background()); err != nil {
		t.Fatalf("Verify = %v", err)
	}
	gotHeaders := doer.gotHeaders
	for _, name := range []string{"X-Auth-Key", "X-Auth-Date", "Authorization", "User-Agent"} {
		if gotHeaders[name] == "" {
			t.Fatalf("probe header %s missing: %v", name, gotHeaders)
		}
	}
	if gotHeaders["X-Auth-Key"] != "TESTKEY" || !strings.HasSuffix(doer.gotURL, "/search/byterm?q=beamfall&max=1") {
		t.Fatalf("probe = %s with key %q", doer.gotURL, gotHeaders["X-Auth-Key"])
	}
}
