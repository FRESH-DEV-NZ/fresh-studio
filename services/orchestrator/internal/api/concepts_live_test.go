package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/agents/conceptdesigner"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/conceptevaluator"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/modelrouter"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/promptloader"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/store"
)

func TestLiveOllamaConceptPipeline(t *testing.T) {
	if os.Getenv("FRESH_STUDIO_LIVE_OLLAMA_TESTS") != "1" {
		t.Skip("set FRESH_STUDIO_LIVE_OLLAMA_TESTS=1 and FRESH_STUDIO_TEST_MODELS to run local model tests")
	}
	models := strings.Split(os.Getenv("FRESH_STUDIO_TEST_MODELS"), ",")
	host := os.Getenv("OLLAMA_HOST")
	if strings.TrimSpace(host) == "" {
		host = "http://localhost:11434"
	}
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" {
			t.Fatal("FRESH_STUDIO_TEST_MODELS must list installed Ollama models")
		}
		t.Run(model, func(t *testing.T) {
			client, err := modelrouter.NewClient(host, model)
			if err != nil {
				t.Fatal(err)
			}
			prompts := promptloader.New(filepath.Join("..", "..", "..", "..", "prompts"))
			mux := testMux(testStore(t), conceptdesigner.NewConceptDesigner(client, prompts), conceptevaluator.New(client, prompts))
			body := `{"id":"test-001","objective":"Design a casual puzzle game","context":"For browser players who enjoy short sessions","constraints":["Keyboard controls","Small indie scope"]}`
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/concepts", strings.NewReader(body)))
			if rec.Code != http.StatusOK {
				t.Fatalf("concept generation and evaluation failed: status %d, body %s", rec.Code, rec.Body.String())
			}
			var result struct {
				EvaluationID string                      `json:"evaluation_id"`
				Evaluation   conceptevaluator.Evaluation `json:"evaluation"`
				Output       conceptdesigner.GameConcept `json:"output"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if err := result.Output.Validate(); err != nil {
				t.Fatalf("invalid generated concept: %v", err)
			}
			if result.EvaluationID == "" || (result.Evaluation.Decision != "passed" && result.Evaluation.Decision != "revision_required") {
				t.Fatalf("invalid evaluation: %+v", result.Evaluation)
			}
			get := httptest.NewRecorder()
			mux.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/concept-evaluations/"+result.EvaluationID, nil))
			if get.Code != http.StatusOK {
				t.Fatalf("retrieve evaluation: status %d, body %s", get.Code, get.Body.String())
			}
			var saved store.ConceptEvaluation
			if err := json.Unmarshal(get.Body.Bytes(), &saved); err != nil {
				t.Fatal(err)
			}
			if saved.Task.ID != "test-001" || saved.Concept.Title != result.Output.Title || saved.Evaluation.Decision != result.Evaluation.Decision {
				t.Fatalf("unexpected saved evaluation: %+v", saved)
			}
			t.Logf("model=%s title=%q average=%.2f decision=%s", model, result.Output.Title, result.Evaluation.Average, result.Evaluation.Decision)
		})
	}
}
