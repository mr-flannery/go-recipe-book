package handlers

import (
	"net/http"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/adapters/imaging"
	"github.com/mr-flannery/go-recipe-book/src/adapters/mail"
	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

func withUser(req *http.Request, userID int, username string) *http.Request {
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: userID, Username: username}
	return req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
}

func withAdmin(req *http.Request) *http.Request {
	userInfo := &auth.UserInfo{IsLoggedIn: true, IsAdmin: true, UserID: 1, Username: "admin"}
	return req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
}

func newRecipeService(repo *fakes.RecipeRepository) *recipes.Service {
	return recipes.NewService(repo, imaging.NewProcessor(), &fakes.RecipeNotifier{}, time.Now)
}

var testCookie = auth.NewSessionCookie(true)

func newAccountService(repo *fakes.AccountRepository) *accounts.Service {
	return newAccountServiceWithMail(repo, &fakes.MockMailClient{})
}

func newAccountServiceWithRecipes(repo *fakes.AccountRepository, recipeRepo *fakes.RecipeRepository) *accounts.Service {
	service := newAccountService(repo)
	service.Recipes = newRecipeService(recipeRepo)
	return service
}

func newAccountServiceWithMail(repo *fakes.AccountRepository, client mail.MailClient) *accounts.Service {
	return accounts.NewService(accounts.ServiceDeps{
		Repo:     repo,
		Notifier: mail.NewAccountNotifier(client, "http://localhost"),
		Now:      time.Now,
		Admin:    accounts.Contact{Username: "admin", Email: "admin@example.com"},
	})
}
