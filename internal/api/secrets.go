package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/secrets"
)

func (a *API) secretRoutes() {
	a.Handle("GET /secrets", a.listSecrets)
	a.HandleToken("PUT /secrets/{name}", a.putSecret)
	a.HandleToken("POST /secrets/{name}", a.putSecret)
	a.Handle("DELETE /secrets/{name}", a.deleteSecret)
}

// SecretUse is a tool that declares a secret.
type SecretUse struct {
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Required bool   `json:"required"`
}

// SecretView is a stored and/or declared secret, without its value.
type SecretView struct {
	secrets.Meta
	Set    bool        `json:"set"`
	Status string      `json:"status"` // missing | ok | expiring | expired
	Help   string      `json:"help,omitempty"`
	UsedBy []SecretUse `json:"used_by"`
}

// secretViews merges stored secrets with the secrets tools declare.
func (a *API) secretViews(r *http.Request) ([]SecretView, error) {
	stored, err := a.Secrets.List(r.Context())
	if err != nil {
		return nil, err
	}
	now := time.Now()
	byName := map[string]*SecretView{}
	var order []string
	for _, m := range stored {
		byName[m.Name] = &SecretView{Meta: m, Set: true, Status: m.Status(now), UsedBy: []SecretUse{}}
		order = append(order, m.Name)
	}
	if a.Tools != nil {
		for _, t := range a.Tools.List() {
			if t.Manifest == nil {
				continue
			}
			for _, s := range t.Manifest.Secrets {
				v, ok := byName[s.Name]
				if !ok {
					v = &SecretView{Meta: secrets.Meta{Name: s.Name, Type: s.Type, CookieDomains: []string{}}, Status: "missing", UsedBy: []SecretUse{}}
					byName[s.Name] = v
					order = append(order, s.Name)
				}
				if v.Help == "" {
					v.Help = s.Help
				}
				v.UsedBy = append(v.UsedBy, SecretUse{Slug: t.Slug, Title: t.Manifest.Title, Required: s.Required})
			}
		}
	}
	slices.Sort(order)
	out := make([]SecretView, 0, len(order))
	for _, n := range order {
		out = append(out, *byName[n])
	}
	return out, nil
}

func (a *API) listSecrets(w http.ResponseWriter, r *http.Request) {
	views, err := a.secretViews(r)
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"secrets": views})
}

// declaredType returns the type tools declare for a secret ("" if none).
func (a *API) declaredType(name string) string {
	if a.Tools == nil {
		return ""
	}
	for _, t := range a.Tools.List() {
		if t.Manifest == nil {
			continue
		}
		for _, s := range t.Manifest.Secrets {
			if s.Name == name {
				return s.Type
			}
		}
	}
	return ""
}

func (a *API) putSecret(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req struct {
		Type  string `json:"type"`
		Value string `json:"value"`
	}
	if !ReadJSONLimit(w, r, &req, 2*secrets.MaxSize) {
		return
	}
	declared := a.declaredType(name)
	if req.Type == "" {
		req.Type = declared
		if req.Type == "" {
			req.Type = secrets.TypeFile
		}
	}
	if declared != "" && req.Type != declared {
		WriteError(w, http.StatusBadRequest, "tools expect "+name+" to be a "+declared+" secret")
		return
	}
	m, warnings, err := a.Secrets.Put(r.Context(), name, req.Type, []byte(req.Value), requestVia(r))
	switch {
	case errors.Is(err, secrets.ErrInvalidName), errors.Is(err, secrets.ErrInvalidType),
		errors.Is(err, secrets.ErrEmpty), errors.Is(err, secrets.ErrTooLarge):
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	case err != nil:
		a.Internal(w, r, err)
		return
	}
	if warnings == nil {
		warnings = []string{}
	}
	a.Logger.Info("secret updated", "name", name, "via", requestVia(r), "warnings", strings.Join(warnings, "; "))
	WriteJSON(w, http.StatusOK, map[string]any{
		"name": m.Name, "secret": SecretView{Meta: m, Set: true, Status: m.Status(time.Now()), UsedBy: []SecretUse{}},
		"warnings": warnings,
	})
}

func (a *API) deleteSecret(w http.ResponseWriter, r *http.Request) {
	ok, err := a.Secrets.Delete(r.Context(), r.PathValue("name"))
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	if !ok {
		WriteError(w, http.StatusNotFound, "secret not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
