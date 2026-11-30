package handlers

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"programacion-web/logic"
	"programacion-web/views"
)

type CopiasController struct {
	service *logic.Service
}

func NewCopiasController(s *logic.Service) *CopiasController {
	return &CopiasController{service: s}
}

// CreateHandler: POST /copias
func (c *CopiasController) CreateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	isHTMX := r.Header.Get("HX-Request") == "true"

	if err := r.ParseForm(); err != nil {
		c.solicitudInvalida(w, r, isHTMX)
		return
	}

	juegoIDStr := r.FormValue("juego_id")
	plataforma := strings.TrimSpace(r.FormValue("plataforma"))
	horasStr := strings.TrimSpace(r.FormValue("horas_jugadas"))
	logrosStr := strings.TrimSpace(r.FormValue("logros_obtenidos"))

	parsedJuegoID, err := strconv.ParseInt(juegoIDStr, 10, 32)
	if err != nil || parsedJuegoID <= 0 {
		c.solicitudInvalida(w, r, isHTMX)
		return
	}
	juegoID := int32(parsedJuegoID)

	var logros int32
	if logrosStr != "" {
		val, err := strconv.ParseInt(logrosStr, 10, 32)
		if err == nil {
			logros = int32(val)
		}
	}

	if horasStr == "" {
		horasStr = "0.0"
	}

	_, err = c.service.CreateCopia(r.Context(), logic.CopiaInput{
		JuegoID:         juegoID,
		Plataforma:      plataforma,
		HorasJugadas:    horasStr,
		LogrosObtenidos: logros,
	})
	if err != nil {
		status, msg := httpError(err)
		if isHTMX {
			// Mismos fragmentos que en el éxito: la tabla de copias NO desaparece.
			c.renderFragmentos(w, r, juegoID, status, msg)
			return
		}
		redirectURL := fmt.Sprintf("/juegos/detalle?id=%d&error=%s", juegoID, url.QueryEscape(msg))
		http.Redirect(w, r, redirectURL, http.StatusSeeOther)
		return
	}

	// Éxito: tabla de copias actualizada + formulario limpio (doble swap OOB)
	if isHTMX {
		c.renderFragmentos(w, r, juegoID, http.StatusOK, "")
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/juegos/detalle?id=%d", juegoID), http.StatusSeeOther)
}

// DeleteHandler: Soporta tanto DELETE /copias/{id} (HTMX) como POST /copias/delete (fallback)
func (c *CopiasController) DeleteHandler(w http.ResponseWriter, r *http.Request) {
	isHTMX := r.Header.Get("HX-Request") == "true"

	var idStr string
	var juegoIDStr string

	if r.Method == http.MethodDelete {
		idStr = r.PathValue("id")
	} else if r.Method == http.MethodPost {
		_ = r.ParseForm()
		idStr = r.FormValue("id")
		juegoIDStr = r.FormValue("juego_id")
	} else {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	parsedID, err := strconv.ParseInt(idStr, 10, 32)
	if err == nil && parsedID > 0 {
		// DELETE de algo inexistente no es un error (idempotencia); solo fallan los errores de infraestructura.
		if err := c.service.DeleteCopia(r.Context(), int32(parsedID)); err != nil {
			log.Printf("error al borrar copia %d: %v", parsedID, err)
			if isHTMX {
				w.Header().Set("HX-Reswap", "none") // la fila NO debe desaparecer
				http.Error(w, "No se pudo borrar la copia", http.StatusInternalServerError)
				return
			}
			msg := url.QueryEscape("No se pudo borrar la copia")
			if juegoIDStr != "" {
				http.Redirect(w, r, fmt.Sprintf("/juegos/detalle?id=%s&error=%s", url.QueryEscape(juegoIDStr), msg), http.StatusSeeOther)
				return
			}
			http.Redirect(w, r, "/?error="+msg, http.StatusSeeOther)
			return
		}
	}

	// Si es HTMX, 200 OK vacío elimina la fila directamente
	if isHTMX {
		w.WriteHeader(http.StatusOK)
		return
	}

	if juegoIDStr != "" {
		http.Redirect(w, r, fmt.Sprintf("/juegos/detalle?id=%s", url.QueryEscape(juegoIDStr)), http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// solicitudInvalida responde a un formulario manipulado o ilegible (sin juego_id válido).
func (c *CopiasController) solicitudInvalida(w http.ResponseWriter, r *http.Request, isHTMX bool) {
	if isHTMX {
		w.Header().Set("HX-Reswap", "none")
		http.Error(w, "Solicitud inválida", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// renderFragmentos escribe SIEMPRE los dos fragmentos: la tabla de copias (objetivo principal)
// y el formulario como OOB (limpio si no hay error; con el mensaje si lo hay).
func (c *CopiasController) renderFragmentos(w http.ResponseWriter, r *http.Request, juegoID int32, status int, errorMsg string) {
	juego, err := c.service.GetJuegoByID(r.Context(), juegoID)
	if err != nil {
		st, msg := httpError(err)
		w.Header().Set("HX-Reswap", "none")
		http.Error(w, msg, st)
		return
	}

	copias, err := c.service.ListCopiasByJuego(r.Context(), juegoID)
	if err != nil {
		log.Printf("error al listar copias del juego %d: %v", juegoID, err)
		w.Header().Set("HX-Reswap", "none")
		http.Error(w, "Error al recuperar copias", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := views.CopiasTable(juego, copias).Render(r.Context(), w); err != nil {
		log.Printf("error al renderizar la tabla de copias: %v", err)
		return
	}
	if err := views.CopiaFormOOB(juegoID, errorMsg).Render(r.Context(), w); err != nil {
		log.Printf("error al renderizar el formulario de copias: %v", err)
	}
}
