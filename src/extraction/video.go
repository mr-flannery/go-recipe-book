package extraction

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

type VideoMetadata struct {
	Title       string
	Description string
}

var (
	videoIDRegexp     = regexp.MustCompile(`^[a-zA-Z0-9_-]{11}$`)
	youTubeHosts      = []string{"youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtube-nocookie.com", "www.youtube-nocookie.com"}
	youTubePathStarts = []string{"watch", "embed", "v", "e", "shorts", "live"}
)

// ParseVideoID returns the ID of the YouTube video that a URL links to. The URL may lack the scheme.
func ParseVideoID(videoURL string) (string, error) {
	if !strings.Contains(videoURL, "://") {
		videoURL = "https://" + videoURL
	}
	link, err := url.Parse(videoURL)
	if err != nil || (link.Scheme != "http" && link.Scheme != "https") {
		return "", ErrInvalidVideoURL
	}

	host := strings.ToLower(link.Hostname())
	first, rest, _ := strings.Cut(strings.Trim(link.Path, "/"), "/")
	var videoID string
	switch {
	case host == "youtu.be" || host == "www.youtu.be":
		videoID = first
	case !slices.Contains(youTubeHosts, host):
		return "", ErrInvalidVideoURL
	case first == "watch" && rest == "":
		videoID = link.Query().Get("v")
	case slices.Contains(youTubePathStarts, first):
		videoID, _, _ = strings.Cut(rest, "/")
	}
	// Links with parameters after "&" instead of "?" work on YouTube, too.
	videoID, _, _ = strings.Cut(videoID, "&")
	if !videoIDRegexp.MatchString(videoID) {
		return "", ErrInvalidVideoURL
	}
	return videoID, nil
}

var recipeURLPatterns = []*regexp.Regexp{
	regexp.MustCompile(`https?://[^\s<>"]+(?:recipe|rezept)[^\s<>"]*`),
	regexp.MustCompile(`https?://[^\s<>"]*(?:allrecipes|food\.com|epicurious|seriouseats|bonappetit|delish|tasty|cookpad|chefkoch|kitchen)[^\s<>"]*`),
}

// findRecipeLinks returns the links in a video description that probably lead to the recipe.
func findRecipeLinks(description string) []string {
	seen := make(map[string]bool)
	var links []string

	for _, pattern := range recipeURLPatterns {
		for _, match := range pattern.FindAllString(description, -1) {
			match = strings.TrimRight(match, ".,;:!?)")
			if !seen[match] {
				seen[match] = true
				links = append(links, match)
			}
		}
	}

	return links
}
