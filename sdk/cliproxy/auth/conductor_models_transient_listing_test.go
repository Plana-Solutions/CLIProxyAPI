package auth

import (
	"context"
	"net/http"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
)

// A model whose only credential fails with a transient upstream error stays in
// /v1/models while the selector keeps skipping the credential. A credential
// rejected as unauthorized still takes its model out of the list.
func TestManager_TransientUpstreamFailureKeepsSoleModelListed(t *testing.T) {
	tests := []struct {
		name       string
		authID     string
		modelID    string
		err        *Error
		wantListed bool
	}{
		{
			name:       "503 upstream reset",
			authID:     "codex-transient-503",
			modelID:    "listing-test-astra-503",
			err:        &Error{HTTPStatus: http.StatusServiceUnavailable, Message: "upstream connect error or disconnect/reset before headers. reset reason: connection termination"},
			wantListed: true,
		},
		{
			name:       "401 invalidated token",
			authID:     "codex-transient-401",
			modelID:    "listing-test-astra-401",
			err:        &Error{HTTPStatus: http.StatusUnauthorized, Code: "unauthorized", Message: "Encountered invalidated oauth token"},
			wantListed: false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			m := NewManager(nil, nil, nil)
			auth := &Auth{ID: testCase.authID, Provider: "codex", Status: StatusActive}
			if _, errRegister := m.Register(context.Background(), auth); errRegister != nil {
				t.Fatalf("register auth: %v", errRegister)
			}
			reg := registry.GetGlobalRegistry()
			reg.RegisterClient(auth.ID, "codex", []*registry.ModelInfo{{ID: testCase.modelID, OwnedBy: "openai"}})
			t.Cleanup(func() { reg.UnregisterClient(auth.ID) })

			m.MarkResult(context.Background(), Result{
				AuthID:     auth.ID,
				Provider:   "codex",
				Model:      testCase.modelID,
				RouteModel: testCase.modelID,
				Success:    false,
				Error:      testCase.err,
			})

			if got := openAIListedModelSet(reg.GetAvailableModels("openai"))[testCase.modelID]; got != testCase.wantListed {
				t.Fatalf("/v1/models lists %s = %v, want %v", testCase.modelID, got, testCase.wantListed)
			}
			if got := reg.GetModelCount(testCase.modelID); got != 0 {
				t.Fatalf("GetModelCount(%s) = %d, want 0 while the credential is suspended", testCase.modelID, got)
			}
		})
	}
}
