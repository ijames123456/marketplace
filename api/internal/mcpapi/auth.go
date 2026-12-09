package mcpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ijames123456/marketplace/api/internal/auth"
)

// Authenticator is the one thing the adapter needs from the auth domain. It is
// satisfied by *auth.Service, so token rules (prefix, hash, expiry) stay there.
type Authenticator interface {
	// AuthenticateAgent returns the agent a token speaks for, or an error
	// wrapping auth.ErrUnauthenticated for a bad, unknown or expired token.
	AuthenticateAgent(ctx context.Context, token string) (auth.Agent, error)
}

// extraTokenID is the TokenInfo.Extra key that carries the token ID.
const extraTokenID = "token_id"

// errInvalidToken is all the client learns about a rejected token. It wraps the
// SDK's sentinel, which is what turns the answer into 401 invalid_token.
var errInvalidToken = fmt.Errorf("%w", mcpauth.ErrInvalidToken)

// newVerifier returns the SDK token verifier backed by a.
//
// The SDK sends the text of any error that does not wrap ErrInvalidToken to
// the client with status 500. A storage error can name tables or hosts, so the
// verifier logs it and returns a fixed error instead. a must not be nil;
// logger receives storage failures.
func newVerifier(a Authenticator, logger *slog.Logger) mcpauth.TokenVerifier {
	return func(ctx context.Context, token string, _ *http.Request) (*mcpauth.TokenInfo, error) {
		agent, err := a.AuthenticateAgent(ctx, token)
		if errors.Is(err, auth.ErrUnauthenticated) {
			return nil, errInvalidToken
		}
		if err != nil {
			logger.Error("mcp token check failed", "error", err)
			return nil, errors.New("internal error")
		}
		return toTokenInfo(agent), nil
	}
}

// toTokenInfo converts agent to the SDK's TokenInfo. The SDK refuses a zero
// expiry, so one is set a minute ahead: the real expiry was already checked by
// the Service against its own clock, on this very request.
func toTokenInfo(agent auth.Agent) *mcpauth.TokenInfo {
	scopes := make([]string, len(agent.Scopes))
	for i, s := range agent.Scopes {
		scopes[i] = string(s)
	}
	return &mcpauth.TokenInfo{
		Scopes:     scopes,
		Expiration: time.Now().Add(time.Minute),
		UserID:     agent.UserID,
		Extra:      map[string]any{extraTokenID: agent.TokenID},
	}
}

// requireScope checks that the token of this call holds scope. It returns the
// owner's user ID, which is the only identity a tool may act for, or an error
// that is safe to show to the model.
//
// It fails closed: a call with no token information (which cannot happen
// behind the bearer middleware) is refused. A missing scope is a tool error,
// not HTTP 403, because the tool name is only known after the body is parsed.
func requireScope(req *mcp.CallToolRequest, scope auth.Scope) (userID string, err error) {
	extra := req.GetExtra()
	if extra == nil || extra.TokenInfo == nil || extra.TokenInfo.UserID == "" {
		return "", errNoToken
	}
	if !slices.Contains(extra.TokenInfo.Scopes, string(scope)) {
		return "", fmt.Errorf("this token does not have the %s scope", scope)
	}
	return extra.TokenInfo.UserID, nil
}

// errNoToken is returned when a call carries no usable token information.
var errNoToken = errors.New("this call has no valid token")
