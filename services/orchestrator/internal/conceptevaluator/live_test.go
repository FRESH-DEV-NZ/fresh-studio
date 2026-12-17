package conceptevaluator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	agent "github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/agents"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/agents/conceptdesigner"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/modelrouter"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/promptloader"
)

func TestLiveOllamaConceptEvaluation(t *testing.T) {
	if os.Getenv("FRESH_STUDIO_LIVE_OLLAMA_TESTS") != "1" {
		t.Skip("set FRESH_STUDIO_LIVE_OLLAMA_TESTS=1 and FRESH_STUDIO_TEST_MODELS to run local model tests")
	}
	models := strings.Split(os.Getenv("FRESH_STUDIO_TEST_MODELS"), ",")
	if strings.TrimSpace(models[0]) == "" {
		t.Fatal("FRESH_STUDIO_TEST_MODELS must list installed Ollama models")
	}
	host := os.Getenv("OLLAMA_HOST")
	if strings.TrimSpace(host) == "" {
		host = "http://localhost:11434"
	}
	prompts := promptloader.New(filepath.Join("..", "..", "..", "..", "prompts"))
	cases := []struct {
		task    agent.Task
		concept conceptdesigner.GameConcept
	}{
		{
			task: agent.Task{ID: "puzzle", Objective: "Design a casual gravity puzzle game", Context: "Browser game for short sessions", Constraints: []string{"Keyboard controls", "Small indie scope"}},
			concept: conceptdesigner.GameConcept{
				Title: "Gravity Garden", Genre: "Puzzle", CoreGameplayLoop: []string{"Rotate gravity", "Guide seeds into soil", "Grow paths to the exit"},
				TargetAudience: "Casual browser players", UniqueHook: "Plants grow in the current direction of gravity",
				Mechanics:   []conceptdesigner.Mechanic{{Name: "Gravity rotation", Description: "Use arrow keys to rotate gravity and guide seeds"}},
				Progression: "Levels introduce obstacles and new plants", TargetSessionMinutes: 10, DevelopmentComplexity: "Low",
			},
		},
		{
			task: agent.Task{ID: "arcade", Objective: "Design an arcade game about repairing a space station", Context: "Solo players", Constraints: []string{"Simple 2D visuals", "Five-minute sessions"}},
			concept: conceptdesigner.GameConcept{
				Title: "Station Scramble", Genre: "Arcade", CoreGameplayLoop: []string{"Find damaged modules", "Repair them before oxygen runs out", "Earn upgrades"},
				TargetAudience: "Solo arcade players", UniqueHook: "Repairs reroute limited station power",
				Mechanics:   []conceptdesigner.Mechanic{{Name: "Power routing", Description: "Switch power between damaged modules to repair them"}},
				Progression: "New hazards appear in later rounds", TargetSessionMinutes: 5, DevelopmentComplexity: "Low",
			},
		},
	}
	for _, name := range models {
		name = strings.TrimSpace(name)
		if name == "" {
			t.Fatal("FRESH_STUDIO_TEST_MODELS contains an empty model name")
		}
		for _, tc := range cases {
			t.Run(name+"/"+tc.task.ID, func(t *testing.T) {
				client, err := modelrouter.NewClient(host, name)
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
				defer cancel()
				evaluation, err := New(client, prompts).Evaluate(ctx, tc.task, tc.concept)
				if err != nil {
					t.Fatalf("evaluate concept with %s: %v", name, err)
				}
				t.Logf("model=%s average=%.2f decision=%s", evaluation.Model, evaluation.Average, evaluation.Decision)
			})
		}
	}
}
