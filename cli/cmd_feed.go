package cli

import (
	"github.com/spf13/cobra"
)

// feedCmd returns the feed command.
func (a *App) feedCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "feed <newsletter>",
		Short: "List recent posts from a Substack newsletter",
		Long: `feed fetches recent posts from a Substack newsletter.

The newsletter argument is the Substack slug (subdomain). For example:
  substack feed astralcodexten
fetches https://astralcodexten.substack.com/api/v1/posts

Newsletters with custom domains are followed via redirect automatically.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			newsletter := args[0]
			n := a.effectiveLimit(20)
			a.progressf("fetching %d posts from %s...", n, newsletter)
			posts, err := a.client.Feed(cmd.Context(), newsletter, n)
			if err != nil {
				return mapFetchErr(err)
			}
			// Truncate subtitle to 100 chars for display.
			type displayPost struct {
				Rank     int    `json:"rank"`
				Title    string `json:"title"`
				Subtitle string `json:"subtitle"`
				PostDate string `json:"post_date"`
				Slug     string `json:"slug"`
				URL      string `json:"url"`
				Type     string `json:"type"`
			}
			dp := make([]displayPost, 0, len(posts))
			for _, p := range posts {
				sub := p.Subtitle
				if len([]rune(sub)) > 100 {
					rs := []rune(sub)
					sub = string(rs[:99]) + "..."
				}
				dp = append(dp, displayPost{
					Rank:     p.Rank,
					Title:    p.Title,
					Subtitle: sub,
					PostDate: p.PostDate,
					Slug:     p.Slug,
					URL:      p.URL,
					Type:     p.Type,
				})
			}
			return a.renderOrEmpty(dp, len(dp))
		},
	}
	return cmd
}
