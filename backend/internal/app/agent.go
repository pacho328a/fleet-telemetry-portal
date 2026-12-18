package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/domain"
)

// Message is a provider-neutral chat message.
type Message struct {
	Role      string     `json:"role"`
	Content   string     `json:"content"`
	ToolCalls []ToolCall `json:"toolCalls,omitempty"`
	ToolName  string     `json:"toolName,omitempty"`
}

// ToolCall is the model asking to run a tool.
type ToolCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

// ToolSpec describes a tool with a JSON schema.
type ToolSpec struct {
	Name        string
	Description string
	Parameters  map[string]any
}

// LLM is any chat model able to call tools.
type LLM interface {
	Chat(ctx context.Context, messages []Message, tools []ToolSpec) (Message, error)
}

// FleetReader is the read-only view the agent is allowed to see.
type FleetReader interface {
	States(ctx context.Context) ([]domain.VehicleState, error)
	Zones(ctx context.Context) ([]domain.Zone, error)
}

// Evidence is the data an answer was built from, shown next to it.
type Evidence struct {
	Tool   string         `json:"tool"`
	Args   map[string]any `json:"args"`
	Result any            `json:"result"`
}

// Answer is the agent's reply.
type Answer struct {
	Text     string     `json:"answer"`
	Evidence []Evidence `json:"evidence"`
}

// Agent answers questions about the fleet through typed, read-only tools.
type Agent struct {
	LLM   LLM
	Fleet FleetReader
	Now   func() time.Time
}

const (
	maxCalls     = 3
	maxQuestion  = 500
	systemPrompt = `Eres el enrutador de consultas de una flota de vehículos.
Elige la herramienta que responde la pregunta y sus parámetros. No redactes respuestas.
Si la pregunta no trata sobre la flota, no llames ninguna herramienta.`
	helpText = "Puedo responder sobre la flota: vehículos detenidos (por minutos y zona crítica), " +
		"el estado de un vehículo, el resumen de la flota y las zonas configuradas."
)

// errBadCall marks a tool request the model got wrong.
var errBadCall = errors.New("invalid tool call")

// ErrBadQuestion is returned for empty or oversized questions.
var ErrBadQuestion = errors.New("question must have between 1 and 500 characters")

type vehicleView struct {
	Vehicle        string  `json:"vehiculo"`
	Zone           string  `json:"zona,omitempty"`
	CriticalZone   bool    `json:"zonaCritica"`
	StoppedMinutes int     `json:"minutosDetenido"`
	SpeedKmh       float64 `json:"velocidadKmh"`
	Lat            float64 `json:"lat"`
	Lon            float64 `json:"lon"`
	LastSeen       string  `json:"ultimoReporte"`
	SignalLost     bool    `json:"senalPerdida"`
}

func (a Agent) view(s domain.VehicleState) vehicleView {
	now := a.Now()
	return vehicleView{
		Vehicle: s.VehicleID, Zone: s.ZoneName, CriticalZone: s.Critical,
		StoppedMinutes: int(s.StoppedFor(now).Minutes()), SpeedKmh: s.SpeedKmh,
		Lat: s.Lat, Lon: s.Lon, LastSeen: s.LastSeen.Format(time.RFC3339),
		SignalLost: now.Sub(s.LastSeen) > domain.MaxSilence,
	}
}

var tools = []ToolSpec{
	{
		Name:        "vehiculos_detenidos",
		Description: "Vehículos detenidos al menos cierto número de minutos, opcionalmente solo en zonas críticas.",
		Parameters: object(map[string]any{
			"minutos_minimos":     map[string]any{"type": "integer", "description": "Minutos mínimos detenido"},
			"solo_zonas_criticas": map[string]any{"type": "boolean"},
		}, "minutos_minimos"),
	},
	{
		Name:        "estado_vehiculo",
		Description: "Estado actual de un vehículo por su identificador.",
		Parameters:  object(map[string]any{"vehiculo": map[string]any{"type": "string"}}, "vehiculo"),
	},
	{
		Name:        "resumen_flota",
		Description: "Totales de la flota: vehículos, en movimiento, detenidos, sin señal y en zonas críticas.",
		Parameters:  object(map[string]any{}),
	},
	{
		Name:        "listar_zonas",
		Description: "Zonas geográficas configuradas y cuáles son críticas.",
		Parameters:  object(map[string]any{}),
	},
}

func object(props map[string]any, required ...string) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{"type": "object", "properties": props, "required": required}
}

// Small local models often send numbers and booleans as strings.
func intArg(v any) (int, error) {
	n, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(v)), 64)
	if err != nil || n < 0 || n > 100_000 {
		return 0, fmt.Errorf("%w: minutos_minimos %v", errBadCall, v)
	}
	return int(n), nil
}

func boolArg(v any) bool {
	b, _ := strconv.ParseBool(strings.ToLower(fmt.Sprint(v)))
	return b
}

func (a Agent) run(ctx context.Context, call ToolCall) (any, error) {
	if call.Name == "listar_zonas" {
		return a.Fleet.Zones(ctx)
	}
	states, err := a.Fleet.States(ctx)
	if err != nil {
		return nil, err
	}
	switch call.Name {
	case "vehiculos_detenidos":
		minutes, err := intArg(call.Args["minutos_minimos"])
		if err != nil {
			return nil, err
		}
		onlyCritical := boolArg(call.Args["solo_zonas_criticas"])
		out := []vehicleView{}
		for _, s := range states {
			if s.StoppedSince != nil && s.StoppedFor(a.Now()) >= time.Duration(minutes)*time.Minute && (!onlyCritical || s.Critical) {
				out = append(out, a.view(s))
			}
		}
		slices.SortFunc(out, func(x, y vehicleView) int { return y.StoppedMinutes - x.StoppedMinutes })
		return out, nil
	case "estado_vehiculo":
		id := fmt.Sprint(call.Args["vehiculo"])
		for _, s := range states {
			if strings.EqualFold(s.VehicleID, id) {
				return a.view(s), nil
			}
		}
		return notFound{id}, nil
	case "resumen_flota":
		sum := map[string]int{"total": len(states), "enMovimiento": 0, "detenidos": 0, "sinSenal": 0, "enZonaCritica": 0}
		for _, s := range states {
			v := a.view(s)
			switch {
			case v.SignalLost:
				sum["sinSenal"]++
			case s.StoppedSince != nil:
				sum["detenidos"]++
			default:
				sum["enMovimiento"]++
			}
			if s.Critical {
				sum["enZonaCritica"]++
			}
		}
		return sum, nil
	}
	return nil, fmt.Errorf("%w: unknown tool %s", errBadCall, call.Name)
}

// Ask lets the model choose the tools and their filters, and nothing else: the
// text is rendered from the data, so the model cannot misquote or invent it.
func (a Agent) Ask(ctx context.Context, question string) (Answer, error) {
	question = strings.TrimSpace(question)
	if question == "" || len([]rune(question)) > maxQuestion {
		return Answer{}, ErrBadQuestion
	}
	reply, err := a.LLM.Chat(ctx, []Message{{Role: "system", Content: systemPrompt}, {Role: "user", Content: question}}, tools)
	if err != nil {
		return Answer{}, err
	}
	answer := Answer{Evidence: []Evidence{}}
	var parts []string
	for _, call := range reply.ToolCalls[:min(len(reply.ToolCalls), maxCalls)] {
		result, err := a.run(ctx, call)
		if errors.Is(err, errBadCall) {
			continue
		}
		if err != nil {
			return Answer{}, err
		}
		answer.Evidence = append(answer.Evidence, Evidence{Tool: call.Name, Args: call.Args, Result: result})
		parts = append(parts, render(call, result))
	}
	if len(parts) == 0 {
		// Free text from the model is discarded: it is not backed by data.
		answer.Text = helpText
		return answer, nil
	}
	answer.Text = strings.Join(parts, "\n\n")
	return answer, nil
}
