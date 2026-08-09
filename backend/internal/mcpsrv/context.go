package mcpsrv

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thekogo/learning-platform/backend/internal/identity"
)

func withCaller(ctx context.Context, c identity.Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, c)
}

func callerFrom(ctx context.Context) (identity.Caller, bool) {
	c, ok := ctx.Value(callerKey{}).(identity.Caller)
	return c, ok
}

// recordAgentSeen stamps learners.agent_last_seen_at on every call, and picks
// up the Agent's client name from the `initialize` handshake.
//
// The onboarding page needs to say "your Agent has connected", and the
// handshake is the only message that carries the client's name. Failure here
// never fails the call: an unwritten timestamp is a cosmetic loss.
func (s *Server) recordAgentSeen(learnerID string) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			clientName := ""
			if init, ok := req.(*mcp.ServerRequest[*mcp.InitializeParams]); ok {
				if init.Params != nil && init.Params.ClientInfo != nil {
					clientName = trimClientName(init.Params.ClientInfo.Name)
				}
			}
			if err := s.auth.SeenAgent(ctx, learnerID, clientName); err != nil {
				s.log.WarnContext(ctx, "could not record agent connection",
					"learner_id", learnerID, "method", method, "error", err)
			}
			return next(ctx, method, req)
		}
	}
}
