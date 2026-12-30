package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

func translateWithAnswer(t *testing.T, answer string) (prompt string, texts recipes.Texts, source domain.Language, err error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got chatRequest
		json.NewDecoder(r.Body).Decode(&got)
		prompt = got.Messages[0].Content[0].Text
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}}}})
	}))
	defer server.Close()
	client := NewClient("key")
	client.BaseURL = server.URL
	texts, source, err = client.Translate(context.Background(), recipes.Texts{Title: "Cake", IngredientsMD: "- flour"}, domain.German)
	return prompt, texts, source, err
}

func TestTranslate_SendsRecipeAndReturnsTranslation(t *testing.T) {
	prompt, texts, source, err := translateWithAnswer(t, "```json\n{\"source_language\": \"en\", \"title\": \"Kuchen\", \"ingredients_md\": \"- Mehl\"}\n```")
	if err != nil || texts != (recipes.Texts{Title: "Kuchen", IngredientsMD: "- Mehl"}) || source != domain.English {
		t.Errorf("unexpected translation %+v, %q, %v", texts, source, err)
	}
	if !strings.Contains(prompt, "into German") || !strings.Contains(prompt, `"title":"Cake"`) || strings.Contains(prompt, "%!") {
		t.Errorf("unexpected prompt: %s", prompt)
	}
}

func TestTranslate_ReturnsErrorWhenAnswerIsNotJSON(t *testing.T) {
	if _, _, _, err := translateWithAnswer(t, "Sorry"); err == nil {
		t.Error("expected an error")
	}
}
