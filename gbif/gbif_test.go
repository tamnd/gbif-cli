package gbif_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tamnd/gbif-cli/gbif"
)

func newTestClient(ts *httptest.Server) *gbif.Client {
	cfg := gbif.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return gbif.NewClient(cfg)
}

func TestClientUserAgent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte(`{"count":0,"results":[]}`))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, err := c.SearchSpecies(context.Background(), "test", 1)
	if err != nil {
		t.Fatal(err)
	}
}

func TestClientRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"count":0,"results":[]}`))
	}))
	defer srv.Close()

	cfg := gbif.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := gbif.NewClient(cfg)

	start := time.Now()
	_, err := c.SearchSpecies(context.Background(), "test", 1)
	if err != nil {
		t.Fatal(err)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestSearchSpeciesReturnsResults(t *testing.T) {
	const body = `{
		"count": 261,
		"results": [
			{
				"key": 5219173,
				"canonicalName": "Panthera leo",
				"rank": "SPECIES",
				"kingdom": "Animalia",
				"phylum": "Chordata",
				"class": "Mammalia",
				"order": "Carnivora",
				"family": "Felidae",
				"genus": "Panthera",
				"taxonomicStatus": "ACCEPTED"
			},
			{
				"key": 9999999,
				"canonicalName": "Panthera leo melanochaita",
				"rank": "SUBSPECIES",
				"kingdom": "Animalia",
				"taxonomicStatus": "SYNONYM"
			}
		]
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/species/search" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if r.URL.Query().Get("q") == "" {
			t.Error("missing q param")
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	taxa, err := c.SearchSpecies(context.Background(), "Panthera leo", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(taxa) != 2 {
		t.Fatalf("got %d taxa, want 2", len(taxa))
	}
	if taxa[0].Key != 5219173 {
		t.Errorf("Key = %d, want 5219173", taxa[0].Key)
	}
	if taxa[0].CanonicalName != "Panthera leo" {
		t.Errorf("CanonicalName = %q, want Panthera leo", taxa[0].CanonicalName)
	}
	if taxa[0].Rank != "SPECIES" {
		t.Errorf("Rank = %q, want SPECIES", taxa[0].Rank)
	}
	if taxa[0].Kingdom != "Animalia" {
		t.Errorf("Kingdom = %q, want Animalia", taxa[0].Kingdom)
	}
	if taxa[0].Family != "Felidae" {
		t.Errorf("Family = %q, want Felidae", taxa[0].Family)
	}
	if taxa[0].Status != "ACCEPTED" {
		t.Errorf("Status = %q, want ACCEPTED", taxa[0].Status)
	}
	if taxa[0].URL != "https://www.gbif.org/species/5219173" {
		t.Errorf("URL = %q", taxa[0].URL)
	}
}

func TestGetTaxonParsesAllFields(t *testing.T) {
	const body = `{
		"key": 5219173,
		"canonicalName": "Panthera leo",
		"rank": "SPECIES",
		"kingdom": "Animalia",
		"phylum": "Chordata",
		"class": "Mammalia",
		"order": "Carnivora",
		"family": "Felidae",
		"genus": "Panthera",
		"taxonomicStatus": "ACCEPTED"
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/species/5219173" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	taxon, err := c.GetTaxon(context.Background(), 5219173)
	if err != nil {
		t.Fatal(err)
	}
	if taxon.Key != 5219173 {
		t.Errorf("Key = %d, want 5219173", taxon.Key)
	}
	if taxon.Phylum != "Chordata" {
		t.Errorf("Phylum = %q, want Chordata", taxon.Phylum)
	}
	if taxon.Class != "Mammalia" {
		t.Errorf("Class = %q, want Mammalia", taxon.Class)
	}
	if taxon.Order != "Carnivora" {
		t.Errorf("Order = %q, want Carnivora", taxon.Order)
	}
	if taxon.Genus != "Panthera" {
		t.Errorf("Genus = %q, want Panthera", taxon.Genus)
	}
	if taxon.URL != "https://www.gbif.org/species/5219173" {
		t.Errorf("URL = %q", taxon.URL)
	}
}

func TestSearchOccurrencesWithParams(t *testing.T) {
	const body = `{
		"count": 250482,
		"results": [
			{
				"key": 2028928832,
				"scientificName": "Panthera leo Linnaeus, 1758",
				"country": "IL",
				"stateProvince": "HaDarom",
				"locality": "Zoo",
				"year": 2017,
				"month": 3,
				"decimalLatitude": 31.2,
				"decimalLongitude": 34.8,
				"basisOfRecord": "HUMAN_OBSERVATION"
			}
		]
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/occurrence/search" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("taxonKey") != "5219173" {
			t.Errorf("taxonKey = %q, want 5219173", q.Get("taxonKey"))
		}
		if q.Get("country") != "IL" {
			t.Errorf("country = %q, want IL", q.Get("country"))
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	items, err := c.SearchOccurrences(context.Background(), gbif.OccurrenceParams{
		TaxonKey: 5219173,
		Country:  "IL",
		Limit:    5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1", len(items))
	}
	o := items[0]
	if o.Key != 2028928832 {
		t.Errorf("Key = %d, want 2028928832", o.Key)
	}
	if o.ScientificName != "Panthera leo Linnaeus, 1758" {
		t.Errorf("ScientificName = %q", o.ScientificName)
	}
	if o.Country != "IL" {
		t.Errorf("Country = %q, want IL", o.Country)
	}
	if o.Year != 2017 {
		t.Errorf("Year = %d, want 2017", o.Year)
	}
	if o.Month != 3 {
		t.Errorf("Month = %d, want 3", o.Month)
	}
	if o.Lat != 31.2 {
		t.Errorf("Lat = %f, want 31.2", o.Lat)
	}
	if o.BasisOfRecord != "HUMAN_OBSERVATION" {
		t.Errorf("BasisOfRecord = %q", o.BasisOfRecord)
	}
	if o.URL != "https://www.gbif.org/occurrence/2028928832" {
		t.Errorf("URL = %q", o.URL)
	}
}

func TestGetOccurrenceByKey(t *testing.T) {
	const body = `{
		"key": 2028928832,
		"scientificName": "Panthera leo Linnaeus, 1758",
		"country": "IL",
		"stateProvince": "HaDarom",
		"year": 2017,
		"month": 3,
		"decimalLatitude": 31.2,
		"decimalLongitude": 34.8,
		"basisOfRecord": "HUMAN_OBSERVATION"
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/occurrence/2028928832" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	o, err := c.GetOccurrence(context.Background(), 2028928832)
	if err != nil {
		t.Fatal(err)
	}
	if o.BasisOfRecord != "HUMAN_OBSERVATION" {
		t.Errorf("BasisOfRecord = %q", o.BasisOfRecord)
	}
	if o.StateProvince != "HaDarom" {
		t.Errorf("StateProvince = %q", o.StateProvince)
	}
}

func TestListDatasetsFiltered(t *testing.T) {
	const body = `{
		"count": 53189,
		"results": [
			{
				"key": "abc123-uuid",
				"title": "MAISHA Dataset",
				"type": "OCCURRENCE"
			},
			{
				"key": "def456-uuid",
				"title": "Another Checklist",
				"type": "CHECKLIST"
			}
		]
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/dataset" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if r.URL.Query().Get("type") != "OCCURRENCE" {
			t.Errorf("type param = %q, want OCCURRENCE", r.URL.Query().Get("type"))
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	datasets, err := c.ListDatasets(context.Background(), "OCCURRENCE", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(datasets) != 2 {
		t.Fatalf("got %d datasets, want 2", len(datasets))
	}
	if datasets[0].Key != "abc123-uuid" {
		t.Errorf("Key = %q, want abc123-uuid", datasets[0].Key)
	}
	if datasets[0].Title != "MAISHA Dataset" {
		t.Errorf("Title = %q", datasets[0].Title)
	}
	if datasets[0].URL != "https://www.gbif.org/dataset/abc123-uuid" {
		t.Errorf("URL = %q", datasets[0].URL)
	}
}

func TestOccurrenceParamsEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("taxonKey") != "" {
			t.Errorf("unexpected taxonKey param")
		}
		if q.Get("country") != "" {
			t.Errorf("unexpected country param")
		}
		if q.Get("year") != "" {
			t.Errorf("unexpected year param")
		}
		if q.Get("scientificName") != "" {
			t.Errorf("unexpected scientificName param")
		}
		if q.Get("limit") == "" {
			t.Error("missing limit param")
		}
		_, _ = w.Write([]byte(`{"count":0,"results":[]}`))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, err := c.SearchOccurrences(context.Background(), gbif.OccurrenceParams{})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSearchOccurrencesByScientificName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if got := q.Get("scientificName"); got != "Panthera tigris" {
			t.Errorf("scientificName = %q, want Panthera tigris", got)
		}
		_, _ = w.Write([]byte(`{"count":5414,"results":[]}`))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, err := c.SearchOccurrences(context.Background(), gbif.OccurrenceParams{
		ScientificName: "Panthera tigris",
	})
	if err != nil {
		t.Fatal(err)
	}
}
