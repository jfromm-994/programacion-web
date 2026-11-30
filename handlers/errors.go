package handlers

import (
	"errors"
	"log"
	"net/http"

	"programacion-web/logic"
)

// httpError traduce un error de la capa lógica a (código HTTP, mensaje para el usuario).
// Clase 07: el handler decide si responde 400, 404, 409 o 500 usando errors.Is.
// Los errores de infraestructura se registran en el log y NO se muestran al usuario.
func httpError(err error) (int, string) {
	switch {
	case errors.Is(err, logic.ErrNotFound):
		return http.StatusNotFound, err.Error()
	case errors.Is(err, logic.ErrTituloDuplicado), errors.Is(err, logic.ErrPlataformaDuplicada):
		return http.StatusConflict, err.Error()
	case logic.IsValidationError(err):
		return http.StatusBadRequest, err.Error()
	default:
		log.Printf("error interno: %v", err)
		return http.StatusInternalServerError, "Ocurrió un error interno. Intenta nuevamente."
	}
}
