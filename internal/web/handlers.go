package web

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/salmanmorshed/intstrcodec"

	"github.com/salmanmorshed/simplelinkshortener/internal/cfg"
	"github.com/salmanmorshed/simplelinkshortener/internal/db"
	"github.com/salmanmorshed/simplelinkshortener/internal/utils"
)

type Handler struct {
	Conf  *cfg.Config
	Store db.Store
	Codec *intstrcodec.Codec
}

//go:embed index.html
var index_html []byte

func (h *Handler) OpenHomePage() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.Conf.HomeRedirect == "" {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			w.Write(index_html)
			return
		}

		http.Redirect(w, r, h.Conf.HomeRedirect, http.StatusFound)
	}
}

func (h *Handler) OpenShortLink(cache *linkCache) http.HandlerFunc {
	if h.Conf.Server.UseCache {
		if cache == nil {
			slog.Warn("cache enabled but unavailable, falling back to nocache mode")
			goto nocache
		}
		return func(w http.ResponseWriter, r *http.Request) {
			encodedID := r.PathValue("id")

			if url, hit := cache.Get(encodedID); hit {
				http.Redirect(w, r, url, http.StatusFound)
				return
			}

			decodedID := h.Codec.Decode(encodedID)
			if decodedID <= 0 {
				http.NotFound(w, r)
				return
			}

			link, err := h.Store.RetrieveLink(r.Context(), int64(decodedID), false)
			if err != nil {
				http.NotFound(w, r)
				return
			}

			cache.Set(encodedID, int64(decodedID), link.URL)

			http.Redirect(w, r, link.URL, http.StatusFound)
		}
	}

nocache:
	return func(w http.ResponseWriter, r *http.Request) {
		encodedID := r.PathValue("id")
		decodedID := h.Codec.Decode(encodedID)
		if decodedID <= 0 {
			http.NotFound(w, r)
			return
		}

		link, err := h.Store.RetrieveLink(r.Context(), int64(decodedID), true)
		if err != nil {
			http.NotFound(w, r)
			return
		}

		http.Redirect(w, r, link.URL, http.StatusFound)
	}
}

type JD map[string]any

func writeJSON(w http.ResponseWriter, status int, data JD) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Error("failed to write json", "err", err)
	}
}

func (h *Handler) APIVersion() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, JD{"version": utils.GetAppVersion()})
	}
}

func (h *Handler) Login() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var data struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			writeJSON(w, http.StatusBadRequest, JD{"error": "invalid request body"})
			return
		}
		if data.Username == "" || data.Password == "" {
			writeJSON(w, http.StatusBadRequest, JD{"error": "missing required fields"})
			return
		}

		user, err := h.Store.RetrieveUser(r.Context(), data.Username)
		if err != nil || !utils.VerifyPasswordHash(user.PasswordHash, data.Password) {
			writeJSON(w, http.StatusUnauthorized, JD{"error": "incorrect username and/or password"})
			return
		}

		tokenStr, err := utils.GenerateRandomString(32)
		if err != nil {
			slog.Error("failed to generate token string", "err", err)
			writeJSON(w, http.StatusInternalServerError, JD{"error": "internal error"})
			return
		}

		token, err := h.Store.CreateToken(r.Context(), tokenStr, user.ID)
		if err != nil {
			slog.Error("failed to create token", "err", err)
			writeJSON(w, http.StatusInternalServerError, JD{"error": "internal error"})
			return
		}

		writeJSON(w, http.StatusCreated, JD{"token": token.Token})
	}
}

func (h *Handler) Logout() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authState, ok := r.Context().Value(ctxAuthStateKey{}).(*ctxAuthState)
		if !ok || authState == nil || authState.User == nil {
			writeJSON(w, http.StatusUnauthorized, JD{"error": "unauthorized"})
			return
		}

		var tokens []string
		if r.URL.Query().Get("all") == "true" {
			userTokens, err := h.Store.RetrieveAllTokens(r.Context(), authState.User.ID)
			if err != nil {
				slog.Error("failed to list tokens", "err", err)
				writeJSON(w, http.StatusInternalServerError, JD{"error": "internal error"})
				return
			}
			tokens = make([]string, len(userTokens))
			for i, userToken := range userTokens {
				tokens[i] = userToken.Token
			}
		} else {
			if authState.Scheme != "bearer" {
				writeJSON(w, http.StatusBadRequest, JD{"error": "bearer token required"})
				return
			}
			token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if token != "" {
				tokens = append(tokens, token)
			}
		}

		if err := h.Store.DeleteTokens(r.Context(), tokens); err != nil {
			slog.Error("failed to delete tokens", "err", err)
			writeJSON(w, http.StatusInternalServerError, JD{"error": "internal error"})
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func defaultQuery(r *http.Request, key, defaultValue string) string {
	if values, ok := r.URL.Query()[key]; ok && len(values) > 0 {
		return values[0]
	}
	return defaultValue
}

func getUserOrRestrict(w http.ResponseWriter, r *http.Request) *db.User {
	authState, ok := r.Context().Value(ctxAuthStateKey{}).(*ctxAuthState)
	if ok && authState != nil && authState.User != nil {
		return authState.User
	}
	writeJSON(w, http.StatusUnauthorized, JD{"error": "unauthorized"})
	return nil
}

func (h *Handler) LinkList() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := getUserOrRestrict(w, r)
		if user == nil {
			return
		}

		limit, err := strconv.ParseInt(defaultQuery(r, "limit", "10"), 10, 64)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, JD{"error": "invalid limit value"})
			return
		}
		if limit < 1 || limit > 100 {
			writeJSON(w, http.StatusBadRequest, JD{"error": "limit must be between 1 and 100"})
			return
		}

		offset, err := strconv.ParseInt(defaultQuery(r, "offset", "0"), 10, 64)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, JD{"error": "invalid offset value"})
			return
		}
		if offset < 0 {
			writeJSON(w, http.StatusBadRequest, JD{"error": "offset must not be negative"})
			return
		}

		totalLinkCount, links, err := h.Store.RetrieveLinksForUser(r.Context(), user.ID, limit, offset)
		if err != nil {
			slog.Error("failed to list links", "err", err)
			writeJSON(w, http.StatusInternalServerError, JD{"error": "internal error"})
			return
		}

		results := make([]JD, len(links))
		for i, link := range links {
			encodedID := h.Codec.Encode(int(link.ID))
			results[i] = JD{
				"id":         encodedID,
				"url":        link.URL,
				"short_url":  fmt.Sprintf("%s/%s", utils.GetBaseURL(h.Conf), encodedID),
				"visits":     link.Visits,
				"created_at": link.CreatedAt,
			}
		}

		writeJSON(w, http.StatusOK, JD{
			"results": results,
			"total":   totalLinkCount,
			"limit":   limit,
			"offset":  offset,
			"prefix":  utils.GetBaseURL(h.Conf),
		})
	}
}

func (h *Handler) LinkCreate() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := getUserOrRestrict(w, r)
		if user == nil {
			return
		}

		var data struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			writeJSON(w, http.StatusBadRequest, JD{"error": "invalid request body"})
			return
		}
		if data.URL == "" {
			writeJSON(w, http.StatusBadRequest, JD{"error": "url is required"})
			return
		}

		parsedURL, err := url.Parse(data.URL)
		if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
			writeJSON(w, http.StatusBadRequest, JD{"error": "url is invalid"})
			return
		}

		link, err := h.Store.CreateLink(r.Context(), data.URL, user.ID)
		if err != nil {
			slog.Error("failed to create link", "err", err)
			writeJSON(w, http.StatusInternalServerError, JD{"error": "internal error"})
			return
		}

		encodedID := h.Codec.Encode(int(link.ID))
		if encodedID == "api" {
			writeJSON(w, http.StatusInternalServerError, JD{"error": "please try again"})
			return
		}

		writeJSON(w, http.StatusCreated, JD{
			"id":         encodedID,
			"url":        link.URL,
			"short_url":  fmt.Sprintf("%s/%s", utils.GetBaseURL(h.Conf), encodedID),
			"visits":     link.Visits,
			"created_at": link.CreatedAt,
		})
	}
}

func (h *Handler) LinkDetails() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := getUserOrRestrict(w, r)
		if user == nil {
			return
		}

		encodedID := r.PathValue("id")
		if encodedID == "" {
			writeJSON(w, http.StatusNotFound, JD{"error": "not found"})
			return
		}

		decodedID := h.Codec.Decode(encodedID)

		link, err := h.Store.RetrieveLink(r.Context(), int64(decodedID), false)
		if err != nil {
			writeJSON(w, http.StatusNotFound, JD{"error": "not found"})
			return
		}

		if user.ID != link.CreatedBy {
			writeJSON(w, http.StatusForbidden, JD{"error": "permission denied"})
			return
		}

		writeJSON(w, http.StatusOK, JD{
			"id":         encodedID,
			"url":        link.URL,
			"short_url":  fmt.Sprintf("%s/%s", utils.GetBaseURL(h.Conf), encodedID),
			"visits":     link.Visits,
			"created_at": link.CreatedAt,
		})
	}
}

func (h *Handler) LinkDelete(cache *linkCache) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := getUserOrRestrict(w, r)
		if user == nil {
			return
		}

		encodedID := r.PathValue("id")
		if encodedID == "" {
			writeJSON(w, http.StatusNotFound, JD{"error": "not found"})
			return
		}

		decodedID := h.Codec.Decode(encodedID)

		link, err := h.Store.RetrieveLink(r.Context(), int64(decodedID), false)
		if err != nil {
			writeJSON(w, http.StatusNotFound, JD{"error": "not found"})
			return
		}

		if user.ID != link.CreatedBy {
			writeJSON(w, http.StatusForbidden, JD{"error": "permission denied"})
			return
		}

		if err := h.Store.DeleteLink(r.Context(), link.ID); err != nil {
			slog.Error("failed to delete link", "err", err)
			writeJSON(w, http.StatusInternalServerError, JD{"error": "internal error"})
			return
		}

		if h.Conf.Server.UseCache && cache != nil {
			cache.Remove(encodedID)
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) UserList() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		users, err := h.Store.RetrieveAllUsers(r.Context())
		if err != nil {
			slog.Error("failed to list users", "err", err)
			writeJSON(w, http.StatusInternalServerError, JD{"error": "internal error"})
			return
		}

		results := make([]JD, len(users))
		for i, user := range users {
			results[i] = JD{
				"username":   user.Username,
				"is_admin":   user.IsAdmin,
				"created_at": user.CreatedAt,
			}
		}

		writeJSON(w, http.StatusOK, JD{"results": results})
	}
}

func (h *Handler) UserCreate() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var data struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			writeJSON(w, http.StatusBadRequest, JD{"error": "invalid request body"})
			return
		}
		if data.Username == "" || data.Password == "" {
			writeJSON(w, http.StatusBadRequest, JD{"error": "missing required fields"})
			return
		}

		if validityErr := utils.CheckUsernameValidity(data.Username); validityErr != nil {
			writeJSON(w, http.StatusBadRequest, JD{"error": validityErr.Error()})
			return
		}

		if validityErr := utils.CheckPasswordStrengthValidity(data.Password); validityErr != nil {
			writeJSON(w, http.StatusBadRequest, JD{"error": validityErr.Error()})
			return
		}

		passwordHash, err := utils.HashPassword(data.Password)
		if err != nil {
			slog.Error("failed to hash password", "err", err)
			writeJSON(w, http.StatusInternalServerError, JD{"error": "internal error"})
			return
		}

		user, err := h.Store.CreateUser(r.Context(), data.Username, passwordHash)
		var taken db.UsernameTakenError
		if errors.As(err, &taken) {
			writeJSON(w, http.StatusConflict, JD{"error": err.Error()})
			return
		}
		if err != nil {
			slog.Error("failed to create user", "err", err)
			writeJSON(w, http.StatusInternalServerError, JD{"error": "internal error"})
			return
		}

		writeJSON(w, http.StatusCreated, JD{
			"username":   user.Username,
			"is_admin":   user.IsAdmin,
			"created_at": user.CreatedAt,
		})
	}
}

func (h *Handler) UserDetailsOrEdit() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var data struct {
			Password string `json:"password"`
		}

		user, err := h.Store.RetrieveUser(r.Context(), r.PathValue("username"))
		if err != nil {
			writeJSON(w, http.StatusNotFound, JD{"error": "user not found"})
			return
		}

		if r.Method == "GET" {
			goto respondWithUserDetails
		}

		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			writeJSON(w, http.StatusBadRequest, JD{"error": "invalid request body"})
			return
		}

		if data.Password != "" {
			if validityErr := utils.CheckPasswordStrengthValidity(data.Password); validityErr != nil {
				writeJSON(w, http.StatusBadRequest, JD{"error": validityErr.Error()})
				return
			}
			passwordHash, err := utils.HashPassword(data.Password)
			if err != nil {
				slog.Error("failed to hash password", "err", err)
				writeJSON(w, http.StatusInternalServerError, JD{"error": "internal error"})
				return
			}
			if err := h.Store.UpdatePassword(r.Context(), user.ID, passwordHash); err != nil {
				slog.Error("failed to update password", "err", err)
				writeJSON(w, http.StatusInternalServerError, JD{"error": "internal error"})
				return
			}
		}

	respondWithUserDetails:
		writeJSON(w, http.StatusOK, JD{
			"username":   user.Username,
			"is_admin":   user.IsAdmin,
			"created_at": user.CreatedAt,
		})
	}
}

func (h *Handler) UserDelete() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := h.Store.RetrieveUser(r.Context(), r.PathValue("username"))
		if err != nil {
			writeJSON(w, http.StatusNotFound, JD{"error": "user not found"})
			return
		}

		if user.IsAdmin {
			writeJSON(w, http.StatusForbidden, JD{"error": "target user is admin"})
			return
		}

		if err := h.Store.DeleteUser(r.Context(), user.ID); err != nil {
			slog.Error("failed to delete user", "err", err)
			writeJSON(w, http.StatusInternalServerError, JD{"error": "internal error"})
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
