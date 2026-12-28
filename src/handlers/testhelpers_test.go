package handlers

import (
	"net/http"

	"github.com/mr-flannery/go-recipe-book/src/auth"
)

func withUser(req *http.Request, userID int, username string) *http.Request {
	userInfo := &auth.UserInfo{IsLoggedIn: true, UserID: userID, Username: username}
	return req.WithContext(auth.ContextWithUserInfo(req.Context(), userInfo))
}
