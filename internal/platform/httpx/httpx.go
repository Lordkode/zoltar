// Package httpx est l'unique traducteur des erreurs typées en réponse HTTP
// (AD-21) : toute erreur sort au format {"error":{"code","message"}}, avec un
// code stable et un message en français.
//
// Paquet technique de platform : il ne connaît aucun module ni aucun code
// métier ; les modules construisent leurs erreurs avec les constructeurs
// ci-dessous et les laissent remonter jusqu'à WriteError.
package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"
)

// Kind est le genre d'une erreur typée ; il fixe le statut HTTP.
type Kind uint8

// Genres reconnus. La valeur zéro n'en est pas un : une Error construite sans
// constructeur sort en 500 internal.
const (
	_ Kind = iota
	KindNotFound
	KindUnauthenticated
	KindForbidden
	KindConflict
	KindUnavailable
	KindBadRequest
	KindBadGateway
)

var statusOf = map[Kind]int{
	KindNotFound:        http.StatusNotFound,
	KindUnauthenticated: http.StatusUnauthorized,
	KindForbidden:       http.StatusForbidden,
	KindConflict:        http.StatusConflict,
	KindUnavailable:     http.StatusServiceUnavailable,
	KindBadRequest:      http.StatusBadRequest,
	KindBadGateway:      http.StatusBadGateway,
}

// Error est une erreur typée : son code et son message sont renvoyés tels
// quels au client. Le message ne doit donc porter aucun détail interne.
type Error struct {
	Kind    Kind
	Code    string // stable, en snake_case : le front s'appuie dessus
	Message string // en français, destiné à l'utilisateur
}

func (e *Error) Error() string { return e.Code + " : " + e.Message }

// NotFound construit une erreur 404.
func NotFound(code, message string) *Error { return &Error{KindNotFound, code, message} }

// Unauthenticated construit une erreur 401.
func Unauthenticated(code, message string) *Error {
	return &Error{KindUnauthenticated, code, message}
}

// Forbidden construit une erreur 403.
func Forbidden(code, message string) *Error { return &Error{KindForbidden, code, message} }

// Conflict construit une erreur 409.
func Conflict(code, message string) *Error { return &Error{KindConflict, code, message} }

// Unavailable construit une erreur 503.
func Unavailable(code, message string) *Error { return &Error{KindUnavailable, code, message} }

// BadRequest construit une erreur 400.
func BadRequest(code, message string) *Error { return &Error{KindBadRequest, code, message} }

// BadGateway construit une erreur 502 : un service amont (fournisseur OIDC…)
// a échoué.
func BadGateway(code, message string) *Error { return &Error{KindBadGateway, code, message} }

// Erreurs transverses : un seul code, un seul message, quelle que soit la
// route qui les renvoie. Partagées, elles se comparent avec errors.Is ; ne
// jamais modifier leurs champs.
var (
	ErrDatabaseUnavailable = Unavailable("database_unavailable", "base de données indisponible")
	ErrNotFound            = NotFound("not_found", "ressource introuvable")
	ErrUnauthenticated     = Unauthenticated("unauthenticated", "session requise : se connecter")
)

// DBTimeout borne les requêtes en base d'un appel HTTP (contrôle de schéma,
// session, interrupteur, flag, administration).
const DBTimeout = 2 * time.Second

// Réponse d'une erreur non typée : rien de l'erreur d'origine n'en sort.
const (
	internalCode    = "internal"
	internalMessage = "erreur interne"
)

// WriteError écrit la réponse d'err. Une *Error, même enveloppée (%w), donne
// son statut, son code et son message ; toute autre erreur donne 500 internal
// avec un message générique, et son détail ne va que dans le journal.
func WriteError(w http.ResponseWriter, log *slog.Logger, err error) {
	var e *Error
	if errors.As(err, &e) && e != nil {
		if status, ok := statusOf[e.Kind]; ok {
			writeErrorBody(w, status, e.Code, e.Message)
			return
		}
	}
	log.Error("erreur interne", "err", err)
	writeErrorBody(w, http.StatusInternalServerError, internalCode, internalMessage)
}

func writeErrorBody(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, map[string]map[string]string{"error": {"code": code, "message": message}})
}

// WriteJSON écrit body en JSON avec le statut donné. Les réponses ne sont
// jamais mises en cache (données authentifiées, derrière le reverse proxy) ni
// réinterprétées par le navigateur.
func WriteJSON(w http.ResponseWriter, status int, body any) {
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
