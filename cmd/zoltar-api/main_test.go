package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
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
		{"migrate pas encore livrée", []string{"migrate"}, "", true},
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

// Couvre la matrice I/O par realMain : code de sortie, flux qui reçoit
// l'usage, et appel des seules fonctions de la sous-commande demandée. Un
// rejet n'appelle ni serve ni health, donc ne lit aucune configuration.
func TestRealMain(t *testing.T) {
	const (
		serveCode  = 11
		healthCode = 13
	)
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantServe  bool
		wantHealth bool
		wantStdout bool   // usage attendu sur stdout
		wantStderr string // fragment attendu sur stderr ; vide : stderr vide
	}{
		{"défaut sans argument", nil, serveCode, true, false, false, ""},
		{"serve explicite", []string{"serve"}, serveCode, true, false, false, ""},
		{"healthcheck", []string{"healthcheck"}, healthCode, false, true, false, ""},
		{"aide help", []string{"help"}, 0, false, false, true, ""},
		{"aide -h", []string{"-h"}, 0, false, false, true, ""},
		{"aide --help", []string{"--help"}, 0, false, false, true, ""},
		{"inconnue foo", []string{"foo"}, 2, false, false, false, `"foo"`},
		{"migrate", []string{"migrate"}, 2, false, false, false, `"migrate"`},
		{"sync", []string{"sync"}, 2, false, false, false, `"sync"`},
		{"rebuild-projections", []string{"rebuild-projections"}, 2, false, false, false, `"rebuild-projections"`},
		{"serve x", []string{"serve", "x"}, 2, false, false, false, `"x"`},
		{"healthcheck x", []string{"healthcheck", "x"}, 2, false, false, false, `"x"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			serveCalled, healthCalled := false, false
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

			code := realMain(tt.args, &stdout, &stderr, serve, health)

			if code != tt.wantCode {
				t.Errorf("code %d, %d attendu", code, tt.wantCode)
			}
			if serveCalled != tt.wantServe || healthCalled != tt.wantHealth {
				t.Errorf("serve appelée : %v, health appelée : %v ; attendu %v, %v",
					serveCalled, healthCalled, tt.wantServe, tt.wantHealth)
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
