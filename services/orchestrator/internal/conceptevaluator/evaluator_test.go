package conceptevaluator

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/agents"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/agents/conceptdesigner"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/modelrouter"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/promptloader"
)

func testConcept() conceptdesigner.GameConcept {
	return conceptdesigner.GameConcept{
		Title: "Gravity Garden", Genre: "Puzzle", CoreGameplayLoop: []string{"Rotate gravity", "Grow paths"},
		TargetAudience: "Mobile puzzle players", UniqueHook: "Plants grow with gravity",
		Mechanics:   []conceptdesigner.Mechanic{{Name: "Gravity", Description: "Rotate the garden"}},
		Progression: "More complex gardens", TargetSessionMinutes: 10, DevelopmentComplexity: "Low",
	}
}

func scores(a, b, c, d int, guidance string) string {
	return fmt.Sprintf(`{"originality":{"score":%d,"reasoning":"Distinct hook"},"feasibility":{"score":%d,"reasoning":"Scope"},"engagement":{"score":%d,"reasoning":"Loop"},"completeness":{"score":%d,"reasoning":"Brief"},"revision_guidance":%s}`, a, b, c, d, guidance)
}

func TestEvaluateDecisionsAndValidation(t *testing.T) {
	tests := []struct {
		name, content, decision, wantError string
		average                            float64
	}{
		{"exact threshold", scores(5, 7, 8, 8, `[]`), "passed", "", 7},
		{"just below average", scores(6, 7, 7, 7, `["Improve the hook"]`), "revision_required", "", 6.75},
		{"low score despite high average", scores(4, 10, 10, 10, `["Improve originality"]`), "revision_required", "", 8.5},
		{"minimum score", scores(1, 5, 5, 5, `["Improve originality"]`), "revision_required", "", 4},
		{"out of range zero", scores(0, 7, 7, 7, `[]`), "", "originality score", 0},
		{"out of range eleven", scores(7, 11, 7, 7, `[]`), "", "feasibility score", 0},
		{"missing score", `{"originality":{"reasoning":"missing"}}`, "", "originality score", 0},
		{"missing reasoning", strings.Replace(scores(7, 7, 7, 7, `[]`), `"Distinct hook"`, `" "`, 1), "", "originality reasoning", 0},
		{"missing guidance for weak", scores(4, 7, 7, 7, `[]`), "", "guidance is required", 0},
		{"missing guidance field", strings.Replace(scores(7, 7, 7, 7, `[]`), `,"revision_guidance":[]`, ``, 1), "", "must be an array", 0},
		{"null guidance", scores(7, 7, 7, 7, `null`), "", "must be an array", 0},
		{"blank guidance", scores(4, 7, 7, 7, `[" "]`), "", "cannot be blank", 0},
		{"malformed JSON", `{`, "", "decode concept evaluation", 0},
		{"unknown field", strings.Replace(scores(7, 7, 7, 7, `[]`), `"revision_guidance"`, `"other"`, 1), "", "unknown field", 0},
		{"extra JSON", scores(7, 7, 7, 7, `[]`) + `{}`, "", "additional content", 0},
		{"fractional score", strings.Replace(scores(7, 7, 7, 7, `[]`), `"score":7`, `"score":7.5`, 1), "", "decode concept evaluation", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request modelrouter.ChatRequest
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
					http.Error(w, "bad request", http.StatusBadRequest)
					return
				}
				if request.Model != "example-local-model" || request.Format != "json" || request.Think == nil || *request.Think || len(request.Messages) != 2 || !strings.Contains(request.Messages[1].Content, "keyboard controls") || !strings.Contains(request.Messages[1].Content, "Gravity Garden") {
					t.Errorf("unexpected evaluator request: %+v", request)
				}
				if err := json.NewEncoder(w).Encode(modelrouter.ChatResponse{Model: "example-local-model", Message: modelrouter.Message{Content: tt.content}}); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			client, err := modelrouter.NewClient(server.URL, "example-local-model")
			if err != nil {
				t.Fatal(err)
			}
			evaluator := New(client, promptloader.New(filepath.Join("..", "..", "..", "..", "prompts")))
			got, err := evaluator.Evaluate(context.Background(), agent.Task{Objective: "Design a mobile puzzle", Constraints: []string{"keyboard controls"}}, testConcept())
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("got error %v, want %q", err, tt.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Decision != tt.decision || got.Average != tt.average || got.Model != "example-local-model" {
				t.Fatalf("unexpected evaluation: %+v", got)
			}
		})
	}
}

func TestEvaluateFailureCases(t *testing.T) {
	task := agent.Task{Objective: "A puzzle"}
	if _, err := New(nil, nil).Evaluate(context.Background(), task, testConcept()); err == nil || !strings.Contains(err.Error(), "model client") {
		t.Fatalf("missing model: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	client, err := modelrouter.NewClient(server.URL, "example-model")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(client, nil).Evaluate(context.Background(), task, testConcept()); err == nil || !strings.Contains(err.Error(), "prompt loader") {
		t.Fatalf("missing loader: %v", err)
	}
	e := New(client, promptloader.New(filepath.Join("..", "..", "..", "..", "prompts")))
	if _, err := e.Evaluate(context.Background(), agent.Task{}, testConcept()); err == nil || !strings.Contains(err.Error(), "objective") {
		t.Fatalf("missing objective: %v", err)
	}
	if _, err := e.Evaluate(context.Background(), task, conceptdesigner.GameConcept{}); err == nil || !strings.Contains(err.Error(), "invalid concept") {
		t.Fatalf("invalid concept: %v", err)
	}
	if _, err := New(client, promptloader.New(t.TempDir())).Evaluate(context.Background(), task, testConcept()); err == nil || !strings.Contains(err.Error(), "load concept evaluator prompt") {
		t.Fatalf("missing prompt: %v", err)
	}
	if _, err := e.Evaluate(context.Background(), task, testConcept()); err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("model failure: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.Evaluate(ctx, task, testConcept()); err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("cancellation: %v", err)
	}
}
