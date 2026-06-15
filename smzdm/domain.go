package smzdm

import (
	"context"
	"fmt"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

func init() { kit.Register(Domain{}) }

// Domain is the smzdm driver.
type Domain struct{}

// Info describes the scheme, hostnames, and binary identity.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "smzdm",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "smzdm",
			Short:  "A command line for SMZDM deals.",
			Long: `A command line for SMZDM deals.

smzdm reads public SMZDM (什么值得买) data over plain HTTPS and prints output
that pipes into the rest of your tools. No API key or account required.`,
			Site: Host,
			Repo: "https://github.com/tamnd/smzdm-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{Name: "search", Group: "read", List: true,
		Summary: "Search SMZDM deals by keyword",
		Args:    []kit.Arg{{Name: "query", Help: "search query"}},
	}, listSearch)
}

// newClient builds the client from kit config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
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
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type searchInput struct {
	Query  string  `kit:"arg" help:"search query"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func listSearch(ctx context.Context, in searchInput, emit func(*Deal) error) error {
	deals, err := in.Client.Search(ctx, in.Query, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for _, d := range deals {
		if err := emit(d); err != nil {
			return err
		}
	}
	return nil
}

// Classify turns any accepted input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	if m := dealIDRE.FindStringSubmatch(input); m != nil {
		return "deal", m[1], nil
	}
	return "", "", errs.Usage("unrecognized smzdm reference: %q", input)
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	if uriType != "deal" {
		return "", errs.Usage("smzdm has no resource type %q", uriType)
	}
	return fmt.Sprintf("%s/p/%s/", BaseURL, id), nil
}

// mapErr converts a library error into the kit error kind.
func mapErr(err error) error {
	return err
}
