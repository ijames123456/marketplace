package accounts

import (
	"net/http"
	"time"

	"github.com/ijames123456/marketplace/api/internal/auth"
)

// agentTokenRequest is the JSON body of POST /agent-tokens. There is no user
// ID: the owner is the logged-in user, never something the body can claim.
type agentTokenRequest struct {
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
}

// agentTokenDTO is what the owner sees once, right after creating a token.
// Token is the only copy of the secret: the server keeps just its hash.
type agentTokenDTO struct {
	ID        string    `json:"id"`
	Token     string    `json:"token"`
	Name      string    `json:"name"`
	Scopes    []string  `json:"scopes"`
	ExpiresAt time.Time `json:"expires_at"`
}

// toAgentTokenDTO returns the public form of t.
func toAgentTokenDTO(t auth.IssuedAgentToken) agentTokenDTO {
	scopes := make([]string, len(t.Scopes))
	for i, s := range t.Scopes {
		scopes[i] = string(s)
	}
	return agentTokenDTO{ID: t.ID, Token: t.Value, Name: t.Name, Scopes: scopes, ExpiresAt: t.ExpiresAt}
}

// createAgentToken answers POST /agent-tokens: 201 with the new token, shown
// this once, or a problem. It must be wrapped in RequireUser, which means only
// a logged-in person can issue a token: an agent token is not accepted here,
// so an agent cannot mint a second token or widen its own scopes.
func (h *Handler) createAgentToken(w http.ResponseWriter, r *http.Request) {
	var req agentTokenRequest
	if !h.rsp.ReadBody(w, r, &req) {
		return
	}
	u, _ := CurrentUser(r.Context())
	t, err := h.auth.IssueAgentToken(r.Context(), u.ID, req.Name, req.Scopes)
	if err != nil {
		h.rsp.Error(w, r, err)
		return
	}
	// RequireUser already set Cache-Control: no-store, which matters most here.
	h.rsp.JSON(w, r, http.StatusCreated, toAgentTokenDTO(t))
}

// deleteAgentToken answers DELETE /agent-tokens/{id}: 204 also when the token
// does not exist or belongs to someone else, so the answer reveals nothing
// about other people's tokens. It must be wrapped in RequireUser.
func (h *Handler) deleteAgentToken(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r.Context())
	if err := h.auth.RevokeAgentToken(r.Context(), u.ID, r.PathValue("id")); err != nil {
		h.rsp.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
