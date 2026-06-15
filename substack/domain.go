package substack

import (
	"context"

	"github.com/tamnd/any-cli/kit"
)

func init() { kit.Register(Domain{}) }

// Domain is the substack kit driver. It carries no state; the per-run Client
// is built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "substack",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "substack",
			Short:  "A command line for Substack newsletters.",
			Long: `A command line for Substack newsletters.

Fetch recent posts from any Substack publication or search for publications
by topic. No API key required.`,
			Site: "https://" + Host,
			Repo: "https://github.com/tamnd/substack-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// feed: list recent posts from a Substack publication.
	kit.Handle(app, kit.OpMeta{
		Name:    "feed",
		Group:   "read",
		List:    true,
		URIType: "post",
		Summary: "List recent posts from a Substack publication",
		Args:    []kit.Arg{{Name: "publication", Help: "publication slug (e.g. astralcodexten, stratechery)"}},
	}, feedCmd)

	// search: search for Substack publications by query.
	kit.Handle(app, kit.OpMeta{
		Name:    "search",
		Group:   "read",
		List:    true,
		URIType: "publication",
		Summary: "Search for Substack publications",
		Args:    []kit.Arg{{Name: "query", Help: "search query (e.g. technology, finance)"}},
	}, searchCmd)
}

func newClient(_ context.Context, cfg kit.Config) (any, error) {
	dcfg := DefaultConfig()
	if cfg.UserAgent != "" {
		dcfg.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		dcfg.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		dcfg.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		dcfg.Timeout = cfg.Timeout
	}
	return NewClient(dcfg), nil
}

type feedIn struct {
	Publication string  `kit:"arg" help:"publication slug (e.g. astralcodexten, stratechery)"`
	Limit       int     `kit:"flag,inherit" help:"max results"`
	Client      *Client `kit:"inject"`
}

func feedCmd(ctx context.Context, in feedIn, emit func(*Post) error) error {
	posts, err := in.Client.Feed(ctx, in.Publication, in.Limit)
	if err != nil {
		return err
	}
	for i := range posts {
		if err := emit(&posts[i]); err != nil {
			return err
		}
	}
	return nil
}

type searchIn struct {
	Query  string  `kit:"arg" help:"search query (e.g. technology, finance)"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

func searchCmd(ctx context.Context, in searchIn, emit func(*Publication) error) error {
	pubs, err := in.Client.Search(ctx, in.Query, in.Limit)
	if err != nil {
		return err
	}
	for i := range pubs {
		if err := emit(&pubs[i]); err != nil {
			return err
		}
	}
	return nil
}
