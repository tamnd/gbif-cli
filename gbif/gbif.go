// Package gbif is the library behind the gbif command line:
// the HTTP client, request shaping, wire decoding, and typed data models
// for the GBIF (Global Biodiversity Information Facility) REST API.
//
// The API at https://api.gbif.org/v1 is entirely public and requires no
// authentication key. The Client paces requests, sets a real User-Agent,
// and retries transient failures (429 and 5xx).
package gbif

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// DefaultUserAgent identifies the client to the GBIF API.
const DefaultUserAgent = "gbif-cli/0.1.0 (github.com/tamnd/gbif-cli)"

// Host is the GBIF API hostname.
const Host = "api.gbif.org"

// BaseURL is the root every API request is built from.
const BaseURL = "https://" + Host + "/v1"

// Config holds all tunable parameters for the Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Timeout   time.Duration
	Retries   int
}

// DefaultConfig returns a Config with sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   BaseURL,
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Timeout:   30 * time.Second,
		Retries:   3,
	}
}

// Client talks to the GBIF REST API.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client built from cfg.
func NewClient(cfg Config) *Client {
	base := cfg.BaseURL
	if base == "" {
		base = BaseURL
	}
	cfg.BaseURL = base
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// Taxon represents a species or higher taxonomic unit from the GBIF backbone.
type Taxon struct {
	Key           int    `json:"key"`
	CanonicalName string `json:"canonical_name"`
	Rank          string `json:"rank"`
	Kingdom       string `json:"kingdom"`
	Phylum        string `json:"phylum"`
	Class         string `json:"class"`
	Order         string `json:"order"`
	Family        string `json:"family"`
	Genus         string `json:"genus"`
	Status        string `json:"status"`
	URL           string `json:"url"`
}

// Occurrence is a single observation record from the GBIF occurrence index.
type Occurrence struct {
	Key            int     `json:"key"`
	ScientificName string  `json:"scientific_name"`
	Country        string  `json:"country"`
	StateProvince  string  `json:"state_province"`
	Locality       string  `json:"locality"`
	Year           int     `json:"year"`
	Month          int     `json:"month"`
	Lat            float64 `json:"lat"`
	Lon            float64 `json:"lon"`
	BasisOfRecord  string  `json:"basis_of_record"`
	URL            string  `json:"url"`
}

// Dataset is a contributing dataset in the GBIF network.
type Dataset struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Type  string `json:"type"`
	URL   string `json:"url"`
}

// OccurrenceParams holds optional filters for occurrence searches.
type OccurrenceParams struct {
	ScientificName string
	TaxonKey       int
	Country        string
	Year           int
	Limit          int
}

// ─── wire types ──────────────────────────────────────────────────────────────

type speciesSearchResp struct {
	Count   int         `json:"count"`
	Results []wireTaxon `json:"results"`
}

type wireTaxon struct {
	Key             int    `json:"key"`
	CanonicalName   string `json:"canonicalName"`
	Rank            string `json:"rank"`
	Kingdom         string `json:"kingdom"`
	Phylum          string `json:"phylum"`
	Class           string `json:"class"`
	Order           string `json:"order"`
	Family          string `json:"family"`
	Genus           string `json:"genus"`
	TaxonomicStatus string `json:"taxonomicStatus"`
}

type occurrenceSearchResp struct {
	Count   int              `json:"count"`
	Results []wireOccurrence `json:"results"`
}

type wireOccurrence struct {
	Key            int     `json:"key"`
	ScientificName string  `json:"scientificName"`
	Country        string  `json:"country"`
	StateProvince  string  `json:"stateProvince"`
	Locality       string  `json:"locality"`
	Year           int     `json:"year"`
	Month          int     `json:"month"`
	DecimalLat     float64 `json:"decimalLatitude"`
	DecimalLon     float64 `json:"decimalLongitude"`
	BasisOfRecord  string  `json:"basisOfRecord"`
}

type datasetListResp struct {
	Count   int           `json:"count"`
	Results []wireDataset `json:"results"`
}

type wireDataset struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

// ─── mapping helpers ──────────────────────────────────────────────────────────

func wireTaxonToTaxon(w wireTaxon) Taxon {
	return Taxon{
		Key:           w.Key,
		CanonicalName: w.CanonicalName,
		Rank:          w.Rank,
		Kingdom:       w.Kingdom,
		Phylum:        w.Phylum,
		Class:         w.Class,
		Order:         w.Order,
		Family:        w.Family,
		Genus:         w.Genus,
		Status:        w.TaxonomicStatus,
		URL:           "https://www.gbif.org/species/" + strconv.Itoa(w.Key),
	}
}

func wireOccurrenceToOccurrence(w wireOccurrence) Occurrence {
	return Occurrence{
		Key:            w.Key,
		ScientificName: w.ScientificName,
		Country:        w.Country,
		StateProvince:  w.StateProvince,
		Locality:       w.Locality,
		Year:           w.Year,
		Month:          w.Month,
		Lat:            w.DecimalLat,
		Lon:            w.DecimalLon,
		BasisOfRecord:  w.BasisOfRecord,
		URL:            "https://www.gbif.org/occurrence/" + strconv.Itoa(w.Key),
	}
}

func wireDatasetToDataset(w wireDataset) Dataset {
	return Dataset{
		Key:   w.Key,
		Title: w.Title,
		Type:  w.Type,
		URL:   "https://www.gbif.org/dataset/" + w.Key,
	}
}

// ─── public methods ───────────────────────────────────────────────────────────

// SearchSpecies searches the /species/search endpoint by name.
func (c *Client) SearchSpecies(ctx context.Context, query string, limit int) ([]Taxon, error) {
	if limit <= 0 {
		limit = 10
	}
	params := url.Values{}
	params.Set("q", query)
	params.Set("limit", strconv.Itoa(limit))
	rawURL := c.cfg.BaseURL + "/species/search?" + params.Encode()

	body, err := c.get(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	var resp speciesSearchResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode species search: %w", err)
	}
	out := make([]Taxon, len(resp.Results))
	for i, w := range resp.Results {
		out[i] = wireTaxonToTaxon(w)
	}
	return out, nil
}

// GetTaxon fetches a single taxon by its numeric GBIF key.
func (c *Client) GetTaxon(ctx context.Context, key int) (Taxon, error) {
	rawURL := c.cfg.BaseURL + "/species/" + strconv.Itoa(key)
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return Taxon{}, err
	}
	var w wireTaxon
	if err := json.Unmarshal(body, &w); err != nil {
		return Taxon{}, fmt.Errorf("decode taxon %d: %w", key, err)
	}
	return wireTaxonToTaxon(w), nil
}

// SearchOccurrences searches occurrence records with optional filters.
func (c *Client) SearchOccurrences(ctx context.Context, p OccurrenceParams) ([]Occurrence, error) {
	if p.Limit <= 0 {
		p.Limit = 10
	}
	params := url.Values{}
	params.Set("limit", strconv.Itoa(p.Limit))
	if p.ScientificName != "" {
		params.Set("scientificName", p.ScientificName)
	}
	if p.TaxonKey > 0 {
		params.Set("taxonKey", strconv.Itoa(p.TaxonKey))
	}
	if p.Country != "" {
		params.Set("country", p.Country)
	}
	if p.Year > 0 {
		params.Set("year", strconv.Itoa(p.Year))
	}
	rawURL := c.cfg.BaseURL + "/occurrence/search?" + params.Encode()

	body, err := c.get(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	var resp occurrenceSearchResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode occurrence search: %w", err)
	}
	out := make([]Occurrence, len(resp.Results))
	for i, w := range resp.Results {
		out[i] = wireOccurrenceToOccurrence(w)
	}
	return out, nil
}

// GetOccurrence fetches a single occurrence record by its numeric key.
func (c *Client) GetOccurrence(ctx context.Context, key int) (Occurrence, error) {
	rawURL := c.cfg.BaseURL + "/occurrence/" + strconv.Itoa(key)
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return Occurrence{}, err
	}
	var w wireOccurrence
	if err := json.Unmarshal(body, &w); err != nil {
		return Occurrence{}, fmt.Errorf("decode occurrence %d: %w", key, err)
	}
	return wireOccurrenceToOccurrence(w), nil
}

// ListDatasets lists GBIF datasets, optionally filtered by type.
func (c *Client) ListDatasets(ctx context.Context, datasetType string, limit int) ([]Dataset, error) {
	if limit <= 0 {
		limit = 10
	}
	params := url.Values{}
	params.Set("limit", strconv.Itoa(limit))
	if datasetType != "" {
		params.Set("type", datasetType)
	}
	rawURL := c.cfg.BaseURL + "/dataset?" + params.Encode()

	body, err := c.get(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	var resp datasetListResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode dataset list: %w", err)
	}
	out := make([]Dataset, len(resp.Results))
	for i, w := range resp.Results {
		out[i] = wireDatasetToDataset(w)
	}
	return out, nil
}

// ─── HTTP plumbing ────────────────────────────────────────────────────────────

func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Rate <= 0 {
		return
	}
	if w := c.cfg.Rate - time.Since(c.last); w > 0 {
		time.Sleep(w)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
