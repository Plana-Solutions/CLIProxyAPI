package registry

import (
	"testing"
	"time"
)

// A credential that hits a transient upstream failure must not make its model
// vanish from model lists: Codex clients cache /v1/models and drop a model they
// no longer see, so a short outage would remove it from their pickers until the
// next catalog refresh. Credentials that will not recover on their own still
// hide the model.
func TestModelRegistry_TransientSuspensionKeepsModelListed(t *testing.T) {
	baseNow := time.Date(2026, 12, 19, 10, 22, 39, 0, time.UTC)
	tests := []struct {
		name       string
		reason     string
		until      time.Time
		wantListed bool
	}{
		{name: "transient upstream failure stays listed", reason: "transient", until: baseNow.Add(30 * time.Second), wantListed: true},
		{name: "unauthorized credential is hidden", reason: "unauthorized", until: baseNow.Add(30 * time.Minute), wantListed: false},
		{name: "open-ended disabled credential is hidden", reason: "disabled", wantListed: false},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			const modelID = "gpt-6.3-astra"
			r := newTestModelRegistry()
			r.nowFunc = func() time.Time { return baseNow }
			r.RegisterClient("codex-auth", "codex", []*ModelInfo{{ID: modelID, OwnedBy: "openai"}})
			epoch := r.ClientRegistrationEpoch("codex-auth")
			if !r.ApplyClientModelProjections("codex-auth", epoch, 1, []ClientModelProjection{
				{ModelID: modelID, Suspended: true, SuspendReason: testCase.reason, SuspendUntil: testCase.until},
			}) {
				t.Fatal("expected projection to apply")
			}

			if got := listedIDs(r.GetAvailableModels("openai"))[modelID]; got != testCase.wantListed {
				t.Errorf("GetAvailableModels listed %s = %v, want %v", modelID, got, testCase.wantListed)
			}
			if got := infoIDs(r.GetAvailableModelInfos())[modelID]; got != testCase.wantListed {
				t.Errorf("GetAvailableModelInfos listed %s = %v, want %v", modelID, got, testCase.wantListed)
			}
			if got := infoIDs(r.GetAvailableModelsByProvider("codex"))[modelID]; got != testCase.wantListed {
				t.Errorf("GetAvailableModelsByProvider listed %s = %v, want %v", modelID, got, testCase.wantListed)
			}
			if got := r.GetModelCount(modelID); got != 0 {
				t.Errorf("GetModelCount(%s) = %d, want 0 while the only client is suspended", modelID, got)
			}
		})
	}
}
