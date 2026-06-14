// Package gbif exposes GBIF biodiversity data as a kit Domain.
// A multi-domain host (ant) enables this driver with a single blank import:
//
//	import _ "github.com/tamnd/gbif-cli/gbif"
//
// The same Domain also builds the standalone gbif binary.
package gbif

import (
	"context"
	"fmt"
	"strconv"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

func init() { kit.Register(Domain{}) }

// Domain is the GBIF driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, hostnames, and binary identity.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "gbif",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "gbif",
			Short:  "Browse GBIF biodiversity records from the terminal",
			Long: `Browse GBIF biodiversity records from the terminal.

gbif reads species taxonomy and occurrence records from the Global Biodiversity
Information Facility (api.gbif.org) over plain HTTPS, shapes the data into clean
records, and prints output that pipes into the rest of your tools.
No API key required.`,
			Site: "gbif.org",
			Repo: "https://github.com/tamnd/gbif-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{Name: "species", Group: "taxonomy", List: true,
		Summary: "Search species by name",
		Args:    []kit.Arg{{Name: "query", Help: "species name to search"}}}, listSpecies)

	kit.Handle(app, kit.OpMeta{Name: "taxon", Group: "taxonomy", Single: true,
		Summary:  "Get a taxon by numeric GBIF key",
		Aliases:  []string{"get-species"},
		Args:     []kit.Arg{{Name: "key", Help: "GBIF taxon key (integer)"}}}, getTaxon)

	kit.Handle(app, kit.OpMeta{Name: "occurrences", Group: "occurrence", List: true,
		Summary: "Search occurrence records",
		Args:    []kit.Arg{{Name: "scientific-name", Help: "scientific name to filter (e.g. Panthera tigris)", Optional: true}}}, listOccurrences)

	kit.Handle(app, kit.OpMeta{Name: "occurrence", Group: "occurrence", Single: true,
		Summary: "Get a single occurrence record by key",
		Args:    []kit.Arg{{Name: "key", Help: "GBIF occurrence key (integer)"}}}, getOccurrence)

	kit.Handle(app, kit.OpMeta{Name: "datasets", Group: "data", List: true,
		Summary: "List GBIF datasets"}, listDatasets)
}

// newClient builds the Client from kit config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.Timeout = cfg.Timeout
	}
	return NewClient(c), nil
}

// ─── input structs ────────────────────────────────────────────────────────────

type speciesInput struct {
	Query  string  `kit:"arg" help:"species name to search"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

type taxonInput struct {
	Key    string  `kit:"arg" help:"GBIF taxon key (integer)"`
	Client *Client `kit:"inject"`
}

type occurrencesInput struct {
	ScientificName string  `kit:"arg,optional" help:"scientific name to filter occurrences"`
	TaxonKey       int     `kit:"flag" name:"taxon" help:"GBIF taxon key"`
	Country        string  `kit:"flag" help:"ISO 2-letter country code"`
	Year           int     `kit:"flag" help:"four-digit observation year"`
	Limit          int     `kit:"flag,inherit" help:"max results"`
	Client         *Client `kit:"inject"`
}

type occurrenceInput struct {
	Key    string  `kit:"arg" help:"GBIF occurrence key (integer)"`
	Client *Client `kit:"inject"`
}

type datasetsInput struct {
	Type   string  `kit:"flag" help:"dataset type: OCCURRENCE, CHECKLIST, SAMPLING_EVENT"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

// ─── handlers ─────────────────────────────────────────────────────────────────

func listSpecies(ctx context.Context, in speciesInput, emit func(*Taxon) error) error {
	items, err := in.Client.SearchSpecies(ctx, in.Query, in.Limit)
	if err != nil {
		return err
	}
	for i := range items {
		if err := emit(&items[i]); err != nil {
			return err
		}
	}
	return nil
}

func getTaxon(ctx context.Context, in taxonInput, emit func(*Taxon) error) error {
	key, err := strconv.Atoi(in.Key)
	if err != nil {
		return errs.Usage("taxon key must be a number, got %q", in.Key)
	}
	item, err := in.Client.GetTaxon(ctx, key)
	if err != nil {
		return err
	}
	return emit(&item)
}

func listOccurrences(ctx context.Context, in occurrencesInput, emit func(*Occurrence) error) error {
	p := OccurrenceParams{
		ScientificName: in.ScientificName,
		TaxonKey:       in.TaxonKey,
		Country:        in.Country,
		Year:           in.Year,
		Limit:          in.Limit,
	}
	items, err := in.Client.SearchOccurrences(ctx, p)
	if err != nil {
		return err
	}
	for i := range items {
		if err := emit(&items[i]); err != nil {
			return err
		}
	}
	return nil
}

func getOccurrence(ctx context.Context, in occurrenceInput, emit func(*Occurrence) error) error {
	key, err := strconv.Atoi(in.Key)
	if err != nil {
		return errs.Usage("occurrence key must be a number, got %q", in.Key)
	}
	item, err := in.Client.GetOccurrence(ctx, key)
	if err != nil {
		return err
	}
	return emit(&item)
}

func listDatasets(ctx context.Context, in datasetsInput, emit func(*Dataset) error) error {
	items, err := in.Client.ListDatasets(ctx, in.Type, in.Limit)
	if err != nil {
		return err
	}
	for i := range items {
		if err := emit(&items[i]); err != nil {
			return err
		}
	}
	return nil
}

// ─── URI driver (pure string functions, network-free) ─────────────────────────

// Classify turns a taxon key or GBIF URL into (type, id).
func (Domain) Classify(input string) (string, string, error) {
	return "taxon", input, nil
}

// Locate returns the live https URL for a (type, id).
func (Domain) Locate(t, id string) (string, error) {
	switch t {
	case "taxon":
		return fmt.Sprintf("https://www.gbif.org/species/%s", id), nil
	case "occurrence":
		return fmt.Sprintf("https://www.gbif.org/occurrence/%s", id), nil
	case "dataset":
		return fmt.Sprintf("https://www.gbif.org/dataset/%s", id), nil
	default:
		return "", errs.Usage("gbif has no resource type %q", t)
	}
}
