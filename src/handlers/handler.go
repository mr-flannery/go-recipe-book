package handlers

import (
	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/templates"
)

type Handler struct {
	Recipes       *recipes.Service
	Extraction    *extraction.Service
	Accounts      *accounts.Service
	SessionCookie auth.SessionCookie
	Renderer      templates.Renderer
	Imprint       Imprint
	// ShuttingDown ends open event streams, which would otherwise block a graceful
	// shutdown. May be nil.
	ShuttingDown <-chan struct{}
	// RunsTranslations is false if the worker that processes translation jobs isn't started.
	RunsTranslations bool
}
