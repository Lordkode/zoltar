// Package archtest vérifie le sens des imports d'AD-1 en lisant les fichiers
// Go (tests compris) avec go/parser, sans compiler. Sens autorisé : brique →
// noyau → platform → config, buildinfo ; httpapi assemble le mux ; cmd est la
// racine de composition. Règles :
//
//  1. noyau (internal/ compris) n'importe aucune brique ;
//  2. une brique n'importe aucune autre brique ;
//  3. platform n'importe aucun module ;
//  4. un paquet n'importe pas le internal/ d'un autre module ;
//  5. seul cmd importe httpapi ;
//  6. config et buildinfo n'importent aucun paquet de internal/.
//
// Les modules sont les dossiers de internal/ hors infra (config, buildinfo,
// httpapi, platform, archtest) ; les briques sont les modules hors noyau.
package archtest

import (
	"bufio"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// notModules liste les dossiers de internal/ qui ne sont pas des modules.
var notModules = map[string]bool{
	"config": true, "buildinfo": true, "httpapi": true, "platform": true, "archtest": true,
}

const core = "noyau"

// Violation est un import interdit, avec le fichier qui le porte.
type Violation struct {
	File   string // relatif à la racine analysée
	Import string
	Rule   string
}

func (v Violation) String() string {
	return fmt.Sprintf("%s : import %q interdit : %s", v.File, v.Import, v.Rule)
}

// Report résume une analyse. Files et Imports servent à prouver qu'un test
// n'est pas passé à vide.
type Report struct {
	Files      []string // fichiers lus, relatifs à la racine
	Imports    int      // imports internes au module examinés
	Violations []Violation
}

// Check analyse tous les fichiers .go sous root, dont modulePath est le
// chemin de module Go. Comme l'outil go, il ignore testdata, et les dossiers
// commençant par « . » ou « _ ».
func Check(root, modulePath string) (Report, error) {
	var rep Report
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && (name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rep.Files = append(rep.Files, rel)
		from := locate(pathDir(rel))
		for _, spec := range f.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if !strings.HasPrefix(imp, modulePath+"/") {
				continue // bibliothèque standard ou dépendance externe
			}
			rep.Imports++
			if rule := forbidden(from, locate(strings.TrimPrefix(imp, modulePath+"/"))); rule != "" {
				rep.Violations = append(rep.Violations, Violation{File: rel, Import: imp, Rule: rule})
			}
		}
		return nil
	})
	return rep, err
}

func pathDir(rel string) string {
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		return rel[:i]
	}
	return ""
}

// place situe un paquet (chemin relatif à la racine du module).
type place struct {
	cmd      bool   // sous cmd/
	internal bool   // sous internal/
	top      string // dossier sous internal/ (noyau, platform, httpapi…)
	module   string // module (noyau, cockpit…) ; vide hors module
	private  bool   // sous internal/<module>/internal
}

func locate(pkg string) place {
	parts := strings.Split(pkg, "/")
	if parts[0] == "cmd" {
		return place{cmd: true}
	}
	if len(parts) < 2 || parts[0] != "internal" {
		return place{}
	}
	p := place{internal: true, top: parts[1]}
	if !notModules[parts[1]] {
		p.module = parts[1]
		p.private = len(parts) >= 3 && parts[2] == "internal"
	}
	return p
}

// forbidden renvoie la règle violée par un import de to depuis from, ou "".
func forbidden(from, to place) string {
	isBase := from.top == "config" || from.top == "buildinfo"
	switch {
	case isBase && to.internal:
		return fmt.Sprintf("config et buildinfo n'importent aucun paquet de internal/ (ici %s)", to.top)
	case to.top == "httpapi" && !from.cmd && from.top != "httpapi":
		return "seul cmd importe httpapi"
	case to.module == "":
		return ""
	case from.top == "platform":
		return fmt.Sprintf("platform n'importe aucun module (ici %s)", to.module)
	case from.module == core && to.module != core:
		return fmt.Sprintf("noyau n'importe aucune brique (ici %s)", to.module)
	case from.module != "" && to.module != core && from.module != to.module:
		return fmt.Sprintf("une brique n'importe aucune autre brique (%s importe %s)", from.module, to.module)
	case to.private && from.module != to.module:
		return fmt.Sprintf("internal/ du module %s réservé à ce module", to.module)
	}
	return ""
}

// ModulePath lit le chemin de module dans le go.mod de root.
func ModulePath(root string) (string, error) {
	f, err := os.Open(filepath.Join(root, "go.mod")) //nolint:gosec // chemin choisi par le test
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "//") // commentaire de fin de ligne
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			if m := strings.Trim(strings.TrimSpace(rest), `"`); m != "" {
				return m, nil
			}
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", errors.New("go.mod sans directive module")
}
