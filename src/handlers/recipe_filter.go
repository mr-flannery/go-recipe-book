package handlers

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

// FilterState holds the filter as it is shown in the form and in the URL.
type FilterState struct {
	Page          int
	PageSize      int
	Search        string
	Tags          string
	UserTags      string
	AuthoredByMe  bool
	CaloriesOp    recipes.Comparison
	CaloriesValue int
	PrepTimeOp    recipes.Comparison
	PrepTimeValue int
	CookTimeOp    recipes.Comparison
	CookTimeValue int
}

func parseFilterState(values url.Values, defaultPageSize int) FilterState {
	state := FilterState{
		Page:         1,
		PageSize:     defaultPageSize,
		Search:       strings.TrimSpace(values.Get("search")),
		Tags:         values.Get("tags"),
		UserTags:     values.Get("user_tags"),
		AuthoredByMe: values.Get("authored_by_me") == "1",
	}
	if page := parsePositive(values.Get("page")); page > 0 {
		state.Page = page
	}
	if pageSize := parsePositive(values.Get("page_size")); pageSize > 0 && pageSize <= accounts.MaxPageSize {
		state.PageSize = pageSize
	}
	state.CaloriesOp, state.CaloriesValue = parseNumberFilter(values, "calories")
	state.PrepTimeOp, state.PrepTimeValue = parseNumberFilter(values, "prep_time")
	state.CookTimeOp, state.CookTimeValue = parseNumberFilter(values, "cook_time")
	return state
}

func parseNumberFilter(values url.Values, name string) (recipes.Comparison, int) {
	comparison, ok := recipes.ParseComparison(values.Get(name + "_op"))
	if !ok {
		return "", 0
	}
	return comparison, parsePositive(values.Get(name + "_value"))
}

// parsePositive returns 0 for everything that is not a positive number.
func parsePositive(value string) int {
	number, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return max(number, 0)
}

func (f FilterState) toFilter(actor domain.Actor) recipes.Filter {
	filter := recipes.Filter{
		Search:   f.Search,
		Tags:     strings.Split(f.Tags, ","),
		UserTags: strings.Split(f.UserTags, ","),
		Calories: recipes.NumberFilter{Comparison: f.CaloriesOp, Value: f.CaloriesValue},
		PrepTime: recipes.NumberFilter{Comparison: f.PrepTimeOp, Value: f.PrepTimeValue},
		CookTime: recipes.NumberFilter{Comparison: f.CookTimeOp, Value: f.CookTimeValue},
		Page:     f.Page,
		PageSize: f.PageSize,
	}
	if f.AuthoredByMe {
		filter.AuthorID = actor.UserID
	}
	return filter
}

func (f FilterState) ToURLQuery() string {
	params := url.Values{}

	if f.Page > 1 {
		params.Set("page", strconv.Itoa(f.Page))
	}
	if f.PageSize > 0 && f.PageSize != accounts.DefaultPageSize {
		params.Set("page_size", strconv.Itoa(f.PageSize))
	}
	if f.Search != "" {
		params.Set("search", f.Search)
	}
	if f.Tags != "" {
		params.Set("tags", f.Tags)
	}
	if f.UserTags != "" {
		params.Set("user_tags", f.UserTags)
	}
	if f.AuthoredByMe {
		params.Set("authored_by_me", "1")
	}
	setNumberFilter(params, "calories", f.CaloriesOp, f.CaloriesValue)
	setNumberFilter(params, "prep_time", f.PrepTimeOp, f.PrepTimeValue)
	setNumberFilter(params, "cook_time", f.CookTimeOp, f.CookTimeValue)

	query := params.Encode()
	if query == "" {
		return "/recipes"
	}
	return "/recipes?" + query
}

func setNumberFilter(params url.Values, name string, comparison recipes.Comparison, value int) {
	if (recipes.NumberFilter{Comparison: comparison, Value: value}).IsSet() {
		params.Set(name+"_op", string(comparison))
		params.Set(name+"_value", strconv.Itoa(value))
	}
}
