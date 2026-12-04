package deepl

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBaseURL(t *testing.T) {
	cases := []struct {
		key    string
		server Server
		want   string
	}{
		{"abc:fx", ServerAuto, FreeBaseURL},
		{"abc", ServerAuto, ProBaseURL},
		{"abc:fx", ServerPro, ProBaseURL},
		{"abc", ServerFree, FreeBaseURL},
	}
	for _, c := range cases {
		if got := New(c.key, c.server).baseURL(); got != c.want {
			t.Errorf("baseURL(%q, %q) = %q, want %q", c.key, c.server, got, c.want)
		}
	}
}

func newTestClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := New("test-key:fx", ServerAuto)
	c.BaseURL = srv.URL + "/v2"
	return c
}

func TestTranslate(t *testing.T) {
	var got translateRequest
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/translate" || r.Method != http.MethodPost {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if auth := r.Header.Get("Authorization"); auth != "DeepL-Auth-Key test-key:fx" {
			t.Errorf("Authorization = %q", auth)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(`{"translations":[{"detected_source_language":"DE","text":"Bonjour","billed_characters":8}]}`))
	})

	res, err := c.Translate(context.Background(), "Guten Tag", Options{SourceLang: "auto", TargetLang: "fr", Formality: "default"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Bonjour" || res.DetectedSource != "DE" || res.BilledChars != 8 {
		t.Errorf("unexpected result %+v", res)
	}
	if got.SourceLang != "" || got.TargetLang != "FR" || got.Formality != "" {
		t.Errorf("unexpected request %+v", got)
	}
}

func TestTranslateOptionsSent(t *testing.T) {
	var got translateRequest
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"translations":[{"text":"x"}]}`))
	})
	_, err := c.Translate(context.Background(), "x", Options{SourceLang: "de", TargetLang: "FR", Formality: "less", GlossaryID: "g1"})
	if err != nil {
		t.Fatal(err)
	}
	if got.SourceLang != "DE" || got.Formality != "less" || got.GlossaryID != "g1" {
		t.Errorf("unexpected request %+v", got)
	}
}

func TestTranslateValidation(t *testing.T) {
	c := New("k", ServerAuto)
	if _, err := c.Translate(context.Background(), "  ", Options{TargetLang: "FR"}); !errors.Is(err, ErrEmptyText) {
		t.Errorf("empty text: err = %v", err)
	}
	if _, err := c.Translate(context.Background(), "x", Options{TargetLang: "FR", GlossaryID: "g"}); err == nil {
		t.Error("glossary without source language should fail")
	}
	if _, err := New("", ServerAuto).Translate(context.Background(), "x", Options{TargetLang: "FR"}); !errors.Is(err, ErrNoAPIKey) {
		t.Errorf("no key: err = %v", err)
	}
}

func TestErrors(t *testing.T) {
	cases := map[int]error{403: ErrAuth, 456: ErrQuotaExceeded, 429: ErrTooMany}
	for status, want := range cases {
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) })
		if _, err := c.Usage(context.Background()); !errors.Is(err, want) {
			t.Errorf("status %d: err = %v, want %v", status, err, want)
		}
	}
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		w.Write([]byte(`{"message":"Value for 'target_lang' not supported."}`))
	})
	if _, err := c.Usage(context.Background()); err == nil || err.Error() != "DeepL error 400: Value for 'target_lang' not supported." {
		t.Errorf("err = %v", err)
	}
}

func TestNetworkError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close() // nothing listens any more
	c := New("test-key:fx", ServerAuto)
	c.BaseURL = srv.URL + "/v2"
	if _, err := c.Usage(context.Background()); !errors.Is(err, ErrNetwork) {
		t.Errorf("err = %v, want ErrNetwork", err)
	}
}

func TestLanguagesUsageGlossaries(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/languages":
			if r.URL.Query().Get("type") != "target" {
				t.Errorf("type = %q", r.URL.Query().Get("type"))
			}
			w.Write([]byte(`[{"language":"FR","name":"French","supports_formality":true}]`))
		case "/v2/usage":
			w.Write([]byte(`{"character_count":312450,"character_limit":500000}`))
		case "/v2/glossaries":
			w.Write([]byte(`{"glossaries":[{"glossary_id":"g1","name":"Astro","source_lang":"de","target_lang":"fr","entry_count":3,"ready":true}]}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	ctx := context.Background()
	langs, err := c.Languages(ctx, "target")
	if err != nil || len(langs) != 1 || !langs[0].SupportsFormality {
		t.Errorf("languages = %+v, %v", langs, err)
	}
	u, err := c.Usage(ctx)
	if err != nil || u.CharacterCount != 312450 || u.CharacterLimit != 500000 {
		t.Errorf("usage = %+v, %v", u, err)
	}
	g, err := c.Glossaries(ctx)
	if err != nil || len(g) != 1 || g[0].ID != "g1" {
		t.Errorf("glossaries = %+v, %v", g, err)
	}
	if _, err := c.Languages(ctx, "bogus"); err == nil {
		t.Error("invalid kind should fail")
	}
}
