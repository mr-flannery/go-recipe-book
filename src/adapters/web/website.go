package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"go.opentelemetry.io/otel"
)

var tracer = otel.Tracer("extraction")

var (
	ErrFetchFailed = errors.New("failed to fetch website")
	ErrNoArchive   = errors.New("no archive found")
)

const maxContentSize = 5 * 1024 * 1024 // 5MB

// Fetcher implements extraction.WebsiteFetcher.
type Fetcher struct {
	client *http.Client
}

func NewFetcher() *Fetcher {
	return newFetcher(isPublicAddress)
}

func newFetcher(isAllowedAddress func(netip.Addr) bool) *Fetcher {
	return &Fetcher{client: &http.Client{
		Timeout:   30 * time.Second,
		Transport: newTransport(isAllowedAddress),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}}
}

// Fetch falls back to the most recent Wayback Machine snapshot if the direct
// fetch fails for any reason.
func (f *Fetcher) Fetch(ctx context.Context, websiteURL string) (extraction.WebPage, error) {
	ctx, span := tracer.Start(ctx, "extraction.fetch_website")
	defer span.End()

	content, directErr := f.fetchURL(ctx, websiteURL)
	if directErr == nil {
		return extraction.WebPage{URL: websiteURL, Content: content}, nil
	}
	if errors.Is(directErr, extraction.ErrBlockedAddress) {
		return extraction.WebPage{}, directErr
	}

	archiveURL, archiveErr := f.lookupWaybackURL(ctx, websiteURL)
	if archiveErr != nil {
		return extraction.WebPage{}, fmt.Errorf("%w (wayback lookup also failed: %v)", directErr, archiveErr)
	}

	content, archiveFetchErr := f.fetchURL(ctx, archiveURL)
	if archiveFetchErr != nil {
		return extraction.WebPage{}, fmt.Errorf("%w (wayback fetch also failed: %v)", directErr, archiveFetchErr)
	}

	return extraction.WebPage{URL: archiveURL, Content: content}, nil
}

// fetchURL performs the actual HTTP fetch of a single URL and returns
// the extracted text content. All errors include the URL for context.
func (f *Fetcher) fetchURL(ctx context.Context, websiteURL string) (string, error) {
	parsedURL, err := url.Parse(websiteURL)
	if err != nil {
		return "", extraction.ErrInvalidURL
	}

	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return "", extraction.ErrInvalidURL
	}

	if parsedURL.Host == "" {
		return "", extraction.ErrInvalidURL
	}

	req, err := http.NewRequestWithContext(ctx, "GET", websiteURL, nil)
	if err != nil {
		return "", fmt.Errorf("%w %s: %v", ErrFetchFailed, websiteURL, err)
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9,de;q=0.8")

	resp, err := f.client.Do(req)
	if errors.Is(err, extraction.ErrBlockedAddress) {
		return "", fmt.Errorf("%w %s: %w", ErrFetchFailed, websiteURL, extraction.ErrBlockedAddress)
	}
	if err != nil {
		return "", extraction.TechnicalErrorf("%w %s: %v", ErrFetchFailed, websiteURL, err)
	}
	defer resp.Body.Close()

	finalURL := resp.Request.URL.String()
	urlContext := websiteURL
	if finalURL != websiteURL {
		urlContext = fmt.Sprintf("%s (redirected to %s)", websiteURL, finalURL)
	}

	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
			return "", fmt.Errorf("%w %s: %w (status %d)", ErrFetchFailed, urlContext, extraction.ErrPageNotFound, resp.StatusCode)
		}
		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			return "", fmt.Errorf("%w %s: status %d", ErrFetchFailed, urlContext, resp.StatusCode)
		}
		return "", extraction.TechnicalErrorf("%w %s: status %d", ErrFetchFailed, urlContext, resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	if !strings.Contains(contentType, "text/html") && !strings.Contains(contentType, "application/xhtml") {
		return "", fmt.Errorf("%w %s: %w (content-type: %s)", ErrFetchFailed, urlContext, extraction.ErrNotHTML, contentType)
	}

	limitedReader := io.LimitReader(resp.Body, maxContentSize+1)
	body, err := io.ReadAll(limitedReader)
	if err != nil {
		return "", extraction.TechnicalErrorf("%w %s: %v", ErrFetchFailed, urlContext, err)
	}

	if len(body) > maxContentSize {
		return "", extraction.ErrContentTooLarge
	}

	return extractTextContent(string(body)), nil
}

// lookupWaybackURL queries the Wayback Machine CDX API for the most recent
// successful snapshot of the given URL and returns the playback URL.
func (f *Fetcher) lookupWaybackURL(ctx context.Context, originalURL string) (string, error) {
	cdxURL := fmt.Sprintf(
		"https://web.archive.org/cdx/search/cdx?url=%s&output=json&limit=1&fl=timestamp,statuscode&filter=statuscode:200&from=20200101&to=&collapse=digest&fastLatest=true",
		url.QueryEscape(originalURL),
	)

	req, err := http.NewRequestWithContext(ctx, "GET", cdxURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create CDX API request: %w", err)
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("CDX API request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("CDX API returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return "", fmt.Errorf("failed to read CDX API response: %w", err)
	}

	// CDX JSON format: [["timestamp","statuscode"], ["20240101120000","200"], ...]
	// First element is the header row.
	var rows [][]string
	if err := json.Unmarshal(body, &rows); err != nil {
		return "", fmt.Errorf("failed to parse CDX API response: %w", err)
	}

	// rows[0] is the header; rows[1] is the first (most recent) result.
	if len(rows) < 2 {
		return "", ErrNoArchive
	}

	timestamp := rows[1][0]
	archiveURL := fmt.Sprintf("https://web.archive.org/web/%sid_/%s", timestamp, originalURL)
	return archiveURL, nil
}

func extractTextContent(htmlContent string) string {
	content := htmlContent

	content = removeHTMLComments(content)
	content = removeTag(content, "script")
	content = removeTag(content, "style")
	content = removeTag(content, "nav")
	content = removeTag(content, "header")
	content = removeTag(content, "footer")
	content = removeTag(content, "aside")
	content = removeTag(content, "noscript")

	mainContent := extractMainContent(content)
	if mainContent != "" {
		content = mainContent
	}

	content = stripHTMLTags(content)
	content = decodeHTMLEntities(content)
	content = normalizeWhitespace(content)

	return content
}

func removeHTMLComments(content string) string {
	re := regexp.MustCompile(`<!--[\s\S]*?-->`)
	return re.ReplaceAllString(content, "")
}

func removeTag(content string, tagName string) string {
	re := regexp.MustCompile(fmt.Sprintf(`(?i)<%s[^>]*>[\s\S]*?</%s>`, tagName, tagName))
	return re.ReplaceAllString(content, "")
}

func extractMainContent(content string) string {
	patterns := []string{
		`(?i)<article[^>]*>([\s\S]*?)</article>`,
		`(?i)<main[^>]*>([\s\S]*?)</main>`,
		`(?i)<div[^>]*class="[^"]*recipe[^"]*"[^>]*>([\s\S]*?)</div>`,
		`(?i)<div[^>]*class="[^"]*content[^"]*"[^>]*>([\s\S]*?)</div>`,
	}

	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		if matches := re.FindStringSubmatch(content); len(matches) > 1 {
			return matches[1]
		}
	}

	return ""
}

func stripHTMLTags(content string) string {
	blockTags := regexp.MustCompile(`(?i)</(p|div|br|h[1-6]|li|tr)>`)
	content = blockTags.ReplaceAllString(content, "\n")

	brTags := regexp.MustCompile(`(?i)<br\s*/?>`)
	content = brTags.ReplaceAllString(content, "\n")

	allTags := regexp.MustCompile(`<[^>]+>`)
	return allTags.ReplaceAllString(content, "")
}

func decodeHTMLEntities(content string) string {
	replacements := map[string]string{
		"&nbsp;":   " ",
		"&amp;":    "&",
		"&lt;":     "<",
		"&gt;":     ">",
		"&quot;":   "\"",
		"&#39;":    "'",
		"&apos;":   "'",
		"&ndash;":  "-",
		"&mdash;":  "-",
		"&deg;":    "°",
		"&frac12;": "½",
		"&frac14;": "¼",
		"&frac34;": "¾",
	}

	for entity, replacement := range replacements {
		content = strings.ReplaceAll(content, entity, replacement)
	}

	numericEntity := regexp.MustCompile(`&#(\d+);`)
	content = numericEntity.ReplaceAllStringFunc(content, func(match string) string {
		var num int
		fmt.Sscanf(match, "&#%d;", &num)
		if num > 0 && num < 65536 {
			return string(rune(num))
		}
		return match
	})

	return content
}

func normalizeWhitespace(content string) string {
	multipleSpaces := regexp.MustCompile(`[ \t]+`)
	content = multipleSpaces.ReplaceAllString(content, " ")

	multipleNewlines := regexp.MustCompile(`\n{3,}`)
	content = multipleNewlines.ReplaceAllString(content, "\n\n")

	lines := strings.Split(content, "\n")
	var trimmedLines []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			trimmedLines = append(trimmedLines, trimmed)
		}
	}

	return strings.Join(trimmedLines, "\n")
}
