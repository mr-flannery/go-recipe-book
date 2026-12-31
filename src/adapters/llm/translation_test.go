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

func translateWithAnswer(t *testing.T, answer string) (sent chatRequest, texts recipes.Texts, source domain.Language, err error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&sent)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}}}})
	}))
	defer server.Close()
	client := NewClient("key")
	client.BaseURL = server.URL
	texts, source, err = client.Translate(context.Background(), recipes.Texts{Title: "Cake", IngredientsMD: "- flour"}, domain.German)
	return sent, texts, source, err
}

func TestTranslate_SendsRecipeAndReturnsTranslation(t *testing.T) {
	sent, texts, source, err := translateWithAnswer(t, "```json\n{\"source_language\": \"en\", \"title\": \"Kuchen\", \"ingredients_md\": \"- Mehl\"}\n```")
	if err != nil || texts != (recipes.Texts{Title: "Kuchen", IngredientsMD: "- Mehl"}) || source != domain.English {
		t.Errorf("unexpected translation %+v, %q, %v", texts, source, err)
	}
	if sent.Model != translationModel {
		t.Errorf("expected model %q, got %q", translationModel, sent.Model)
	}
	prompt := sent.Messages[0].Content[0].Text
	if !strings.Contains(prompt, "into German") || !strings.Contains(prompt, `"title":"Cake"`) || strings.Contains(prompt, "%!") {
		t.Errorf("unexpected prompt: %s", prompt)
	}
}

func TestTranslate_ReturnsErrorWhenAnswerIsNotJSON(t *testing.T) {
	if _, _, _, err := translateWithAnswer(t, "Sorry"); err == nil {
		t.Error("expected an error")
	}
}
