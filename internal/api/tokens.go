package api

import (
	"net/http"
	"strconv"
)

func (a *API) listTokens(w http.ResponseWriter, r *http.Request) {
	toks, err := a.Auth.ListTokens(r.Context())
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"tokens": toks})
}

// createToken returns the token once; only its hash is stored.
func (a *API) createToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !ReadJSON(w, r, &req) {
		return
	}
	raw, tok, err := a.Auth.CreateToken(r.Context(), req.Name)
	if err != nil {
		WriteFieldErrors(w, err.Error(), map[string]string{"name": err.Error()})
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"token": raw, "info": tok})
}

func (a *API) deleteToken(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ok, err := a.Auth.DeleteToken(r.Context(), id)
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	if !ok {
		WriteError(w, http.StatusNotFound, "token not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
