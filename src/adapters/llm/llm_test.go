package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/extraction"
)

func TestParseRecipeResponse_DistinguishesMissingRecipeFromInvalidJSON(t *testing.T) {
	if _, err := parseRecipeResponse("not json"); !errors.Is(err, extraction.ErrInvalidLLMResponse) {
		t.Errorf("expected ErrInvalidLLMResponse, got %v", err)
	}
	if _, err := parseRecipeResponse(`{"title": ""}`); !errors.Is(err, extraction.ErrNoRecipe) {
		t.Errorf("expected ErrNoRecipe, got %v", err)
	}
	recipe, err := parseRecipeResponse("```json\n{\"title\": \"Pie\"}\n```")
	if err != nil || recipe.Title != "Pie" {
		t.Errorf("expected the recipe, got %+v, %v", recipe, err)
	}
}

func TestDescribeVideo_StartsWithDescriptionAndIsEmptyWithoutOne(t *testing.T) {
	if got := describeVideo(extraction.VideoContext{VideoMetadata: extraction.VideoMetadata{Title: "Pie"}}); got != "" {
		t.Errorf("expected nothing without a description, got %q", got)
	}

	got := describeVideo(extraction.VideoContext{
		VideoMetadata: extraction.VideoMetadata{Title: "Pie", Description: "113g butter"},
		LinkedPages:   []extraction.WebPage{{URL: "https://example.com", Content: "bake it"}},
	})
	want := videoContextGuidance + "\n\n---\n\nVideo title: Pie\n\n---\n\nVideo description:\n113g butter\n\n---\n\nRecipe from linked page (https://example.com):\nbake it"
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}

func TestClient_ReturnsPromptAndTechnicalErrorWhenAPIRefuses(t *testing.T) {
	var got chatRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	client := NewClient("key")
	client.BaseURL = server.URL

	prompt, _, err := client.FromImage(context.Background(), []byte("\x89PNG\r\n\x1a\n"))
	if !extraction.IsTechnical(err) || prompt == "" {
		t.Errorf("expected the prompt and a technical error, got %q, %v", prompt, err)
	}
	content := got.Messages[0].Content
	if len(content) != 2 || content[0].Text != prompt || !strings.HasPrefix(content[1].ImageURL.URL, "data:image/png;base64,") {
		t.Errorf("expected prompt and image, got %+v", content)
	}
}

func TestDetectMimeType_RecognizesImagesByTheirFirstBytes(t *testing.T) {
	tests := map[string]struct {
		data string
		want string
	}{
		"WebP":                       {"RIFF\x24\x00\x00\x00WEBPVP8 ", "image/webp"},
		"RIFF file that is not WebP": {"RIFF\x24\x00\x00\x00WAVEfmt ", "image/jpeg"},
		"truncated RIFF header":      {"RIFF\x24\x00\x00\x00", "image/jpeg"},
		"PNG":                        {"\x89PNG\r\n\x1a\n", "image/png"},
		"GIF":                        {"GIF89a\x01\x00", "image/gif"},
		"too short":                  {"RIFF", "application/octet-stream"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := detectMimeType([]byte(tt.data)); got != tt.want {
				t.Errorf("expected %s, got %s", tt.want, got)
			}
		})
	}
}
