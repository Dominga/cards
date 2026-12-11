package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Dominga/cards/internal/auth"
	"github.com/Dominga/cards/internal/store"
	"github.com/Dominga/cards/internal/web"
)

// userChanges is the body of the user endpoints. A nil field stays unchanged;
// for POST only username and password are required.
type userChanges struct {
	Username    *string `json:"username"`
	DisplayName *string `json:"display_name"`
	Password    *string `json:"password"`
	IsAdmin     *bool   `json:"is_admin"`
	Disabled    *bool   `json:"disabled"`
}

// listUsers answers GET /api/v1/users. Every signed-in user may call it: the
// list feeds the member pickers.
func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.Users(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list := make([]publicUser, 0, len(users))
	for _, u := range users {
		list = append(list, toPublicUser(u))
	}
	web.JSON(w, http.StatusOK, struct {
		Users []publicUser `json:"users"`
	}{list})
}

// createUser adds a user. There is no open registration: only admins do this.
func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var req userChanges
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	if req.Username == nil || req.Password == nil {
		web.Error(w, http.StatusBadRequest, "validation", "User name and password are required.")
		return
	}

	user := &store.User{
		Username:       auth.NormalizeUsername(*req.Username),
		Locale:         store.DefaultLocale,
		RemindersScope: store.ScopeAll,
	}
	if req.DisplayName != nil {
		user.DisplayName = strings.TrimSpace(*req.DisplayName)
	}
	if req.IsAdmin != nil {
		user.IsAdmin = *req.IsAdmin
	}
	hash, ok := s.credentials(w, user.Username, *req.Password)
	if !ok {
		return
	}
	if err := s.store.CreateUser(r.Context(), user, hash); err != nil {
		if errors.Is(err, store.ErrConflict) {
			web.Error(w, http.StatusConflict, "username_taken", "This user name is already taken.")
			return
		}
		s.fail(w, r, err)
		return
	}
	s.log.Info("user created", "username", user.Username, "by", current(r).Username)
	web.JSON(w, http.StatusCreated, toPublicUser(user))
}

// updateUser changes a user: name, password, admin flag or disabled state.
func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req userChanges
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}

	user, err := s.store.UserByID(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// User names never change: they are the CalDAV login stored on every phone.
	if req.Username != nil && auth.NormalizeUsername(*req.Username) != user.Username {
		web.Error(w, http.StatusBadRequest, "validation", "The user name cannot be changed.")
		return
	}
	wasActiveAdmin := user.IsAdmin && user.Active()

	if req.DisplayName != nil {
		user.DisplayName = strings.TrimSpace(*req.DisplayName)
		if len([]rune(user.DisplayName)) > maxNameLength {
			web.Error(w, http.StatusBadRequest, "validation", "The display name is too long.")
			return
		}
	}
	if req.IsAdmin != nil {
		user.IsAdmin = *req.IsAdmin
	}
	if req.Disabled != nil && *req.Disabled != !user.Active() {
		if *req.Disabled {
			user.DisabledAt = store.Now()
		} else {
			user.DisabledAt = ""
		}
	}

	// An active admin who stops being one must leave another active admin behind,
	// otherwise nobody could manage the users any more.
	if wasActiveAdmin && !(user.IsAdmin && user.Active()) {
		count, err := s.store.CountAdmins(r.Context())
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if count <= 1 {
			web.Error(w, http.StatusConflict, "last_admin", "The last administrator cannot be demoted or disabled.")
			return
		}
	}

	if req.Password != nil {
		hash, ok := s.credentials(w, user.Username, *req.Password)
		if !ok {
			return
		}
		// A new password ends every session of the user, except the one that set it.
		keep := ""
		if me := current(r); me.ID == user.ID {
			keep = auth.SessionFrom(r.Context()).ID
		}
		if err := s.store.SetPassword(r.Context(), user.ID, hash, keep); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if err := s.store.UpdateUser(r.Context(), user); err != nil {
		s.fail(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, toPublicUser(user))
}

// deleteUser removes a user.
func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	user, err := s.store.UserByID(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if user.IsAdmin && user.Active() {
		count, err := s.store.CountAdmins(r.Context())
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if count <= 1 {
			web.Error(w, http.StatusConflict, "last_admin", "The last administrator cannot be deleted.")
			return
		}
	}
	if err := s.store.DeleteUser(r.Context(), user.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("user deleted", "username", user.Username, "by", current(r).Username)
	w.WriteHeader(http.StatusNoContent)
}

// pathID reads the {id} path value as a positive number.
func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	var id int64
	if _, err := fmt.Sscanf(r.PathValue("id"), "%d", &id); err != nil || id <= 0 {
		web.Error(w, http.StatusBadRequest, "validation", "Invalid id.")
		return 0, false
	}
	return id, true
}
