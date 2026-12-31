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

func translateWithAnswer(t *testing.T, response string) (sent chatRequest, answer recipes.TranslationAnswer, err error) {
	t.Helper()
	request := recipes.TranslationRequest{Texts: recipes.Texts{Title: "Cake", IngredientsMD: "- flour"}, Target: domain.German}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&sent)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": response}}}})
	}))
	defer server.Close()
	client := NewClient("key")
	client.BaseURL = server.URL
	answer, err = client.Translate(context.Background(), request)
	return sent, answer, err
}

func TestTranslate_SendsRecipeAndReturnsTranslation(t *testing.T) {
	sent, answer, err := translateWithAnswer(t, "```json\n{\"source_language\": \"en\", \"title\": \"Kuchen\", \"ingredients_md\": \"- Mehl\"}\n```")
	if err != nil || answer.Texts != (recipes.Texts{Title: "Kuchen", IngredientsMD: "- Mehl"}) || answer.Source != domain.English {
		t.Errorf("unexpected answer %+v, %v", answer, err)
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
	if _, _, err := translateWithAnswer(t, "Sorry"); err == nil {
		t.Error("expected an error")
	}
}

func TestNewTranslationChat_ContinuesConversationWhenThereAreMistakes(t *testing.T) {
	chat, err := newTranslationChat(recipes.TranslationRequest{
		Texts: recipes.Texts{IngredientsMD: "- 113g butter"}, Target: domain.German,
		Previous: &recipes.Texts{IngredientsMD: "- Butter"},
		Mistakes: recipes.TranslationMistakes{{Part: recipes.IngredientsPart, Line: 1, Original: "- 113g butter", Translated: "- Butter", Missing: []string{"113"}}},
	})
	if err != nil || len(chat.Messages) != 3 || chat.Messages[1].Role != "assistant" || chat.Model != translationModel {
		t.Fatalf("unexpected chat %+v, %v", chat, err)
	}
	if previous := chat.Messages[1].Content[0].Text; !strings.Contains(previous, "- Butter") {
		t.Errorf("unexpected previous answer %q", previous)
	}
	correction := chat.Messages[2].Content[0].Text
	for _, want := range []string{"ingredients, line 1: missing numbers: 113", "Original: - 113g butter", "Translation: - Butter", "it can be wrong"} {
		if !strings.Contains(correction, want) {
			t.Errorf("expected %q in %q", want, correction)
		}
	}
}
