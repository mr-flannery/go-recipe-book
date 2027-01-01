package handlers

import (
	"net/http"
	"strings"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

const (
	unitsCookieName     = "units"
	unitsCookieLifetime = 365 * 24 * time.Hour
)

// recipeTextsData is for the part of the recipe page that changes with the chosen units.
type recipeTextsData struct {
	RecipeID int
	// Language is the one that the reader has chosen. ShownLanguage differs if there is no translation.
	Language       domain.Language
	ShownLanguage  domain.Language
	IngredientsMD  string
	InstructionsMD string
	Units          recipes.UnitSystems
}

func newRecipeTextsData(view recipes.View, units recipes.UnitSystems) recipeTextsData {
	conversion := recipes.Conversion{
		UnitSystems:      units,
		Language:         view.Translation.ShownLanguage(),
		OriginalLanguage: view.Translation.OriginalLanguage,
	}
	return recipeTextsData{
		RecipeID:       view.Recipe.ID,
		Language:       view.Translation.Language,
		ShownLanguage:  view.Translation.ShownLanguage(),
		IngredientsMD:  conversion.Apply(view.Recipe.IngredientsMD),
		InstructionsMD: conversion.InlineAmounts(view.Recipe.IngredientsMD, view.Recipe.InstructionsMD).Markdown,
		Units:          units,
	}
}

// chosenUnits are saved in the account, or in a cookie for visitors.
func chosenUnits(r *http.Request) recipes.UnitSystems {
	if userInfo := auth.GetUserInfoFromContext(r.Context()); userInfo.IsLoggedIn {
		return userInfo.Units
	}
	cookie, err := r.Cookie(unitsCookieName)
	if err != nil {
		return recipes.UnitSystems{}
	}
	return recipes.UnitSystems{
		Metric:   strings.Contains(cookie.Value, "metric"),
		Imperial: strings.Contains(cookie.Value, "imperial"),
	}
}

func setUnitsCookie(w http.ResponseWriter, units recipes.UnitSystems) {
	var names []string
	if units.Metric {
		names = append(names, "metric")
	}
	if units.Imperial {
		names = append(names, "imperial")
	}
	http.SetCookie(w, &http.Cookie{
		Name:     unitsCookieName,
		Value:    strings.Join(names, "-"),
		Path:     "/",
		MaxAge:   int(unitsCookieLifetime.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// SetRecipeUnitsHandler saves the units for all recipes and returns the texts of this one with them.
func (h *Handler) SetRecipeUnitsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	units := recipes.UnitSystems{Metric: r.FormValue("metric") == "true", Imperial: r.FormValue("imperial") == "true"}
	logging.AddMany(ctx, map[string]any{"action": "recipe.units", "recipe.id": r.PathValue("id"), "units.metric": units.Metric, "units.imperial": units.Imperial})

	messages := errorMessages{notFound: "Recipe not found", failed: "Failed to save preference"}
	recipeID, err := parsePathID(r, "id", "Recipe ID")
	if err != nil {
		sendTextError(w, r, err, messages)
		return
	}
	actor := auth.ActorFromContext(ctx)
	view, err := h.Recipes.View(ctx, actor, recipeID, recipeLanguage(r))
	if err != nil {
		sendTextError(w, r, err, messages)
		return
	}
	if actor.IsAnonymous() {
		setUnitsCookie(w, units)
	} else if err := h.Accounts.SaveUnits(ctx, actor, units); err != nil {
		sendTextError(w, r, err, messages)
		return
	}
	h.Renderer.RenderFragment(w, r, "recipe-texts", newRecipeTextsData(view, units))
}
