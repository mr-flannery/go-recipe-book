package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/utils"
)

type LoginData struct {
	RedirectURL string
	Error       string
	UserInfo    *auth.UserInfo
}

func (h *Handler) GetLoginHandler(w http.ResponseWriter, r *http.Request) {
	redirectURL := r.URL.Query().Get("redirect")
	data := LoginData{
		RedirectURL: redirectURL,
		UserInfo:    auth.GetUserInfoFromContext(r.Context()),
	}
	h.Renderer.RenderPage(w, "login.gohtml", data)
}

func (h *Handler) PostLoginHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.ParseForm()
	redirectURL := r.FormValue("redirect")

	session, err := h.Accounts.Login(ctx, accounts.LoginAttempt{
		Email:     r.FormValue("email"),
		Password:  r.FormValue("password"),
		IPAddress: auth.GetClientIP(r),
		UserAgent: r.UserAgent(),
	})
	if errors.Is(err, accounts.ErrInvalidCredentials) {
		h.Renderer.RenderPage(w, "login.gohtml", LoginData{
			RedirectURL: redirectURL,
			Error:       err.Error(),
			UserInfo:    auth.GetUserInfoFromContext(ctx),
		})
		return
	}
	if err != nil {
		h.renderErrorPage(w, r, err, errorMessages{failed: "Failed to create session. Please try again."})
		return
	}

	h.SessionCookie.Set(w, session.ID, accounts.SessionDuration)

	logging.AddMany(ctx, map[string]any{
		"action":        "auth.login",
		"login.user_id": session.UserID,
	})

	http.Redirect(w, r, utils.SafeRedirectPath(redirectURL), http.StatusSeeOther)
}

func (h *Handler) LogoutHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if sessionID, err := h.SessionCookie.SessionID(r); err == nil {
		if err := h.Accounts.Logout(ctx, sessionID); err != nil {
			logging.AddError(ctx, err, "Failed to delete session")
		}
	}

	logging.Add(ctx, "action", "auth.logout")

	h.SessionCookie.Clear(w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

type RegisterData struct {
	Username string
	Email    string
	Error    string
	Success  string
	UserInfo *auth.UserInfo
}

func (h *Handler) GetRegisterHandler(w http.ResponseWriter, r *http.Request) {
	data := RegisterData{
		UserInfo: auth.GetUserInfoFromContext(r.Context()),
	}
	h.Renderer.RenderPage(w, "register.gohtml", data)
}

var registrationMessages = errorMessages{
	failed: "An error occurred while creating your registration request. Please try again.",
}

func (h *Handler) PostRegisterHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.ParseForm()
	username := r.FormValue("username")
	email := r.FormValue("email")
	password := r.FormValue("password")
	confirmPassword := r.FormValue("confirm_password")

	data := RegisterData{
		Username: username,
		Email:    email,
		UserInfo: auth.GetUserInfoFromContext(ctx),
	}

	if password != confirmPassword {
		data.Error = "Passwords do not match"
		h.Renderer.RenderPage(w, "register.gohtml", data)
		return
	}

	if err := h.Accounts.Register(ctx, username, email, password); err != nil {
		_, data.Error = registrationMessages.resolve(ctx, err)
		h.Renderer.RenderPage(w, "register.gohtml", data)
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action":                "auth.register",
		"registration.email":    email,
		"registration.username": username,
	})

	data.Success = "Registration request submitted successfully! An administrator will review your request and you will receive an email when it's approved."
	h.Renderer.RenderPage(w, "register.gohtml", data)
}

type AdminIndexData struct {
	UserInfo *auth.UserInfo
}

func (h *Handler) GetAdminIndexHandler(w http.ResponseWriter, r *http.Request) {
	data := AdminIndexData{
		UserInfo: auth.GetUserInfoFromContext(r.Context()),
	}
	h.Renderer.RenderPage(w, "admin-index.gohtml", data)
}

type RegistrationsData struct {
	Registrations []accounts.RegistrationRequest
	Success       string
	Error         string
	UserInfo      *auth.UserInfo
	PaginationData
}

const (
	registrationsPageSize = 20
	adminsOnlyMessage     = "Only administrators can do this."
)

func (h *Handler) GetRegistrationsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	page := pageFromQuery(r)
	registrations, err := h.Accounts.ListRegistrations(ctx, auth.ActorFromContext(ctx), page, registrationsPageSize)
	if err != nil {
		h.renderErrorPage(w, r, err, errorMessages{forbidden: adminsOnlyMessage, failed: "Failed to load registrations. Please try again later."})
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action":       "admin.registrations.list",
		"result.count": len(registrations.Requests),
		"page":         page,
		"total_count":  registrations.Total,
	})

	h.Renderer.RenderPage(w, "registrations.gohtml", RegistrationsData{
		Registrations:  registrations.Requests,
		Success:        r.URL.Query().Get("success"),
		UserInfo:       auth.GetUserInfoFromContext(ctx),
		PaginationData: CalculatePagination(registrations.Total, page, registrationsPageSize),
	})
}

func (h *Handler) ApproveRegistrationHandler(w http.ResponseWriter, r *http.Request) {
	h.reviewRegistration(w, r, h.Accounts.Approve, "admin.registration.approve",
		"Failed to approve registration. Please try again.", "Registration approved successfully")
}

func (h *Handler) DenyRegistrationHandler(w http.ResponseWriter, r *http.Request) {
	h.reviewRegistration(w, r, h.Accounts.Reject, "admin.registration.deny",
		"Failed to deny registration. Please try again.", "Registration denied successfully")
}

type reviewFunc func(ctx context.Context, actor domain.Actor, requestID int) (accounts.RegistrationRequest, error)

func (h *Handler) reviewRegistration(w http.ResponseWriter, r *http.Request, review reviewFunc, action, failureMessage, successMessage string) {
	ctx := r.Context()
	registrationID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		h.Renderer.RenderError(w, r, http.StatusBadRequest, "Invalid registration ID.")
		return
	}
	if h.rejectAnonymous(w, r, "perform this action") {
		return
	}

	request, err := review(ctx, auth.ActorFromContext(ctx), registrationID)
	if err != nil {
		h.renderErrorPage(w, r, err, errorMessages{
			notFound:  "Registration request not found.",
			forbidden: adminsOnlyMessage,
			failed:    failureMessage,
		})
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action":                action,
		"registration.id":       registrationID,
		"registration.username": request.Username,
	})

	http.Redirect(w, r, "/admin/registrations?success="+successMessage, http.StatusSeeOther)
}

type UsersData struct {
	Users    []accounts.User
	Success  string
	Error    string
	UserInfo *auth.UserInfo
}

func (h *Handler) GetUsersHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	users, err := h.Accounts.ListUsers(ctx, auth.ActorFromContext(ctx))
	if err != nil {
		h.renderErrorPage(w, r, err, errorMessages{forbidden: adminsOnlyMessage, failed: "Failed to load users. Please try again later."})
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action":       "admin.users.list",
		"result.count": len(users),
	})

	data := UsersData{
		Users:    users,
		Success:  r.URL.Query().Get("success"),
		UserInfo: auth.GetUserInfoFromContext(ctx),
	}
	h.Renderer.RenderPage(w, "users.gohtml", data)
}

func (h *Handler) DeleteUserHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	messages := errorMessages{notFound: "User not found", forbidden: adminsOnlyMessage, failed: "Failed to delete user"}
	userID, err := parsePathID(r, "id", "User ID")
	if err != nil {
		sendTextError(w, r, err, messages)
		return
	}

	deletedUser, err := h.Accounts.DeleteUser(ctx, auth.ActorFromContext(ctx), userID)
	if err != nil {
		sendTextError(w, r, err, messages)
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action":           "admin.user.delete",
		"deleted.user_id":  userID,
		"deleted.username": deletedUser.Username,
	})

	w.WriteHeader(http.StatusOK)
	w.Write([]byte("User deleted successfully"))
}

type ForgotPasswordData struct {
	Email    string
	Error    string
	Success  string
	UserInfo *auth.UserInfo
}

func (h *Handler) GetForgotPasswordHandler(w http.ResponseWriter, r *http.Request) {
	data := ForgotPasswordData{
		UserInfo: auth.GetUserInfoFromContext(r.Context()),
	}
	h.Renderer.RenderPage(w, "forgot-password.gohtml", data)
}

func (h *Handler) PostForgotPasswordHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.ParseForm()
	email := r.FormValue("email")

	logging.AddMany(ctx, map[string]any{
		"action":               "auth.password_reset.request",
		"password_reset.email": email,
	})

	// Waiting for it would reveal by the response time whether there is an account.
	go h.Accounts.RequestPasswordReset(context.WithoutCancel(ctx), email)

	h.ForgotPasswordSentHandler(w, r)
}

// ForgotPasswordSentHandler renders the one response used for existing, unknown and
// rate-limited addresses alike, so that it does not reveal whether an account exists.
func (h *Handler) ForgotPasswordSentHandler(w http.ResponseWriter, r *http.Request) {
	h.Renderer.RenderPage(w, "forgot-password.gohtml", ForgotPasswordData{
		Email:    r.FormValue("email"),
		Success:  "If an account exists with that email, you will receive a password reset link shortly.",
		UserInfo: auth.GetUserInfoFromContext(r.Context()),
	})
}

type ResetPasswordData struct {
	Token        string
	Error        string
	Success      string
	InvalidToken bool
	UserInfo     *auth.UserInfo
}

func (h *Handler) GetResetPasswordHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	token := r.URL.Query().Get("token")

	data := ResetPasswordData{
		Token:    token,
		UserInfo: auth.GetUserInfoFromContext(ctx),
	}

	if err := h.Accounts.CheckResetToken(ctx, token); err != nil {
		if !errors.Is(err, accounts.ErrInvalidResetToken) {
			h.renderErrorPage(w, r, err, errorMessages{failed: auth.FailureMessage})
			return
		}
		data.InvalidToken = true
	}

	h.Renderer.RenderPage(w, "reset-password.gohtml", data)
}

func (h *Handler) PostResetPasswordHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.ParseForm()
	token := r.FormValue("token")
	password := r.FormValue("password")
	confirmPassword := r.FormValue("confirm_password")

	data := ResetPasswordData{
		Token:    token,
		UserInfo: auth.GetUserInfoFromContext(ctx),
	}

	if token == "" {
		data.InvalidToken = true
		h.Renderer.RenderPage(w, "reset-password.gohtml", data)
		return
	}

	if password != confirmPassword {
		data.Error = "Passwords do not match"
		h.Renderer.RenderPage(w, "reset-password.gohtml", data)
		return
	}

	userID, err := h.Accounts.ResetPassword(ctx, token, password)
	if errors.Is(err, accounts.ErrInvalidResetToken) {
		logging.AddMany(ctx, map[string]any{
			"action":                   "auth.password_reset.complete",
			"password_reset.succeeded": false,
			"password_reset.reason":    "invalid_token",
		})
		data.InvalidToken = true
		h.Renderer.RenderPage(w, "reset-password.gohtml", data)
		return
	}
	if err != nil {
		_, data.Error = errorMessages{failed: "An error occurred while resetting your password. Please try again."}.resolve(ctx, err)
		h.Renderer.RenderPage(w, "reset-password.gohtml", data)
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action":                   "auth.password_reset.complete",
		"password_reset.user_id":   userID,
		"password_reset.succeeded": true,
	})

	data.Success = "Your password has been reset successfully. You can now sign in with your new password."
	h.Renderer.RenderPage(w, "reset-password.gohtml", data)
}
