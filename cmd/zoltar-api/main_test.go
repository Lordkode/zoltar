package main

import (
	"bytes"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Lordkode/zoltar/internal/cockpit"
	"github.com/Lordkode/zoltar/internal/config"
	"github.com/Lordkode/zoltar/internal/httpapi"
	"github.com/Lordkode/zoltar/internal/noyau"
	"github.com/Lordkode/zoltar/internal/platform/crypto"
	"github.com/Lordkode/zoltar/internal/platform/httpx"
)

// Couvre la matrice I/O de la story 1.1 (AD-13) : l'aiguillage seul, sans
// lancer le serveur ni lire l'environnement.
func TestParseCommand(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    string
		wantErr bool
	}{
		{"défaut sans argument", nil, cmdServe, false},
		{"serve explicite", []string{"serve"}, cmdServe, false},
		{"healthcheck", []string{"healthcheck"}, cmdHealthcheck, false},
		{"aide help", []string{"help"}, cmdHelp, false},
		{"aide -h", []string{"-h"}, cmdHelp, false},
		{"aide --help", []string{"--help"}, cmdHelp, false},
		{"inconnue foo", []string{"foo"}, "", true},
		{"migrate", []string{"migrate"}, cmdMigrate, false},
		{"migrate avec argument en trop", []string{"migrate", "up"}, "", true},
		{"sync pas encore livrée", []string{"sync"}, "", true},
		{"rebuild-projections pas encore livrée", []string{"rebuild-projections"}, "", true},
		{"chaîne vide", []string{""}, "", true},
		{"casse différente", []string{"Serve"}, "", true},
		{"serve avec argument en trop", []string{"serve", "x"}, "", true},
		{"healthcheck avec argument en trop", []string{"healthcheck", "x"}, "", true},
		{"help avec argument en trop", []string{"help", "x"}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseCommand(tt.args)
			if tt.wantErr {
				if !errors.Is(err, errUsage) {
					t.Fatalf("parseCommand(%q) : erreur %v, errUsage attendue", tt.args, err)
				}
				if got != "" {
					t.Errorf("parseCommand(%q) = %q avec une erreur, chaîne vide attendue", tt.args, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseCommand(%q) : erreur inattendue %v", tt.args, err)
			}
			if got != tt.want {
				t.Errorf("parseCommand(%q) = %q, %q attendu", tt.args, got, tt.want)
			}
		})
	}
}

// Couvre la matrice I/O (stories 1.1 et 1.2) par realMain : code de sortie, flux qui reçoit
// l'usage, et appel des seules fonctions de la sous-commande demandée. Un
// rejet n'appelle ni serve, ni health, ni migrate, donc ne lit aucune configuration.
func TestRealMain(t *testing.T) {
	const (
		serveCode   = 11
		healthCode  = 13
		migrateCode = 17
	)
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantServe  bool
		wantHealth bool
		wantMig    bool
		wantStdout bool   // usage attendu sur stdout
		wantStderr string // fragment attendu sur stderr ; vide : stderr vide
	}{
		{"défaut sans argument", nil, serveCode, true, false, false, false, ""},
		{"serve explicite", []string{"serve"}, serveCode, true, false, false, false, ""},
		{"healthcheck", []string{"healthcheck"}, healthCode, false, true, false, false, ""},
		{"migrate", []string{"migrate"}, migrateCode, false, false, true, false, ""},
		{"aide help", []string{"help"}, 0, false, false, false, true, ""},
		{"aide -h", []string{"-h"}, 0, false, false, false, true, ""},
		{"aide --help", []string{"--help"}, 0, false, false, false, true, ""},
		{"inconnue foo", []string{"foo"}, 2, false, false, false, false, `"foo"`},
		{"sync", []string{"sync"}, 2, false, false, false, false, `"sync"`},
		{"rebuild-projections", []string{"rebuild-projections"}, 2, false, false, false, false, `"rebuild-projections"`},
		{"serve x", []string{"serve", "x"}, 2, false, false, false, false, `"x"`},
		{"healthcheck x", []string{"healthcheck", "x"}, 2, false, false, false, false, `"x"`},
		{"migrate up", []string{"migrate", "up"}, 2, false, false, false, false, `"up"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			serveCalled, healthCalled, migCalled := false, false, false
			serve := func() int {
				if !tt.wantServe {
					t.Errorf("serve appelée pour %q", tt.args)
				}
				serveCalled = true
				return serveCode
			}
			health := func() int {
				if !tt.wantHealth {
					t.Errorf("health appelée pour %q", tt.args)
				}
				healthCalled = true
				return healthCode
			}
			migrate := func() int {
				if !tt.wantMig {
					t.Errorf("migrate appelée pour %q", tt.args)
				}
				migCalled = true
				return migrateCode
			}

			code := realMain(tt.args, &stdout, &stderr, serve, health, migrate)

			if code != tt.wantCode {
				t.Errorf("code %d, %d attendu", code, tt.wantCode)
			}
			if serveCalled != tt.wantServe || healthCalled != tt.wantHealth || migCalled != tt.wantMig {
				t.Errorf("serve appelée : %v, health : %v, migrate : %v ; attendu %v, %v, %v",
					serveCalled, healthCalled, migCalled, tt.wantServe, tt.wantHealth, tt.wantMig)
			}
			if tt.wantStdout {
				if stdout.String() != usage {
					t.Errorf("stdout = %q, usage attendu", stdout.String())
				}
			} else if stdout.Len() != 0 {
				t.Errorf("stdout non vide : %q", stdout.String())
			}
			if tt.wantStderr == "" {
				if stderr.Len() != 0 {
					t.Errorf("stderr non vide : %q", stderr.String())
				}
				return
			}
			for _, frag := range []string{tt.wantStderr, "usage : zoltar-api"} {
				if !strings.Contains(stderr.String(), frag) {
					t.Errorf("stderr = %q, %q attendu", stderr.String(), frag)
				}
			}
		})
	}
}

// Chaque brique déclarée au noyau est montée par httpapi, et inversement,
// dans le même ordre.
func TestBricksDeclaredAndMounted(t *testing.T) {
	declared := declaredBricks()
	mounted := mountedBricks(nil, slog.New(slog.DiscardHandler))
	if len(declared) == 0 || len(declared) != len(mounted) {
		t.Fatalf("%d briques déclarées, %d montées", len(declared), len(mounted))
	}
	for i := range declared {
		if declared[i].Name != mounted[i].Name || mounted[i].Routes == nil {
			t.Errorf("brique %d : déclarée %q, montée %q", i, declared[i].Name, mounted[i].Name)
		}
	}
	if declared[0].Name != cockpit.Name || !slices.Equal(declared[0].Flags, cockpit.Flags()) {
		t.Fatalf("cockpit mal déclaré : %+v", declared[0])
	}
	// Le registre est valide : serve ne refusera pas de démarrer.
	if _, err := noyau.NewSwitches(nil, declared, coreFlags(), time.Now, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("registre refusé : %v", err)
	}
}

// Une connexion en cours (contrôle du schéma puis retour de connexion) finit
// avant l'arrêt du serveur et avant son WriteTimeout ; l'arrêt finit avant le
// SIGKILL de docker stop (rétrospective de l'epic 1, F1).
func TestTimeBudgets(t *testing.T) {
	login := httpapi.SchemaCheckTimeout + noyau.LoginBudget
	if login >= shutdownBudget {
		t.Errorf("connexion %v ≥ budget d'arrêt %v", login, shutdownBudget)
	}
	if login >= writeTimeout {
		t.Errorf("connexion %v ≥ WriteTimeout %v", login, writeTimeout)
	}
	// Retour de connexion d'une source : schéma et session (chaîne /api, sous
	// un même délai), puis son propre budget.
	source := httpx.DBTimeout + noyau.SourceCallbackBudget
	if source >= shutdownBudget || source >= writeTimeout {
		t.Errorf("connexion d'une source %v ≥ budget d'arrêt %v ou WriteTimeout %v", source, shutdownBudget, writeTimeout)
	}
	if shutdownBudget >= dockerStopGrace {
		t.Errorf("budget d'arrêt %v ≥ délai de docker stop %v", shutdownBudget, dockerStopGrace)
	}
}

// Chaque route du noyau sous /api porte un nom réservé : une brique homonyme
// est refusée par NewSwitches au lieu de partager le préfixe du noyau (elle
// prendrait les méthodes et sous-chemins qu'il ne sert pas) (rétrospective de
// l'epic 1, F3). Une réservation sans route (sync, noyau) reste permise.
func TestCoreRoutesReserved(t *testing.T) {
	reserved := noyau.ReservedBrickNames()
	prefixes := httpapi.CoreAPIPrefixes()
	if len(prefixes) == 0 {
		t.Fatal("aucune route du noyau sous /api")
	}
	for _, p := range prefixes {
		// Un préfixe hors de la forme d'un nom (chemin hors /api/, segment vide
		// ou joker {x}) échapperait à la comparaison.
		if !validBrickName.MatchString(p) {
			t.Errorf("route du noyau au premier segment %q : nom attendu (%s)", p, validBrickName)
		}
		if !slices.Contains(reserved, p) {
			t.Errorf("route du noyau /api/%s sans nom réservé (noyau.ReservedBrickNames) : %v", p, reserved)
		}
	}
	for _, b := range mountedBricks(nil, slog.New(slog.DiscardHandler)) {
		if slices.Contains(prefixes, b.Name) {
			t.Errorf("brique %q montée sous une route du noyau", b.Name)
		}
	}
}

// config ne peut importer platform : la taille de la clé des jetons y est
// redéfinie, et doit rester celle du chiffreur.
func TestTokenKeySize(t *testing.T) {
	if config.TokenKeySize != crypto.KeySize {
		t.Fatalf("config.TokenKeySize = %d, crypto.KeySize = %d", config.TokenKeySize, crypto.KeySize)
	}
}

// validBrickName reprend la forme d'un nom de brique (migration 0004).
var validBrickName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
