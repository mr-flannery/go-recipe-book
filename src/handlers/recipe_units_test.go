package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/templates"
)

func unitsHandler(accountRepo *fakes.AccountRepository) *Handler {
	recipe := recipes.Recipe{ID: 7, AuthorID: 1, Title: "Cake", IngredientsMD: "- 2 cups flour", InstructionsMD: "Bake at 350°F"}
	return &Handler{
		Recipes:  newRecipeService(&fakes.RecipeRepository{GetRecipeFunc: func(context.Context, int) (recipes.Recipe, error) { return recipe, nil }}),
		Accounts: newAccountService(accountRepo),
		Renderer: templates.NewRenderer(templates.Templates),
	}
}

func unitsRequest(method, target string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	req.SetPathValue("id", "7")
	return req
}

func TestSetRecipeUnitsHandler_RemembersUnitsInCookieWhenUserIsVisitor(t *testing.T) {
	h := unitsHandler(&fakes.AccountRepository{SetUnitsFunc: func(context.Context, int, recipes.UnitSystems) error {
		t.Error("expected nothing to be saved in an account")
		return nil
	}})
	rec := httptest.NewRecorder()

	h.SetRecipeUnitsHandler(rec, unitsRequest(http.MethodPost, "/recipes/7/units?metric=true&imperial=true"))

	converted := []string{"<strong>2 cups</strong> (240 g / 8.5 oz) flour", "350°F (175 °C)"}
	expectBody(t, rec, converted, []string{"<html"})

	req := unitsRequest(http.MethodGet, "/recipes/7")
	for _, cookie := range rec.Result().Cookies() {
		req.AddCookie(cookie)
	}
	rec = httptest.NewRecorder()
	h.ViewRecipeHandler(rec, req)
	expectBody(t, rec, converted, nil)
}

func TestSetRecipeUnitsHandler_SavesUnitsInAccountWhenUserIsLoggedIn(t *testing.T) {
	var saved recipes.UnitSystems
	h := unitsHandler(&fakes.AccountRepository{SetUnitsFunc: func(_ context.Context, _ int, units recipes.UnitSystems) error {
		saved = units
		return nil
	}})
	rec := httptest.NewRecorder()

	h.SetRecipeUnitsHandler(rec, withUser(unitsRequest(http.MethodPost, "/recipes/7/units?metric=true&imperial=false"), 1, "member"))

	if want := (recipes.UnitSystems{Metric: true}); saved != want || len(rec.Result().Cookies()) > 0 {
		t.Errorf("expected %+v to be saved without cookie, got %+v and %v", want, saved, rec.Result().Cookies())
	}
	expectBody(t, rec, []string{"(240 g) flour"}, []string{"oz"})
}

func TestViewRecipeHandler_ShowsOriginalQuantitiesWhenNoUnitsAreChosen(t *testing.T) {
	req := unitsRequest(http.MethodGet, "/recipes/7")
	// The cookie belongs to a visitor who used the same browser.
	req.AddCookie(&http.Cookie{Name: unitsCookieName, Value: "metric"})
	rec := httptest.NewRecorder()

	unitsHandler(&fakes.AccountRepository{}).ViewRecipeHandler(rec, req.WithContext(auth.ContextWithUserInfo(req.Context(), &auth.UserInfo{IsLoggedIn: true, UserID: 1, Theme: "editorial"})))

	expectBody(t, rec, []string{"<strong>2 cups</strong> flour"}, []string{"240 g"})
}
