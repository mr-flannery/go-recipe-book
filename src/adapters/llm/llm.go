package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

const (
	openRouterURL = "https://openrouter.ai/api/v1/chat/completions"
	defaultModel  = "google/gemini-2.5-flash-lite"

	// The default model converts units, drops quantities and mistranslates words.
	translationModel = "openai/gpt-6-luna"

	// The only Gemini provider that accepts YouTube URLs; Vertex AI does not.
	youtubeURLProvider = "google-ai-studio"
)

var tracer = otel.Tracer("extraction")

// Client implements extraction.RecipeExtractor and recipes.Translator with OpenRouter.
type Client struct {
	// BaseURL can be changed for tests.
	BaseURL    string
	apiKey     string
	httpClient *http.Client
}

func NewClient(apiKey string) *Client {
	return &Client{
		BaseURL: openRouterURL,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
	Provider *provider     `json:"provider,omitempty"`
}

type provider struct {
	Only []string `json:"only"`
}

type chatMessage struct {
	Role    string        `json:"role"`
	Content []contentPart `json:"content"`
}

type contentPart struct {
	Type       string      `json:"type"`
	Text       string      `json:"text,omitempty"`
	ImageURL   *imageURL   `json:"image_url,omitempty"`
	InputAudio *inputAudio `json:"input_audio,omitempty"`
	VideoURL   *videoURL   `json:"video_url,omitempty"`
}

type videoURL struct {
	URL string `json:"url"`
}

type imageURL struct {
	URL string `json:"url"`
}

type inputAudio struct {
	Data   string `json:"data"`
	Format string `json:"format"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	} `json:"error"`
}

func (c *Client) FromWebsite(ctx context.Context, content string) (string, *extraction.ExtractedRecipe, error) {
	return c.extract(ctx, "website", request(buildPrompt("website HTML content", content)))
}

func (c *Client) FromTranscript(ctx context.Context, transcript string, about extraction.VideoContext) (string, *extraction.ExtractedRecipe, error) {
	content := transcript
	if videoContext := describeVideo(about); videoContext != "" {
		content = videoContext + sectionSeparator + "Video transcript:\n" + transcript
	}
	return c.extract(ctx, "transcript", request(buildPrompt("video transcript", content)))
}

func (c *Client) FromImage(ctx context.Context, image []byte) (string, *extraction.ExtractedRecipe, error) {
	dataURL := fmt.Sprintf("data:%s;base64,%s", detectMimeType(image), base64.StdEncoding.EncodeToString(image))
	return c.extract(ctx, "image", request(buildPrompt("image", ""),
		contentPart{Type: "image_url", ImageURL: &imageURL{URL: dataURL}}))
}

func (c *Client) FromAudio(ctx context.Context, mp3 []byte, about extraction.VideoContext) (string, *extraction.ExtractedRecipe, error) {
	return c.extract(ctx, "audio", request(buildMediaPrompt("audio of a cooking video. Listen", describeVideo(about)),
		contentPart{Type: "input_audio", InputAudio: &inputAudio{Data: base64.StdEncoding.EncodeToString(mp3), Format: "mp3"}}))
}

// FromVideoLink lets Google fetch the video, so it works even when YouTube blocks
// requests from this server.
func (c *Client) FromVideoLink(ctx context.Context, videoID string, about extraction.VideoContext) (string, *extraction.ExtractedRecipe, error) {
	prompt := buildMediaPrompt("cooking video. Watch and listen", describeVideo(about)) +
		"\n\nIf you cannot access the video, return an empty title instead of guessing."

	r := request(prompt, contentPart{Type: "video_url", VideoURL: &videoURL{URL: "https://www.youtube.com/watch?v=" + videoID}})
	r.Provider = &provider{Only: []string{youtubeURLProvider}}
	return c.extract(ctx, "video_link", r)
}

func request(prompt string, attachments ...contentPart) chatRequest {
	return chatRequest{
		Model: defaultModel,
		Messages: []chatMessage{
			{Role: "user", Content: append([]contentPart{{Type: "text", Text: prompt}}, attachments...)},
		},
	}
}

func (c *Client) extract(ctx context.Context, source string, request chatRequest) (string, *extraction.ExtractedRecipe, error) {
	ctx, span := tracer.Start(ctx, "extraction.llm_extract")
	defer span.End()
	span.SetAttributes(attribute.String("extraction.source", source))

	prompt := request.Messages[0].Content[0].Text
	responseText, err := c.sendRequest(ctx, request)
	if err != nil {
		return prompt, nil, err
	}
	recipe, err := parseRecipeResponse(responseText)
	return prompt, recipe, err
}

const videoContextGuidance = `The video description below is the primary source. If it contains a recipe, use its ingredients, quantities and steps, and prefer them where the sources disagree. Use what is said or shown in the video to add details the description lacks, such as techniques, timings, visual cues and tips. Ignore advertising and links.`

const sectionSeparator = "\n\n---\n\n"

func describeVideo(video extraction.VideoContext) string {
	if video.Description == "" {
		return ""
	}

	parts := []string{videoContextGuidance}
	if video.Title != "" {
		parts = append(parts, "Video title: "+video.Title)
	}
	parts = append(parts, "Video description:\n"+video.Description)
	for _, page := range video.LinkedPages {
		parts = append(parts, fmt.Sprintf("Recipe from linked page (%s):\n%s", page.URL, page.Content))
	}
	return strings.Join(parts, sectionSeparator)
}

func (c *Client) sendRequest(ctx context.Context, request chatRequest) (string, error) {
	jsonBody, err := json.Marshal(request)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL, bytes.NewReader(jsonBody))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("HTTP-Referer", "https://recipe-book.app")
	req.Header.Set("X-Title", "Recipe Book")

	retryCount := 0
	maxRetries := 2

	var resp *http.Response
	for {
		var err error
		resp, err = c.httpClient.Do(req)
		if err != nil {
			return "", extraction.TechnicalErrorf("request failed: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusOK {
			break
		}

		if retryCount < maxRetries && (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500) {
			retryCount++
			time.Sleep(time.Duration(retryCount) * time.Second)
			continue
		}

		body, _ := io.ReadAll(resp.Body)
		return "", extraction.TechnicalErrorf("OpenRouter API returned status %d: %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", extraction.TechnicalErrorf("failed to read response: %w", err)
	}

	var chatResp chatResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}

	if chatResp.Error != nil {
		return "", extraction.TechnicalErrorf("API error: %s", chatResp.Error.Message)
	}

	if len(chatResp.Choices) == 0 {
		return "", extraction.TechnicalErrorf("no response choices returned")
	}

	return chatResp.Choices[0].Message.Content, nil
}

func buildMediaPrompt(media, additionalContext string) string {
	prompt := fmt.Sprintf(`Extract a recipe from the attached %s carefully to identify all ingredients, quantities, and cooking steps. Return the result as valid JSON only, with no additional text.

## Output Format

{
  "title": "Recipe title",
  "description": "1-2 sentence description of the dish",
  "ingredients_md": "Markdown bullet list of ingredients with quantities",
  "instructions_md": "Markdown numbered list of steps",
  "prep_time_minutes": <integer or null if unknown>,
  "cook_time_minutes": <integer or null if unknown>,
  "calories_per_serving": <integer or null if unknown>,
  "suggested_tags": ["tag1", "tag2"],
  "confidence": <0.0 to 1.0>,
  "confidence_notes": "Any issues, uncertainties, or assumptions made"
}

## Rules

### Ingredients (ingredients_md)
- Use markdown bullet list format: "- 250g flour"
- Include quantity, unit, and ingredient name
- Prefer metric units (g, ml, °C) but preserve original if clearly imperial
- One ingredient per line
- Include preparation notes in parentheses: "- 2 onions (finely diced)"

### Instructions (instructions_md)
- Use markdown numbered list: "1. Preheat oven to 180°C"
- Each step should be a single, clear action
- Preserve the original order
- Include temperatures, times, and visual cues where mentioned

### Metadata
- prep_time_minutes: Time for preparation before cooking starts
- cook_time_minutes: Active cooking/baking time
- calories_per_serving: Per single serving, if mentioned or calculable
- Use null if information is not available or cannot be reasonably inferred

### Tags
- Suggest 2-5 relevant tags based on the recipe
- Use lowercase, single words or hyphenated phrases
- Examples: "vegetarian", "quick-meal", "german", "dessert", "one-pot"

### Confidence
- 1.0: Perfect extraction, all information clear
- 0.8-0.9: Minor uncertainties (e.g., portion size unclear)
- 0.6-0.7: Some information missing or ambiguous
- Below 0.6: Significant issues, recommend manual review
- Always explain any uncertainties in confidence_notes

### Language
- Output in the same language as the audio
- If source is German, output German text
- If source is English, output English text

### Missing recipe
- If the source does not contain a recipe, set "title" to an empty string. Never invent one.`, media)

	if additionalContext != "" {
		prompt += "\n\n## Source Content\n\n" + additionalContext
	}

	return prompt
}

func buildPrompt(sourceDescription, content string) string {
	prompt := fmt.Sprintf(`Extract a recipe from the following %s. Return the result as valid JSON only, with no additional text.

## Output Format

{
  "title": "Recipe title",
  "description": "1-2 sentence description of the dish",
  "ingredients_md": "Markdown bullet list of ingredients with quantities",
  "instructions_md": "Markdown numbered list of steps",
  "prep_time_minutes": <integer or null if unknown>,
  "cook_time_minutes": <integer or null if unknown>,
  "calories_per_serving": <integer or null if unknown>,
  "suggested_tags": ["tag1", "tag2"],
  "confidence": <0.0 to 1.0>,
  "confidence_notes": "Any issues, uncertainties, or assumptions made"
}

## Rules

### Ingredients (ingredients_md)
- Use markdown bullet list format: "- 250g flour"
- Include quantity, unit, and ingredient name
- Prefer metric units (g, ml, °C) but preserve original if clearly imperial
- One ingredient per line
- Include preparation notes in parentheses: "- 2 onions (finely diced)"

### Instructions (instructions_md)
- Use markdown numbered list: "1. Preheat oven to 180°C"
- Each step should be a single, clear action
- Preserve the original order
- Include temperatures, times, and visual cues where mentioned

### Metadata
- prep_time_minutes: Time for preparation before cooking starts
- cook_time_minutes: Active cooking/baking time
- calories_per_serving: Per single serving, if mentioned or calculable
- Use null if information is not available or cannot be reasonably inferred

### Tags
- Suggest 2-5 relevant tags based on the recipe
- Use lowercase, single words or hyphenated phrases
- Examples: "vegetarian", "quick-meal", "german", "dessert", "one-pot"

### Confidence
- 1.0: Perfect extraction, all information clear
- 0.8-0.9: Minor uncertainties (e.g., portion size unclear)
- 0.6-0.7: Some information missing or ambiguous
- Below 0.6: Significant issues, recommend manual review
- Always explain any uncertainties in confidence_notes

### Language
- Output in the same language as the source
- If source is German, output German text
- If source is English, output English text

### Missing recipe
- If the source does not contain a recipe, set "title" to an empty string. Never invent one.`, sourceDescription)

	if content != "" {
		prompt += fmt.Sprintf("\n\n## Source Content\n\n%s", content)
	}

	return prompt
}

func parseRecipeResponse(responseText string) (*extraction.ExtractedRecipe, error) {
	responseText = withoutCodeFence(responseText)

	var recipe extraction.ExtractedRecipe
	if err := json.Unmarshal([]byte(responseText), &recipe); err != nil {
		return nil, fmt.Errorf("%w: %w (response: %s)", extraction.ErrInvalidLLMResponse, err, truncate(responseText, 200))
	}

	if recipe.Title == "" {
		return nil, extraction.ErrNoRecipe
	}

	return &recipe, nil
}

// withoutCodeFence removes the markdown that LLMs like to put around JSON.
func withoutCodeFence(text string) string {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "```") {
		return text
	}
	text = strings.TrimPrefix(strings.TrimPrefix(text, "```"), "json")
	return strings.TrimSpace(strings.TrimSuffix(text, "```"))
}

func detectMimeType(data []byte) string {
	if len(data) < 8 {
		return "application/octet-stream"
	}

	if data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "image/jpeg"
	}

	if data[0] == 0x89 && data[1] == 0x50 && data[2] == 0x4E && data[3] == 0x47 {
		return "image/png"
	}

	if data[0] == 0x47 && data[1] == 0x49 && data[2] == 0x46 {
		return "image/gif"
	}

	// RIFF is a container that other formats use as well. The file size comes before the format.
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "image/webp"
	}

	return "image/jpeg"
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
