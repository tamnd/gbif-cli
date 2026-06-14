package gbif_test

import (
	"testing"

	"github.com/tamnd/gbif-cli/gbif"
)

// These tests are offline: they exercise the URI driver's pure string functions.

func TestDomainInfo(t *testing.T) {
	info := gbif.Domain{}.Info()
	if info.Scheme != "gbif" {
		t.Errorf("Scheme = %q, want gbif", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != gbif.Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, gbif.Host)
	}
	if info.Identity.Binary != "gbif" {
		t.Errorf("Identity.Binary = %q, want gbif", info.Identity.Binary)
	}
}

func TestClassifyTaxon(t *testing.T) {
	typ, id, err := gbif.Domain{}.Classify("5219173")
	if err != nil {
		t.Fatal(err)
	}
	if typ != "taxon" {
		t.Errorf("type = %q, want taxon", typ)
	}
	if id != "5219173" {
		t.Errorf("id = %q, want 5219173", id)
	}
}

func TestLocateTaxon(t *testing.T) {
	got, err := gbif.Domain{}.Locate("taxon", "5219173")
	want := "https://www.gbif.org/species/5219173"
	if err != nil || got != want {
		t.Errorf("Locate = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateOccurrence(t *testing.T) {
	got, err := gbif.Domain{}.Locate("occurrence", "2028928832")
	want := "https://www.gbif.org/occurrence/2028928832"
	if err != nil || got != want {
		t.Errorf("Locate = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateDataset(t *testing.T) {
	got, err := gbif.Domain{}.Locate("dataset", "abc123-uuid")
	want := "https://www.gbif.org/dataset/abc123-uuid"
	if err != nil || got != want {
		t.Errorf("Locate = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := gbif.Domain{}.Locate("bogus", "123")
	if err == nil {
		t.Error("expected error for unknown resource type")
	}
}
