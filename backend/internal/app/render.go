package app

import (
	"fmt"
	"strings"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/domain"
)

// maxListed keeps answers readable; the evidence carries the full list.
const maxListed = 10

type notFound struct {
	Vehicle string `json:"noEncontrado"`
}

// render writes the answer for one tool result.
func render(call ToolCall, result any) string {
	switch r := result.(type) {
	case []vehicleView:
		minutes, _ := intArg(call.Args["minutos_minimos"])
		filter := fmt.Sprintf("detenidos %d minutos o más", minutes)
		if boolArg(call.Args["solo_zonas_criticas"]) {
			filter += " en zonas críticas"
		}
		if len(r) == 0 {
			return "No hay vehículos " + filter + "."
		}
		lines := []string{fmt.Sprintf("Vehículos %s: %d.", filter, len(r))}
		for _, v := range r[:min(len(r), maxListed)] {
			lines = append(lines, "• "+describe(v))
		}
		if extra := len(r) - maxListed; extra > 0 {
			lines = append(lines, fmt.Sprintf("…y %d más (ver datos consultados).", extra))
		}
		return strings.Join(lines, "\n")
	case vehicleView:
		return describe(r)
	case notFound:
		return fmt.Sprintf("No encontré el vehículo %q.", r.Vehicle)
	case map[string]int:
		return fmt.Sprintf("Flota: %d vehículos. En movimiento: %d. Detenidos: %d. Sin señal: %d. En zona crítica: %d.",
			r["total"], r["enMovimiento"], r["detenidos"], r["sinSenal"], r["enZonaCritica"])
	case []domain.Zone:
		lines := []string{"Zonas configuradas:"}
		for _, z := range r {
			kind := "normal"
			if z.Critical {
				kind = "crítica"
			}
			lines = append(lines, fmt.Sprintf("• %s (%s, radio %.0f m)", z.Name, kind, z.RadiusM))
		}
		return strings.Join(lines, "\n")
	}
	return ""
}

func describe(v vehicleView) string {
	status := fmt.Sprintf("en movimiento a %.0f km/h", v.SpeedKmh)
	if v.StoppedMinutes > 0 || v.SpeedKmh < domain.StoppedSpeedKmh {
		status = fmt.Sprintf("detenido hace %d min", v.StoppedMinutes)
	}
	if v.Zone != "" {
		status += " en " + v.Zone
		if v.CriticalZone {
			status += " (zona crítica)"
		}
	}
	if v.SignalLost {
		status += ". Sin señal: el dato está desactualizado"
	}
	return v.Vehicle + ": " + status
}
