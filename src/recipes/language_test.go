package recipes_test

import (
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

func TestOriginalLanguage_DetectsLanguageUnlessItWasChosen(t *testing.T) {
	tests := map[string]struct {
		recipe recipes.Recipe
		want   domain.Language
	}{
		"English":       {recipes.Recipe{Title: "Pancakes", IngredientsMD: "- 2 cups flour\n- 1 egg", InstructionsMD: "Mix the batter and fry it."}, domain.English},
		"short English": {recipes.Recipe{Title: "Rice", IngredientsMD: "- 1 cup rice", InstructionsMD: "1. Cook rice"}, domain.English},
		"German":        {recipes.Recipe{Title: "Pfannkuchen", IngredientsMD: "- 200 g Mehl\n- 2 Eier", InstructionsMD: "Den Teig verrühren und braten."}, domain.German},
		"German with English title": {recipes.Recipe{Title: "The Best Chicken", IngredientsMD: "- 500 g Hähnchen\n- 1 Zwiebel\n- 1 EL Öl",
			InstructionsMD: "Zwiebel schneiden und mit dem Hähnchen braten."}, domain.German},
		"Italian": {recipes.Recipe{Title: "Risotto alla milanese", IngredientsMD: "- 320 g di riso Carnaroli\n- 1 bustina di zafferano\n- 125 g di burro",
			InstructionsMD: "Tritate la cipolla e fatela soffriggere in una casseruola con il burro. Aggiungete il riso e tostatelo per pochi minuti."}, recipes.OtherLanguage},
		"Dutch": {recipes.Recipe{Title: "Pannenkoeken", IngredientsMD: "- 250 gram bloem\n- 500 ml melk\n- 2 eieren",
			InstructionsMD: "Doe de bloem in een kom en voeg de helft van de melk toe. Klop het beslag glad en bak de pannenkoeken in boter met een beetje water."}, recipes.OtherLanguage},
		"French": {recipes.Recipe{Title: "Crêpes", IngredientsMD: "- 250 g de farine\n- 4 oeufs\n- 50 cl de lait",
			InstructionsMD: "Mettez la farine dans un saladier et ajoutez les oeufs. Versez le lait en remuant et laissez reposer la pâte pendant une heure."}, recipes.OtherLanguage},
		"nothing typical": {recipes.Recipe{Title: "Pizza"}, recipes.OtherLanguage},
		"chosen":          {recipes.Recipe{Title: "Pizza", InstructionsMD: "Bake the dough", Language: domain.German}, domain.German},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := tt.recipe.OriginalLanguage(); got != tt.want {
				t.Errorf("expected %s, got %s", tt.want, got)
			}
		})
	}
}
