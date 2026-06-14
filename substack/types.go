package substack

// Post is the record emitted for the feed command.
type Post struct {
	Rank     int    `json:"rank"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	PostDate string `json:"post_date"`
	Slug     string `json:"slug"`
	URL      string `json:"url"`
	Type     string `json:"type"`
}

// wirePost is the JSON shape returned by the Substack API.
type wirePost struct {
	Title        string `json:"title"`
	Subtitle     string `json:"subtitle"`
	PostDate     string `json:"post_date"`
	Slug         string `json:"slug"`
	CanonicalURL string `json:"canonical_url"`
	Type         string `json:"type"`
}

func wireToPosts(ws []wirePost) []Post {
	out := make([]Post, 0, len(ws))
	for i, w := range ws {
		date := w.PostDate
		if len(date) > 10 {
			date = date[:10]
		}
		out = append(out, Post{
			Rank:     i + 1,
			Title:    w.Title,
			Subtitle: w.Subtitle,
			PostDate: date,
			Slug:     w.Slug,
			URL:      w.CanonicalURL,
			Type:     w.Type,
		})
	}
	return out
}
