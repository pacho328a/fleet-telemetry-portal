package httpx

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/domain"
)

const (
	maxRange       = 7 * 24 * time.Hour
	maxRoutePoints = 100_000
	maxDrawnPoints = 2_000
)

func (a API) history(w http.ResponseWriter, r *http.Request) {
	span, err := a.Queries.History(r.Context(), r.PathValue("id"))
	if err != nil {
		slog.Error("history", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	writeJSON(w, http.StatusOK, span)
}

func (a API) route(w http.ResponseWriter, r *http.Request) {
	from, errFrom := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
	to, errTo := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
	if errFrom != nil || errTo != nil || !to.After(from) || to.Sub(from) > maxRange {
		writeError(w, http.StatusBadRequest, "El rango debe tener inicio y fin válidos, de máximo 7 días.")
		return
	}
	points, err := a.Queries.RoutePoints(r.Context(), r.PathValue("id"), from, to, maxRoutePoints+1)
	if err != nil {
		slog.Error("route", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	truncated := len(points) > maxRoutePoints
	route := domain.BuildRoute(points[:min(len(points), maxRoutePoints)], maxDrawnPoints)
	route.Truncated = truncated
	writeJSON(w, http.StatusOK, route)
}
