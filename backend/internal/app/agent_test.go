package app

import (
	"context"
	"strings"
	"testing"
	"time"
)

type scripted struct{ replies []Message }

func (s *scripted) Chat(context.Context, []Message, []ToolSpec) (Message, error) {
	m := s.replies[0]
	s.replies = s.replies[1:]
	return m, nil
}

func TestAgentAnswersFromToolData(t *testing.T) {
	m := newMemory()
	since := t0.Add(-30 * time.Minute)
	m.state.VehicleID, m.state.LastSeen, m.state.StoppedSince, m.state.Critical = "v1", t0, &since, true

	llm := &scripted{replies: []Message{
		// Strings instead of int and bool, as llama3.1 actually sends them.
		{ToolCalls: []ToolCall{{Name: "vehiculos_detenidos", Args: map[string]any{"minutos_minimos": "20", "solo_zonas_criticas": "true"}}}},
	}}
	got, err := Agent{LLM: llm, Fleet: m, Now: func() time.Time { return t0 }}.Ask(context.Background(), "¿Detenidos?")
	if err != nil {
		t.Fatal(err)
	}
	if want := "v1: detenido hace 30 min"; !strings.Contains(got.Text, want) {
		t.Fatalf("answer: %q", got.Text)
	}
	found := got.Evidence[0].Result.([]vehicleView)
	if len(found) != 1 || found[0].StoppedMinutes != 30 {
		t.Fatalf("evidence: %+v", found)
	}
}

func TestUnbackedModelTextIsDiscarded(t *testing.T) {
	llm := &scripted{replies: []Message{{Content: "El vehículo XYZ perdió la señal"}}}
	got, err := Agent{LLM: llm, Fleet: newMemory(), Now: func() time.Time { return t0 }}.Ask(context.Background(), "hola")
	if err != nil || got.Text != helpText {
		t.Fatalf("answer=%q err=%v", got.Text, err)
	}
}
