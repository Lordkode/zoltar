// Package switches est le domaine des interrupteurs de brique et des flags de
// livraison (story 1.6, FR-25, FR-26, AD-17).
//
//   - Un interrupteur éteint toute une brique, sans redéploiement.
//   - Un flag cache une fonctionnalité inachevée, sans redéploiement.
//
// Seuls les briques et les flags déclarés au registre (par cmd) existent : un
// nom inconnu est une erreur, une ligne en base sans déclaration est ignorée,
// une déclaration sans ligne compte comme éteinte ou désactivée (jamais une
// ouverture par défaut).
//
// Les lectures passent par un cache de TTL au plus, par processus : un
// basculement fait par ce processus vide son cache, un basculement fait par
// un autre processus est vu en TTL au plus.
//
// Go pur (AD-3) : ni net/http, ni pgx, ni platform. L'horloge est injectée ;
// time.Now n'y est jamais appelé. Le stockage est un port (Store), implémenté
// par switchesdb.
package switches

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sync"
	"time"
)

// TTL est la durée de vie maximale d'une lecture en cache (AD-17) : tout
// basculement prend effet en TTL au plus, dans tous les processus.
const TTL = 5 * time.Second

// Kind désigne l'une des deux tables.
type Kind uint8

// Tables gérées.
const (
	KindModule Kind = iota + 1 // interrupteurs de brique (noyau.modules)
	KindFlag                   // flags de livraison (noyau.flags)
)

// Row est l'état stocké d'un interrupteur ou d'un flag.
type Row struct {
	Enabled   bool
	UpdatedAt time.Time
}

// Store est le port de stockage.
type Store interface {
	// Read renvoie toutes les lignes de la table kind, par nom.
	Read(ctx context.Context, kind Kind) (map[string]Row, error)
	// Set pose enabled sur la ligne name de la table kind, avec updated_at à
	// at, et la crée si elle est absente. Si l'état ne change pas, rien
	// n'est écrit. Renvoie la ligne telle qu'elle est stockée.
	Set(ctx context.Context, kind Kind, name string, enabled bool, at time.Time) (Row, error)
}

// Erreurs du domaine, traduites en codes HTTP par l'adaptateur admin.
var (
	ErrModuleNotFound = errors.New("brique inconnue")
	ErrFlagNotFound   = errors.New("flag inconnu")
)

// Flag est un flag déclaré, avec la brique (ou le noyau) qui le possède.
type Flag struct {
	Name  string
	Owner string
}

// Status est l'état d'une brique ou d'un flag déclaré. UpdatedAt est nil si
// la base n'a pas de ligne pour lui.
type Status struct {
	Name      string
	Owner     string // flags seulement
	Enabled   bool
	UpdatedAt *time.Time
}

// validName est la forme d'un nom de brique ou de flag (contrainte CHECK de
// la migration 0004).
var validName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// reserved sont les noms qu'aucune brique ne peut prendre : la brique est
// montée sous /api/<nom>/, et ces préfixes appartiennent au noyau. admin,
// flags, me et logout portent des routes montées (vérifié par test dans
// cmd/zoltar-api) ; sync et noyau n'en portent pas encore et sont gardés
// pour des routes du noyau à venir.
var reserved = map[string]bool{
	"admin": true, "flags": true, "me": true, "logout": true, "sync": true, "noyau": true,
}

// Reserved renvoie les noms réservés, triés.
func Reserved() []string {
	return slices.Sorted(maps.Keys(reserved))
}

// Service applique les règles du domaine sur le stockage, avec le cache.
type Service struct {
	store   Store
	now     func() time.Time
	modules []string // déclarés, dans l'ordre de déclaration
	flags   []Flag   // déclarés, dans l'ordre de déclaration

	mu    sync.Mutex
	cache map[Kind]snapshot
}

// snapshot est une lecture d'une table, datée par l'horloge injectée.
type snapshot struct {
	rows map[string]Row
	at   time.Time
}

// New construit le service à partir du registre : les briques interruptibles
// et les flags déclarés. Un nom invalide ou en double est refusé, de même
// qu'un flag sans propriétaire ou une brique au nom réservé (admin, flags,
// me, logout, sync, noyau). now est l'horloge injectée.
func New(store Store, modules []string, flags []Flag, now func() time.Time) (*Service, error) {
	seen := map[string]bool{}
	for _, m := range modules {
		if !validName.MatchString(m) {
			return nil, fmt.Errorf("brique %q : nom invalide (attendu %s)", m, validName)
		}
		if reserved[m] {
			return nil, fmt.Errorf("brique %q : nom réservé au noyau (/api/%s)", m, m)
		}
		if seen[m] {
			return nil, fmt.Errorf("brique %q déclarée deux fois", m)
		}
		seen[m] = true
	}
	seen = map[string]bool{}
	for _, f := range flags {
		if !validName.MatchString(f.Name) {
			return nil, fmt.Errorf("flag %q : nom invalide (attendu %s)", f.Name, validName)
		}
		if f.Owner == "" {
			return nil, fmt.Errorf("flag %q sans propriétaire", f.Name)
		}
		if seen[f.Name] {
			return nil, fmt.Errorf("flag %q déclaré deux fois", f.Name)
		}
		seen[f.Name] = true
	}
	return &Service{
		store:   store,
		now:     now,
		modules: slices.Clone(modules),
		flags:   slices.Clone(flags),
		cache:   map[Kind]snapshot{},
	}, nil
}

// instant renvoie l'heure de l'horloge, en UTC et à la microseconde : la
// précision de timestamptz, pour que la valeur renvoyée soit celle stockée.
func (s *Service) instant() time.Time { return s.now().UTC().Truncate(time.Microsecond) }

// read renvoie les lignes de kind, depuis le cache s'il a moins de TTL, ou
// fraîches si fresh. Le verrou est tenu pendant la lecture en base : un
// basculement qui vide le cache pendant une lecture ne peut pas être écrasé
// par l'ancienne valeur, et une seule lecture en base a lieu à la fois. Une
// erreur n'est jamais mise en cache.
func (s *Service) read(ctx context.Context, kind Kind, fresh bool) (map[string]Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if snap, ok := s.cache[kind]; ok && !fresh {
		// Une horloge qui recule invalide aussi le cache.
		if age := now.Sub(snap.at); age >= 0 && age < TTL {
			return snap.rows, nil
		}
	}
	rows, err := s.store.Read(ctx, kind)
	if err != nil {
		delete(s.cache, kind)
		return nil, err
	}
	s.cache[kind] = snapshot{rows: rows, at: now}
	return rows, nil
}

// invalidate vide le cache de kind.
func (s *Service) invalidate(kind Kind) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cache, kind)
}

func (s *Service) moduleDeclared(name string) bool { return slices.Contains(s.modules, name) }

func (s *Service) flag(name string) (Flag, bool) {
	i := slices.IndexFunc(s.flags, func(f Flag) bool { return f.Name == name })
	if i < 0 {
		return Flag{}, false
	}
	return s.flags[i], true
}

// ModuleEnabled dit si la brique name est allumée (cache de TTL au plus).
// Brique absente de la base : éteinte. ErrModuleNotFound si elle n'est pas
// déclarée.
func (s *Service) ModuleEnabled(ctx context.Context, name string) (bool, error) {
	if !s.moduleDeclared(name) {
		return false, fmt.Errorf("%w : %q", ErrModuleNotFound, name)
	}
	rows, err := s.read(ctx, KindModule, false)
	if err != nil {
		return false, err
	}
	return rows[name].Enabled, nil
}

// FlagEnabled dit si le flag name est activé (cache de TTL au plus). Flag
// absent de la base : désactivé. ErrFlagNotFound s'il n'est pas déclaré.
func (s *Service) FlagEnabled(ctx context.Context, name string) (bool, error) {
	if _, ok := s.flag(name); !ok {
		return false, fmt.Errorf("%w : %q", ErrFlagNotFound, name)
	}
	rows, err := s.read(ctx, KindFlag, false)
	if err != nil {
		return false, err
	}
	return rows[name].Enabled, nil
}

// Modules renvoie l'état de chaque brique déclarée, lu en base (l'écran
// d'administration voit l'état réel) ; la lecture rafraîchit le cache.
func (s *Service) Modules(ctx context.Context) ([]Status, error) {
	rows, err := s.read(ctx, KindModule, true)
	if err != nil {
		return nil, err
	}
	out := make([]Status, 0, len(s.modules))
	for _, m := range s.modules {
		out = append(out, status(m, "", rows))
	}
	return out, nil
}

// Flags renvoie l'état de chaque flag déclaré, lu en base ; la lecture
// rafraîchit le cache.
func (s *Service) Flags(ctx context.Context) ([]Status, error) {
	return s.flagStatuses(ctx, true)
}

// CachedFlags renvoie l'état de chaque flag déclaré, depuis le cache de TTL
// au plus (navigation du front).
func (s *Service) CachedFlags(ctx context.Context) ([]Status, error) {
	return s.flagStatuses(ctx, false)
}

func (s *Service) flagStatuses(ctx context.Context, fresh bool) ([]Status, error) {
	rows, err := s.read(ctx, KindFlag, fresh)
	if err != nil {
		return nil, err
	}
	out := make([]Status, 0, len(s.flags))
	for _, f := range s.flags {
		out = append(out, status(f.Name, f.Owner, rows))
	}
	return out, nil
}

func status(name, owner string, rows map[string]Row) Status {
	st := Status{Name: name, Owner: owner}
	if r, ok := rows[name]; ok {
		at := r.UpdatedAt
		st.Enabled, st.UpdatedAt = r.Enabled, &at
	}
	return st
}

// SetModule allume (enabled) ou éteint la brique name, de façon idempotente,
// et vide le cache des briques de ce processus. ErrModuleNotFound si elle
// n'est pas déclarée.
func (s *Service) SetModule(ctx context.Context, name string, enabled bool) (Status, error) {
	if !s.moduleDeclared(name) {
		return Status{}, fmt.Errorf("%w : %q", ErrModuleNotFound, name)
	}
	return s.set(ctx, KindModule, name, "", enabled)
}

// SetFlag active ou désactive le flag name, de façon idempotente, et vide le
// cache des flags de ce processus. ErrFlagNotFound s'il n'est pas déclaré.
func (s *Service) SetFlag(ctx context.Context, name string, enabled bool) (Status, error) {
	f, ok := s.flag(name)
	if !ok {
		return Status{}, fmt.Errorf("%w : %q", ErrFlagNotFound, name)
	}
	return s.set(ctx, KindFlag, name, f.Owner, enabled)
}

func (s *Service) set(ctx context.Context, kind Kind, name, owner string, enabled bool) (Status, error) {
	row, err := s.store.Set(ctx, kind, name, enabled, s.instant())
	// Vidé même sur erreur : l'écriture a pu aboutir avant la panne.
	s.invalidate(kind)
	if err != nil {
		return Status{}, err
	}
	return status(name, owner, map[string]Row{name: row}), nil
}
