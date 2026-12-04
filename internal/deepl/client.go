// Package deepl is a small client for the DeepL REST API (v2).
//
// It is adapted from github.com/mikachou/deepl-cli, reorganised as a
// reusable package with no global state.
package deepl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	FreeBaseURL = "https://api-free.deepl.com/v2/"
	ProBaseURL  = "https://api.deepl.com/v2/"
)

// Server selects which DeepL endpoint is used.
type Server string

const (
	ServerAuto Server = "auto" // free endpoint if the key ends with ":fx", pro otherwise
	ServerFree Server = "free"
	ServerPro  Server = "pro"
)

// Formality values accepted by DeepL. "default" means: send nothing.
var Formalities = []string{"default", "more", "less", "prefer_more", "prefer_less"}

// Sentinel errors, so the UI can show a precise message.
var (
	ErrNoAPIKey      = errors.New("no DeepL API key configured")
	ErrAuth          = errors.New("authorization failed, check your API key")
	ErrQuotaExceeded = errors.New("quota exceeded, the character limit has been reached")
	ErrTooMany       = errors.New("too many requests, please wait and try again")
	ErrEmptyText     = errors.New("nothing to translate")
	ErrNetwork       = errors.New("could not reach DeepL")
)

// Client talks to the DeepL API. The zero value is not usable: use New.
type Client struct {
	APIKey string
	Server Server
	// BaseURL overrides the endpoint chosen from Server (used by tests).
	BaseURL string
	HTTP    *http.Client
}

// New returns a client with a sensible HTTP timeout.
func New(apiKey string, server Server) *Client {
	if server == "" {
		server = ServerAuto
	}
	return &Client{
		APIKey: strings.TrimSpace(apiKey),
		Server: server,
		HTTP:   &http.Client{Timeout: 20 * time.Second},
	}
}

// IsFreeKey reports whether the key belongs to the DeepL API Free plan.
func IsFreeKey(key string) bool { return strings.HasSuffix(strings.TrimSpace(key), ":fx") }

func (c *Client) baseURL() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/") + "/"
	}
	switch c.Server {
	case ServerFree:
		return FreeBaseURL
	case ServerPro:
		return ProBaseURL
	default:
		if IsFreeKey(c.APIKey) {
			return FreeBaseURL
		}
		return ProBaseURL
	}
}

// Options describes one translation request.
type Options struct {
	SourceLang string // "" or "auto" lets DeepL detect the language
	TargetLang string // required, e.g. "FR", "EN-GB"
	Formality  string // "" or "default" sends nothing
	GlossaryID string // optional; DeepL then requires SourceLang
}

// Result is the translation of one text.
type Result struct {
	Text           string
	DetectedSource string // language code detected by DeepL, e.g. "DE"
	BilledChars    int
}

type translateRequest struct {
	Text            []string `json:"text"`
	SourceLang      string   `json:"source_lang,omitempty"`
	TargetLang      string   `json:"target_lang"`
	Formality       string   `json:"formality,omitempty"`
	GlossaryID      string   `json:"glossary_id,omitempty"`
	ShowBilledChars bool     `json:"show_billed_characters,omitempty"`
}

type translateResponse struct {
	Translations []struct {
		DetectedSourceLanguage string `json:"detected_source_language"`
		Text                   string `json:"text"`
		BilledCharacters       int    `json:"billed_characters"`
	} `json:"translations"`
}

// Translate translates text with the given options.
func (c *Client) Translate(ctx context.Context, text string, o Options) (*Result, error) {
	if strings.TrimSpace(text) == "" {
		return nil, ErrEmptyText
	}
	if o.TargetLang == "" {
		return nil, errors.New("no target language selected")
	}
	req := translateRequest{
		Text:            []string{text},
		TargetLang:      strings.ToUpper(o.TargetLang),
		ShowBilledChars: true,
	}
	if o.SourceLang != "" && !strings.EqualFold(o.SourceLang, "auto") {
		req.SourceLang = strings.ToUpper(o.SourceLang)
	}
	if o.Formality != "" && o.Formality != "default" {
		req.Formality = o.Formality
	}
	if o.GlossaryID != "" {
		if req.SourceLang == "" {
			return nil, errors.New("a glossary needs an explicit source language (not auto-detect)")
		}
		req.GlossaryID = o.GlossaryID
	}

	payload, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("could not encode request: %w", err)
	}
	body, err := c.do(ctx, http.MethodPost, "translate", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	var resp translateResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("could not decode response: %w", err)
	}
	if len(resp.Translations) == 0 {
		return nil, errors.New("no translation returned")
	}
	t := resp.Translations[0]
	return &Result{Text: t.Text, DetectedSource: t.DetectedSourceLanguage, BilledChars: t.BilledCharacters}, nil
}

// Language is one entry of /v2/languages.
type Language struct {
	Code              string `json:"language"`
	Name              string `json:"name"`
	SupportsFormality bool   `json:"supports_formality"`
}

// Languages lists source ("source") or target ("target") languages.
func (c *Client) Languages(ctx context.Context, kind string) ([]Language, error) {
	if kind != "source" && kind != "target" {
		return nil, fmt.Errorf("invalid language kind %q", kind)
	}
	body, err := c.do(ctx, http.MethodGet, "languages?type="+url.QueryEscape(kind), nil)
	if err != nil {
		return nil, err
	}
	var langs []Language
	if err := json.Unmarshal(body, &langs); err != nil {
		return nil, fmt.Errorf("could not decode languages: %w", err)
	}
	return langs, nil
}

// Usage is the character count for the current billing period.
type Usage struct {
	CharacterCount int64 `json:"character_count"`
	CharacterLimit int64 `json:"character_limit"`
}

// Usage returns the account usage; it doubles as an API key check.
func (c *Client) Usage(ctx context.Context) (*Usage, error) {
	body, err := c.do(ctx, http.MethodGet, "usage", nil)
	if err != nil {
		return nil, err
	}
	var u Usage
	if err := json.Unmarshal(body, &u); err != nil {
		return nil, fmt.Errorf("could not decode usage: %w", err)
	}
	return &u, nil
}

// Glossary is one entry of /v2/glossaries.
type Glossary struct {
	ID         string `json:"glossary_id"`
	Name       string `json:"name"`
	SourceLang string `json:"source_lang"`
	TargetLang string `json:"target_lang"`
	EntryCount int    `json:"entry_count"`
	Ready      bool   `json:"ready"`
}

// Glossaries lists the glossaries of the account.
func (c *Client) Glossaries(ctx context.Context) ([]Glossary, error) {
	body, err := c.do(ctx, http.MethodGet, "glossaries", nil)
	if err != nil {
		return nil, err
	}
	var r struct {
		Glossaries []Glossary `json:"glossaries"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("could not decode glossaries: %w", err)
	}
	return r.Glossaries, nil
}

func (c *Client) do(ctx context.Context, method, endpoint string, body io.Reader) ([]byte, error) {
	if c.APIKey == "" {
		return nil, ErrNoAPIKey
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL()+endpoint, body)
	if err != nil {
		return nil, fmt.Errorf("could not create request: %w", err)
	}
	req.Header.Set("Authorization", "DeepL-Auth-Key "+c.APIKey)
	req.Header.Set("User-Agent", "transpane")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNetwork, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("could not read response: %w", err)
	}

	switch resp.StatusCode {
	case http.StatusOK:
		return respBody, nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, ErrAuth
	case 456:
		return nil, ErrQuotaExceeded
	case http.StatusTooManyRequests:
		return nil, ErrTooMany
	}
	var apiErr struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Message != "" {
		return nil, fmt.Errorf("DeepL error %d: %s", resp.StatusCode, apiErr.Message)
	}
	return nil, fmt.Errorf("DeepL error %d", resp.StatusCode)
}
