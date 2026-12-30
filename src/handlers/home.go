package handlers

import (
	"net/http"

	"github.com/mr-flannery/go-recipe-book/src/auth"
)

func (h *Handler) HomeHandler(w http.ResponseWriter, r *http.Request) {
	userInfo := auth.GetUserInfoFromContext(r.Context())
	h.Renderer.RenderPage(w, r, "home.gohtml", userInfo)
}

// Imprint says who is responsible for the site.
type Imprint struct {
	Name    string
	Address string
	Email   string
	Phone   string
}

type ImprintData struct {
	*auth.UserInfo
	Imprint
}

func (h *Handler) ImprintHandler(w http.ResponseWriter, r *http.Request) {
	userInfo := auth.GetUserInfoFromContext(r.Context())
	data := ImprintData{
		UserInfo: userInfo,
		Imprint:  h.Imprint,
	}
	h.Renderer.RenderPage(w, r, "imprint.gohtml", data)
}

type PrivacyData struct {
	*auth.UserInfo
	ContactEmail string
}

func (h *Handler) PrivacyHandler(w http.ResponseWriter, r *http.Request) {
	userInfo := auth.GetUserInfoFromContext(r.Context())
	data := PrivacyData{
		UserInfo:     userInfo,
		ContactEmail: h.Imprint.Email,
	}
	h.Renderer.RenderPage(w, r, "privacy.gohtml", data)
}
