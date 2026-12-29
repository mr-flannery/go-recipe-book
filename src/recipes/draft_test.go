package recipes

import "testing"

func TestDraftValidate_RequiresTextsAndNonNegativeNumbers(t *testing.T) {
	tests := []struct {
		name    string
		draft   Draft
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid request",
			draft: Draft{
				Title:          "Test Recipe",
				IngredientsMD:  "- 1 cup flour",
				InstructionsMD: "Mix and bake",
				PrepTime:       10,
				CookTime:       20,
				Calories:       300,
			},
			wantErr: false,
		},
		{
			name: "missing title",
			draft: Draft{
				Title:          "",
				IngredientsMD:  "- 1 cup flour",
				InstructionsMD: "Mix and bake",
			},
			wantErr: true,
			errMsg:  "title is required",
		},
		{
			name: "whitespace only title",
			draft: Draft{
				Title:          "   ",
				IngredientsMD:  "- 1 cup flour",
				InstructionsMD: "Mix and bake",
			},
			wantErr: true,
			errMsg:  "title is required",
		},
		{
			name: "missing ingredients",
			draft: Draft{
				Title:          "Test Recipe",
				IngredientsMD:  "",
				InstructionsMD: "Mix and bake",
			},
			wantErr: true,
			errMsg:  "ingredients are required",
		},
		{
			name: "missing instructions",
			draft: Draft{
				Title:          "Test Recipe",
				IngredientsMD:  "- 1 cup flour",
				InstructionsMD: "",
			},
			wantErr: true,
			errMsg:  "instructions are required",
		},
		{
			name: "negative prep time",
			draft: Draft{
				Title:          "Test Recipe",
				IngredientsMD:  "- 1 cup flour",
				InstructionsMD: "Mix and bake",
				PrepTime:       -5,
			},
			wantErr: true,
			errMsg:  "prep time cannot be negative",
		},
		{
			name: "negative cook time",
			draft: Draft{
				Title:          "Test Recipe",
				IngredientsMD:  "- 1 cup flour",
				InstructionsMD: "Mix and bake",
				CookTime:       -10,
			},
			wantErr: true,
			errMsg:  "cook time cannot be negative",
		},
		{
			name: "negative calories",
			draft: Draft{
				Title:          "Test Recipe",
				IngredientsMD:  "- 1 cup flour",
				InstructionsMD: "Mix and bake",
				Calories:       -100,
			},
			wantErr: true,
			errMsg:  "calories cannot be negative",
		},
		{
			name: "zero values are valid",
			draft: Draft{
				Title:          "Test Recipe",
				IngredientsMD:  "- 1 cup flour",
				InstructionsMD: "Mix and bake",
				PrepTime:       0,
				CookTime:       0,
				Calories:       0,
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.draft.trimmed().validate()
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if err.Error() != tt.errMsg {
					t.Errorf("expected error '%s', got '%s'", tt.errMsg, err.Error())
				}
			} else {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
			}
		})
	}
}
