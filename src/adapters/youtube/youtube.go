package youtube

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"go.opentelemetry.io/otel"
)

var tracer = otel.Tracer("extraction")

// errVideoUnavailable is guessed from the page, unlike extraction.ErrVideoNotFound. It
// may just mean that YouTube blocked the request.
var errVideoUnavailable = errors.New("video is unavailable or does not exist")

// Source implements extraction.VideoSource.
type Source struct {
	// The URLs can be changed for tests.
	BaseURL    string
	APIBaseURL string
	apiKey     string
	client     *http.Client
}

func NewSource(apiKey string) *Source {
	return &Source{
		BaseURL:    "https://www.youtube.com",
		APIBaseURL: "https://www.googleapis.com/youtube/v3",
		apiKey:     apiKey,
		client:     &http.Client{Timeout: 30 * time.Second},
	}
}

type transcriptSegment struct {
	Text     string
	Start    float64
	Duration float64
}

func (s *Source) Transcript(ctx context.Context, videoID string, languages []string) (string, error) {
	ctx, span := tracer.Start(ctx, "extraction.fetch_transcript")
	defer span.End()

	captionURL, err := s.getCaptionTrackURL(ctx, videoID, languages)
	if err != nil {
		return "", err
	}

	segments, err := s.fetchAndParseTranscript(ctx, captionURL)
	if err != nil {
		return "", err
	}

	return formatTranscriptAsText(segments), nil
}

func (s *Source) fetchVideoPage(ctx context.Context, videoID string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/watch?v=%s", s.BaseURL, videoID), nil)
	if err != nil {
		return "", err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", extraction.TechnicalErrorf("failed to fetch video page: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", extraction.TechnicalErrorf("video page returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read video page: %w", err)
	}
	return string(body), nil
}

func (s *Source) getCaptionTrackURL(ctx context.Context, videoID string, languages []string) (string, error) {
	pageContent, err := s.fetchVideoPage(ctx, videoID)
	if err != nil {
		return "", err
	}

	if strings.Contains(pageContent, "This video isn't available") {
		return "", errVideoUnavailable
	}

	captionTracks, err := extractCaptionTracks(pageContent)
	if err != nil {
		return "", err
	}

	if len(captionTracks) == 0 {
		return "", extraction.ErrNoCaptions
	}

	selectedTrack := selectBestTrack(captionTracks, languages)
	if selectedTrack == nil {
		selectedTrack = &captionTracks[0]
	}

	return selectedTrack.BaseURL, nil
}

type captionTrack struct {
	BaseURL      string `json:"baseUrl"`
	LanguageCode string `json:"languageCode"`
	Kind         string `json:"kind"`
	IsTranslated bool   `json:"isTranslatable"`
}

func extractCaptionTracks(pageContent string) ([]captionTrack, error) {
	captionsRegexp := regexp.MustCompile(`"captions"\s*:\s*(\{[^}]*"playerCaptionsTracklistRenderer"[^}]*\})`)
	matches := captionsRegexp.FindStringSubmatch(pageContent)

	if len(matches) < 2 {
		tracklistRegexp := regexp.MustCompile(`"captionTracks"\s*:\s*(\[[^\]]*\])`)
		trackMatches := tracklistRegexp.FindStringSubmatch(pageContent)
		if len(trackMatches) < 2 {
			return nil, extraction.ErrNoCaptions
		}

		var tracks []captionTrack
		if err := json.Unmarshal([]byte(trackMatches[1]), &tracks); err != nil {
			return nil, fmt.Errorf("failed to parse caption tracks: %w", err)
		}
		return tracks, nil
	}

	tracksJSON := matches[1]
	tracklistRegexp := regexp.MustCompile(`"captionTracks"\s*:\s*(\[[^\]]*\])`)
	trackMatches := tracklistRegexp.FindStringSubmatch(tracksJSON)
	if len(trackMatches) < 2 {
		return nil, extraction.ErrNoCaptions
	}

	var tracks []captionTrack
	if err := json.Unmarshal([]byte(trackMatches[1]), &tracks); err != nil {
		return nil, fmt.Errorf("failed to parse caption tracks: %w", err)
	}

	return tracks, nil
}

func selectBestTrack(tracks []captionTrack, preferredLangs []string) *captionTrack {
	for _, lang := range preferredLangs {
		for i := range tracks {
			if tracks[i].LanguageCode == lang && tracks[i].Kind != "asr" {
				return &tracks[i]
			}
		}
	}

	for _, lang := range preferredLangs {
		for i := range tracks {
			if tracks[i].LanguageCode == lang {
				return &tracks[i]
			}
		}
	}

	for _, lang := range preferredLangs {
		for i := range tracks {
			if strings.HasPrefix(tracks[i].LanguageCode, lang) {
				return &tracks[i]
			}
		}
	}

	return nil
}

type xmlTranscript struct {
	XMLName xml.Name  `xml:"transcript"`
	Texts   []xmlText `xml:"text"`
}

type xmlText struct {
	Start    string `xml:"start,attr"`
	Duration string `xml:"dur,attr"`
	Text     string `xml:",chardata"`
}

func (s *Source) fetchAndParseTranscript(ctx context.Context, captionURL string) ([]transcriptSegment, error) {
	parsedURL, err := url.Parse(captionURL)
	if err != nil {
		return nil, err
	}
	query := parsedURL.Query()
	query.Set("fmt", "srv3")
	parsedURL.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, "GET", parsedURL.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, extraction.TechnicalErrorf("failed to fetch transcript: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, extraction.TechnicalErrorf("transcript fetch returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read transcript: %w", err)
	}

	var transcript xmlTranscript
	if err := xml.Unmarshal(body, &transcript); err != nil {
		return nil, fmt.Errorf("failed to parse transcript XML: %w", err)
	}

	var segments []transcriptSegment
	for _, text := range transcript.Texts {
		var start, dur float64
		fmt.Sscanf(text.Start, "%f", &start)
		fmt.Sscanf(text.Duration, "%f", &dur)

		cleanedText := html.UnescapeString(text.Text)
		cleanedText = strings.TrimSpace(cleanedText)

		if cleanedText != "" {
			segments = append(segments, transcriptSegment{
				Text:     cleanedText,
				Start:    start,
				Duration: dur,
			})
		}
	}

	return segments, nil
}

func formatTranscriptAsText(segments []transcriptSegment) string {
	var builder strings.Builder
	var prevText string

	for _, seg := range segments {
		if seg.Text != prevText {
			if builder.Len() > 0 {
				builder.WriteString("\n")
			}
			builder.WriteString(seg.Text)
			prevText = seg.Text
		}
	}

	return builder.String()
}

// Metadata prefers the YouTube Data API, because YouTube often blocks page
// requests from datacenter IPs. It reads the video page if there is no API key
// or the API call fails.
func (s *Source) Metadata(ctx context.Context, videoID string) (extraction.VideoMetadata, error) {
	ctx, span := tracer.Start(ctx, "extraction.fetch_video_metadata")
	defer span.End()

	if s.apiKey == "" {
		return s.fetchMetadataFromPage(ctx, videoID)
	}

	metadata, err := s.fetchMetadataFromAPI(ctx, videoID)
	if err == nil || errors.Is(err, extraction.ErrVideoNotFound) {
		return metadata, err
	}

	slog.Warn("YouTube Data API request failed, falling back to video page", "video_id", videoID, "error", err)
	return s.fetchMetadataFromPage(ctx, videoID)
}

func (s *Source) fetchMetadataFromAPI(ctx context.Context, videoID string) (extraction.VideoMetadata, error) {
	var metadata extraction.VideoMetadata
	req, err := http.NewRequestWithContext(ctx, "GET", s.APIBaseURL+"/videos?part=snippet&id="+url.QueryEscape(videoID), nil)
	if err != nil {
		return metadata, err
	}
	// Sent as a header because request URLs end up in error messages.
	req.Header.Set("X-Goog-Api-Key", s.apiKey)

	resp, err := s.client.Do(req)
	if err != nil {
		return metadata, extraction.TechnicalErrorf("failed to call YouTube Data API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return metadata, extraction.TechnicalErrorf("YouTube Data API returned status %d", resp.StatusCode)
	}

	var result struct {
		Items []struct {
			Snippet struct {
				Title       string `json:"title"`
				Description string `json:"description"`
			} `json:"snippet"`
		} `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return metadata, fmt.Errorf("failed to parse YouTube Data API response: %w", err)
	}
	if len(result.Items) == 0 {
		return metadata, extraction.ErrVideoNotFound
	}

	snippet := result.Items[0].Snippet
	return extraction.VideoMetadata{Title: snippet.Title, Description: snippet.Description}, nil
}

func (s *Source) fetchMetadataFromPage(ctx context.Context, videoID string) (extraction.VideoMetadata, error) {
	pageContent, err := s.fetchVideoPage(ctx, videoID)
	if err != nil {
		return extraction.VideoMetadata{}, err
	}

	if strings.Contains(pageContent, "Video unavailable") ||
		strings.Contains(pageContent, "This video isn't available") {
		return extraction.VideoMetadata{}, errVideoUnavailable
	}

	return extractMetadataFromPage(pageContent), nil
}

func extractMetadataFromPage(pageContent string) extraction.VideoMetadata {
	var metadata extraction.VideoMetadata

	titleRegexp := regexp.MustCompile(`"title"\s*:\s*"([^"]*)"`)
	if matches := titleRegexp.FindStringSubmatch(pageContent); len(matches) > 1 {
		metadata.Title = unescapeJSONString(matches[1])
	}

	descRegexp := regexp.MustCompile(`"shortDescription"\s*:\s*"([^"]*)"`)
	if matches := descRegexp.FindStringSubmatch(pageContent); len(matches) > 1 {
		metadata.Description = unescapeJSONString(matches[1])
	}

	return metadata
}

func unescapeJSONString(s string) string {
	s = strings.ReplaceAll(s, "\\n", "\n")
	s = strings.ReplaceAll(s, "\\r", "\r")
	s = strings.ReplaceAll(s, "\\t", "\t")
	s = strings.ReplaceAll(s, "\\\"", "\"")
	s = strings.ReplaceAll(s, "\\/", "/")
	s = strings.ReplaceAll(s, "\\\\", "\\")
	return s
}
