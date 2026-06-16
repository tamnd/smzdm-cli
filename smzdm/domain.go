// Package smzdm exposes the smzdm kit Domain.
package smzdm

import (
	"context"
	"errors"
	"fmt"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

func init() { kit.Register(Domain{}) }

// Domain is the smzdm driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, hosts, and identity.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "smzdm",
		Hosts:  []string{Host, "www.smzdm.com", "search.smzdm.com"},
		Identity: kit.Identity{
			Binary: "smzdm",
			Short:  "Browse smzdm deals and hot offers",
			Long: `smzdm turns smzdm.com into a fast, scriptable command line.

Read hot deals from the RSS feed and search for products from China's largest
deals aggregator. No API key required.

Note: smzdm.com uses WAF protection that blocks some datacenter IPs.
If you see a WAF error, try running from a residential network.

Quick start:
  smzdm hot                 list hot deals from RSS feed
  smzdm hot -n 20           list 20 hot deals
  smzdm search iphone       search for iPhone deals
  smzdm hot -o jsonl        hot deals as newline-delimited JSON`,
			Site: Host,
			Repo: "https://github.com/tamnd/smzdm-cli",
		},
	}
}

// Register installs the client factory and the smzdm operations onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:    "hot",
		Group:   "deals",
		Summary: "List hot deals from smzdm.com RSS feed",
	}, listHot)

	kit.Handle(app, kit.OpMeta{
		Name:    "search",
		Group:   "deals",
		Summary: "Search for deals on smzdm.com",
		Args:    []kit.Arg{{Name: "query", Help: "search query"}},
	}, searchDeals)
}

// newClient builds a Client from the resolved kit Config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.cfg.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.cfg.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.cfg.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.cfg.Timeout = cfg.Timeout
		c.http.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- input structs ---

type hotInput struct {
	Limit  int     `kit:"flag,inherit" help:"max deals to show" default:"10"`
	Client *Client `kit:"inject"`
}

type searchInput struct {
	Query  string  `kit:"arg" help:"search query"`
	Limit  int     `kit:"flag,inherit" help:"max results to show" default:"10"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func listHot(ctx context.Context, in hotInput, emit func(Deal) error) error {
	deals, err := in.Client.HotDeals(ctx, in.Limit)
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

func searchDeals(ctx context.Context, in searchInput, emit func(Deal) error) error {
	if in.Query == "" {
		return errs.Usage("smzdm search: query is required")
	}
	deals, err := in.Client.SearchDeals(ctx, in.Query, in.Limit)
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

// --- Resolver ---

// Classify turns any input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	if input == "" {
		return "", "", errs.Usage("smzdm: empty input")
	}
	return "deal", input, nil
}

// Locate returns the canonical URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "deal":
		return fmt.Sprintf("https://www.smzdm.com/p/%s/", id), nil
	default:
		return "", errs.Usage("smzdm has no resource type %q", uriType)
	}
}

// mapErr converts library errors to kit error types with appropriate exit codes.
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrWAF) {
		return errs.NoResults("%s", err.Error())
	}
	if errors.Is(err, ErrNotFound) {
		return errs.NotFound("%s", err.Error())
	}
	return err
}
