package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/config"
	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/mail"
	"github.com/mr-flannery/go-recipe-book/src/store"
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
	email := r.FormValue("email")
	password := r.FormValue("password")
	redirectURL := r.FormValue("redirect")

	user, err := auth.Authenticate(ctx, h.AuthStore, email, password)
	if err != nil {
		data := LoginData{
			RedirectURL: redirectURL,
			Error:       "Invalid username or password. Please try again.",
			UserInfo:    auth.GetUserInfoFromContext(ctx),
		}
		h.Renderer.RenderPage(w, "login.gohtml", data)
		return
	}

	clientIP := auth.GetClientIP(r)
	userAgent := r.UserAgent()

	session, err := auth.CreateSession(ctx, h.AuthStore, user.ID, clientIP, userAgent)
	if err != nil {
		h.Renderer.RenderError(w, r, http.StatusInternalServerError, "Failed to create session. Please try again.")
		return
	}

	auth.SetSecureSessionCookie(w, session.ID)

	logging.AddMany(ctx, map[string]any{
		"action":        "auth.login",
		"login.user_id": user.ID,
	})

	http.Redirect(w, r, utils.SafeRedirectPath(redirectURL), http.StatusSeeOther)
}

func (h *Handler) LogoutHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sessionID, err := auth.GetSessionFromRequest(r)
	if err == nil {
		auth.InvalidateSession(ctx, h.AuthStore, sessionID)
	}

	logging.Add(ctx, "action", "auth.logout")

	auth.ClearSessionCookie(w)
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

	err := auth.CreateRegistrationRequest(ctx, h.AuthStore, username, email, password)
	if err != nil {
		logging.AddError(ctx, err, "Failed to create registration request")
		data.Error = registrationErrorMessage(err)
		h.Renderer.RenderPage(w, "register.gohtml", data)
		return
	}

	conf := config.GetConfig()
	approvalURL := utils.GetAppBaseURL() + "/admin/registrations"
	err = mail.SendNewRegistrationNotification(ctx, h.MailClient, conf.DB.Admin.Email, conf.DB.Admin.Username, username, email, approvalURL)
	if err != nil {
		logging.AddError(ctx, err, "Failed to send admin notification email")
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
	Registrations []auth.RegistrationRequest
	Success       string
	Error         string
	UserInfo      *auth.UserInfo
	PaginationData
}

const registrationsPageSize = 20

func (h *Handler) GetRegistrationsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	query := r.URL.Query()

	currentPage := 1
	if p := query.Get("page"); p != "" {
		if parsed, err := strconv.Atoi(p); err == nil && parsed > 0 {
			currentPage = parsed
		}
	}

	pageSize := registrationsPageSize
	offset := (currentPage - 1) * pageSize

	totalCount, err := auth.CountAllRegistrations(ctx, h.AuthStore)
	if err != nil {
		logging.AddError(ctx, err, "Failed to count registrations")
		h.Renderer.RenderError(w, r, http.StatusInternalServerError, "Failed to load registrations. Please try again later.")
		return
	}

	registrations, err := auth.GetAllRegistrationsPaginated(ctx, h.AuthStore, pageSize, offset)
	if err != nil {
		logging.AddError(ctx, err, "Failed to get registrations")
		h.Renderer.RenderError(w, r, http.StatusInternalServerError, "Failed to load registrations. Please try again later.")
		return
	}

	pagination := CalculatePagination(totalCount, currentPage, pageSize)

	logging.AddMany(ctx, map[string]any{
		"action":       "admin.registrations.list",
		"result.count": len(registrations),
		"page":         currentPage,
		"total_count":  totalCount,
	})

	data := RegistrationsData{
		Registrations:  registrations,
		Success:        query.Get("success"),
		UserInfo:       auth.GetUserInfoFromContext(ctx),
		PaginationData: pagination,
	}
	h.Renderer.RenderPage(w, "registrations.gohtml", data)
}

func (h *Handler) ApproveRegistrationHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")
	if idStr == "" {
		h.Renderer.RenderError(w, r, http.StatusBadRequest, "Missing registration ID.")
		return
	}

	registrationID, err := strconv.Atoi(idStr)
	if err != nil {
		h.Renderer.RenderError(w, r, http.StatusBadRequest, "Invalid registration ID.")
		return
	}

	user, err := auth.GetUserBySession(ctx, h.AuthStore, r)
	if err != nil {
		h.Renderer.RenderError(w, r, http.StatusUnauthorized, "You must be logged in to perform this action.")
		return
	}

	regRequest, err := auth.GetRegistrationRequestByID(ctx, h.AuthStore, registrationID)
	if err != nil {
		logging.AddError(ctx, err, "Failed to get registration request")
		h.Renderer.RenderError(w, r, http.StatusNotFound, "Registration request not found.")
		return
	}

	err = auth.ApproveRegistration(ctx, h.AuthStore, registrationID, user.ID)
	if err != nil {
		logging.AddError(ctx, err, "Failed to approve registration")
		h.Renderer.RenderError(w, r, http.StatusInternalServerError, "Failed to approve registration. Please try again.")
		return
	}

	loginURL := utils.GetAppBaseURL() + "/login"
	err = mail.SendRegistrationApprovedNotification(ctx, h.MailClient, regRequest.Email, regRequest.Username, loginURL)
	if err != nil {
		logging.AddError(ctx, err, "Failed to send approval email")
	}

	logging.AddMany(ctx, map[string]any{
		"action":                "admin.registration.approve",
		"registration.id":       registrationID,
		"registration.username": regRequest.Username,
	})

	http.Redirect(w, r, "/admin/registrations?success=Registration approved successfully", http.StatusSeeOther)
}

func (h *Handler) DenyRegistrationHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")
	if idStr == "" {
		h.Renderer.RenderError(w, r, http.StatusBadRequest, "Missing registration ID.")
		return
	}

	registrationID, err := strconv.Atoi(idStr)
	if err != nil {
		h.Renderer.RenderError(w, r, http.StatusBadRequest, "Invalid registration ID.")
		return
	}

	user, err := auth.GetUserBySession(ctx, h.AuthStore, r)
	if err != nil {
		h.Renderer.RenderError(w, r, http.StatusUnauthorized, "You must be logged in to perform this action.")
		return
	}

	regRequest, err := auth.GetRegistrationRequestByID(ctx, h.AuthStore, registrationID)
	if err != nil {
		logging.AddError(ctx, err, "Failed to get registration request")
		h.Renderer.RenderError(w, r, http.StatusNotFound, "Registration request not found.")
		return
	}

	err = auth.RejectRegistration(ctx, h.AuthStore, registrationID, user.ID)
	if err != nil {
		logging.AddError(ctx, err, "Failed to deny registration")
		h.Renderer.RenderError(w, r, http.StatusInternalServerError, "Failed to deny registration. Please try again.")
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action":                "admin.registration.deny",
		"registration.id":       registrationID,
		"registration.username": regRequest.Username,
	})

	http.Redirect(w, r, "/admin/registrations?success=Registration denied successfully", http.StatusSeeOther)
}

type UsersData struct {
	Users    []auth.User
	Success  string
	Error    string
	UserInfo *auth.UserInfo
}

func (h *Handler) GetUsersHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	users, err := auth.GetAllUsers(ctx, h.AuthStore)
	if err != nil {
		logging.AddError(ctx, err, "Failed to get users")
		h.Renderer.RenderError(w, r, http.StatusInternalServerError, "Failed to load users. Please try again later.")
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
	idStr := r.PathValue("id")
	if idStr == "" {
		http.Error(w, "Missing user ID", http.StatusBadRequest)
		return
	}

	userID, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid user ID", http.StatusBadRequest)
		return
	}

	currentUser := auth.GetUserInfoFromContext(ctx)
	if currentUser.UserID == userID {
		http.Error(w, "Cannot delete your own account", http.StatusForbidden)
		return
	}

	targetUser, err := h.AuthStore.GetUserByID(ctx, userID)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	if targetUser.IsAdmin {
		http.Error(w, "Cannot delete admin users", http.StatusForbidden)
		return
	}

	err = auth.DeleteUser(ctx, h.AuthStore, userID)
	if err != nil {
		logging.AddError(ctx, err, "Failed to delete user")
		http.Error(w, "Failed to delete user", http.StatusInternalServerError)
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action":           "admin.user.delete",
		"deleted.user_id":  userID,
		"deleted.username": targetUser.Username,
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

	data := ForgotPasswordData{
		Email:    email,
		UserInfo: auth.GetUserInfoFromContext(ctx),
	}

	user, _, err := h.AuthStore.GetUserByEmail(ctx, email)
	if err != nil {
		logging.AddMany(ctx, map[string]any{
			"action":                      "auth.password_reset.request",
			"password_reset.email":        email,
			"password_reset.user_existed": false,
		})
		h.ForgotPasswordSentHandler(w, r)
		return
	}

	token, err := auth.CreatePasswordResetToken(ctx, h.AuthStore, user.ID)
	if err != nil {
		logging.AddError(ctx, err, "Failed to create password reset token")
		data.Error = "An error occurred. Please try again later."
		h.Renderer.RenderPage(w, "forgot-password.gohtml", data)
		return
	}

	resetURL := auth.GetResetURL(token)
	err = mail.SendPasswordResetEmail(ctx, h.MailClient, user.Email, user.Username, resetURL)
	if err != nil {
		logging.AddError(ctx, err, "Failed to send password reset email")
	}

	logging.AddMany(ctx, map[string]any{
		"action":                      "auth.password_reset.request",
		"password_reset.email":        email,
		"password_reset.user_id":      user.ID,
		"password_reset.user_existed": true,
	})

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

	if token == "" {
		data.InvalidToken = true
		h.Renderer.RenderPage(w, "reset-password.gohtml", data)
		return
	}

	_, err := auth.ValidateResetToken(ctx, h.AuthStore, token)
	if err != nil {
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

	if err := auth.ValidatePasswordStrength(password); err != nil {
		data.Error = err.Error()
		h.Renderer.RenderPage(w, "reset-password.gohtml", data)
		return
	}

	userID, err := auth.ResetPasswordWithToken(ctx, h.AuthStore, token, password)
	if err != nil {
		if err.Error() == "invalid or expired reset token" ||
			err.Error() == "reset token has already been used" ||
			err.Error() == "reset token has expired" {
			logging.AddMany(ctx, map[string]any{
				"action":                   "auth.password_reset.complete",
				"password_reset.succeeded": false,
				"password_reset.reason":    "invalid_token",
			})
			data.InvalidToken = true
		} else {
			logging.AddError(ctx, err, "Failed to reset password")
			data.Error = "An error occurred while resetting your password. Please try again."
		}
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

func registrationErrorMessage(err error) string {
	for _, userError := range []error{
		auth.ErrPasswordTooShort,
		auth.ErrPasswordTooWeak,
		store.ErrUserExists,
		store.ErrRegistrationPending,
	} {
		if errors.Is(err, userError) {
			return userError.Error()
		}
	}
	return "An error occurred while creating your registration request. Please try again."
}
