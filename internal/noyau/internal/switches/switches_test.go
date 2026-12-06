package switches

import (
	"context"
	"errors"
	"maps"
	"sync"
	"testing"
	"time"
)

// memStore est un stockage en mémoire qui compte les lectures en base.
type memStore struct {
	mu     sync.Mutex
	rows   map[Kind]map[string]Row
	reads  int
	err    error // panne simulée
	setErr error // Set écrit, puis renvoie cette erreur (panne après l'écriture)
}

func newMem() *memStore {
	return &memStore{rows: map[Kind]map[string]Row{KindModule: {}, KindFlag: {}}}
}

func (m *memStore) Read(_ context.Context, kind Kind) (map[string]Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reads++
	if m.err != nil {
		return nil, m.err
	}
	return maps.Clone(m.rows[kind]), nil
}

func (m *memStore) Set(_ context.Context, kind Kind, name string, enabled bool, at time.Time) (Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return Row{}, m.err
	}
	if r, ok := m.rows[kind][name]; ok && r.Enabled == enabled {
		return r, nil
	}
	m.rows[kind][name] = Row{Enabled: enabled, UpdatedAt: at}
	if m.setErr != nil {
		return Row{}, m.setErr
	}
	return m.rows[kind][name], nil
}

// put écrit directement en base, comme le ferait un autre processus.
func (m *memStore) put(kind Kind, name string, enabled bool, at time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[kind][name] = Row{Enabled: enabled, UpdatedAt: at}
}

// clock est une horloge factice.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

var t0 = time.Date(2026, 12, 5, 10, 0, 0, 123456789, time.UTC)

var preview = Flag{Name: "cockpit_preview", Owner: "cockpit"}

func setup(t *testing.T) (*Service, *memStore, *clock) {
	t.Helper()
	store, clk := newMem(), &clock{now: t0}
	svc, err := New(store, []string{"cockpit"}, []Flag{preview, {Name: "source_x", Owner: "noyau"}}, clk.Now)
	if err != nil {
		t.Fatal(err)
	}
	return svc, store, clk
}

// Registre : nom invalide, doublon ou flag sans propriétaire refusés.
func TestNewRejectsBadRegistry(t *testing.T) {
	for name, tc := range map[string]struct {
		modules []string
		flags   []Flag
	}{
		"brique en double":       {[]string{"cockpit", "cockpit"}, nil},
		"brique au nom vide":     {[]string{""}, nil},
		"brique en majuscules":   {[]string{"Cockpit"}, nil},
		"flag en double":         {nil, []Flag{preview, preview}},
		"flag au nom invalide":   {nil, []Flag{{Name: "cockpit-preview", Owner: "cockpit"}}},
		"flag sans propriétaire": {nil, []Flag{{Name: "x"}}},
		"brique admin":           {[]string{"admin"}, nil},
		"brique flags":           {[]string{"flags"}, nil},
		"brique me":              {[]string{"me"}, nil},
		"brique logout":          {[]string{"logout"}, nil},
		"brique sync":            {[]string{"sync"}, nil},
		"brique noyau":           {[]string{"noyau"}, nil},
	} {
		if _, err := New(newMem(), tc.modules, tc.flags, time.Now); err == nil {
			t.Errorf("%s : registre accepté", name)
		}
	}
}

// Brique ou flag déclaré mais absent de la base : éteint, désactivé.
func TestAbsentIsDisabled(t *testing.T) {
	svc, _, _ := setup(t)
	if on, err := svc.ModuleEnabled(t.Context(), "cockpit"); err != nil || on {
		t.Fatalf("brique absente = %v %v, éteinte attendue", on, err)
	}
	if on, err := svc.FlagEnabled(t.Context(), "cockpit_preview"); err != nil || on {
		t.Fatalf("flag absent = %v %v, désactivé attendu", on, err)
	}
	flags, err := svc.Flags(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(flags) != 2 || flags[0].Name != "cockpit_preview" || flags[0].Owner != "cockpit" ||
		flags[0].Enabled || flags[0].UpdatedAt != nil || flags[1].Name != "source_x" || flags[1].Owner != "noyau" {
		t.Fatalf("flags = %+v", flags)
	}
}

// Nom inconnu : erreur, rien n'est lu ni écrit.
func TestUnknownNames(t *testing.T) {
	svc, store, _ := setup(t)
	ctx := t.Context()
	if _, err := svc.ModuleEnabled(ctx, "finance"); !errors.Is(err, ErrModuleNotFound) {
		t.Errorf("ModuleEnabled(finance) = %v", err)
	}
	if _, err := svc.SetModule(ctx, "finance", false); !errors.Is(err, ErrModuleNotFound) {
		t.Errorf("SetModule(finance) = %v", err)
	}
	if _, err := svc.FlagEnabled(ctx, "inconnu"); !errors.Is(err, ErrFlagNotFound) {
		t.Errorf("FlagEnabled(inconnu) = %v", err)
	}
	if _, err := svc.SetFlag(ctx, "inconnu", true); !errors.Is(err, ErrFlagNotFound) {
		t.Errorf("SetFlag(inconnu) = %v", err)
	}
	// Un flag n'est pas une brique, ni l'inverse.
	if _, err := svc.SetModule(ctx, "cockpit_preview", true); !errors.Is(err, ErrModuleNotFound) {
		t.Errorf("SetModule(cockpit_preview) = %v", err)
	}
	if _, err := svc.SetFlag(ctx, "cockpit", true); !errors.Is(err, ErrFlagNotFound) {
		t.Errorf("SetFlag(cockpit) = %v", err)
	}
	if store.reads != 0 || len(store.rows[KindModule]) != 0 || len(store.rows[KindFlag]) != 0 {
		t.Fatalf("base touchée : %d lectures, %v", store.reads, store.rows)
	}
}

// Une ligne en base sans déclaration est ignorée.
func TestUndeclaredRowIgnored(t *testing.T) {
	svc, store, _ := setup(t)
	store.put(KindModule, "finance", true, t0)
	store.put(KindFlag, "ancien_flag", true, t0)
	mods, err := svc.Modules(t.Context())
	if err != nil || len(mods) != 1 || mods[0].Name != "cockpit" {
		t.Fatalf("Modules = %+v %v", mods, err)
	}
	flags, err := svc.Flags(t.Context())
	if err != nil || len(flags) != 2 {
		t.Fatalf("Flags = %+v %v", flags, err)
	}
	for _, f := range flags {
		if f.Name == "ancien_flag" {
			t.Fatalf("flag non déclaré listé : %+v", flags)
		}
	}
}

// Basculer crée la ligne si elle manque, pose updated_at depuis l'horloge
// (UTC, à la microseconde), et est idempotent.
func TestSetIdempotent(t *testing.T) {
	svc, store, clk := setup(t)
	ctx := t.Context()
	st, err := svc.SetFlag(ctx, "cockpit_preview", true)
	want := t0.Truncate(time.Microsecond)
	if err != nil || !st.Enabled || st.UpdatedAt == nil || !st.UpdatedAt.Equal(want) || st.Owner != "cockpit" {
		t.Fatalf("SetFlag = %+v %v, activé à %v attendu", st, err, want)
	}
	clk.advance(time.Hour)
	st, err = svc.SetFlag(ctx, "cockpit_preview", true)
	if err != nil || !st.Enabled || !st.UpdatedAt.Equal(want) {
		t.Fatalf("second SetFlag = %+v %v, inchangé attendu", st, err)
	}
	st, err = svc.SetModule(ctx, "cockpit", false)
	if err != nil || st.Enabled || !st.UpdatedAt.Equal(want.Add(time.Hour)) || store.rows[KindModule]["cockpit"].Enabled {
		t.Fatalf("SetModule = %+v %v", st, err)
	}
}

// Cache : un basculement fait par un autre processus est vu dès que TTL
// s'est écoulé, pas avant ; une seule lecture en base dans l'intervalle.
func TestCacheTTL(t *testing.T) {
	svc, store, clk := setup(t)
	ctx := t.Context()
	store.put(KindModule, "cockpit", true, t0)
	if on, err := svc.ModuleEnabled(ctx, "cockpit"); err != nil || !on {
		t.Fatalf("= %v %v", on, err)
	}
	store.put(KindModule, "cockpit", false, t0) // autre processus
	clk.advance(TTL - time.Millisecond)
	if on, _ := svc.ModuleEnabled(ctx, "cockpit"); !on {
		t.Fatal("cache ignoré avant TTL")
	}
	if store.reads != 1 {
		t.Fatalf("%d lectures en base avant TTL, 1 attendue", store.reads)
	}
	clk.advance(time.Millisecond)
	if on, _ := svc.ModuleEnabled(ctx, "cockpit"); on {
		t.Fatal("basculement d'un autre processus non vu après TTL")
	}
	if store.reads != 2 {
		t.Fatalf("%d lectures en base, 2 attendues", store.reads)
	}
}

// Les flags ont leur propre cache, avec la même borne.
func TestFlagCacheTTL(t *testing.T) {
	svc, store, clk := setup(t)
	ctx := t.Context()
	if on, _ := svc.FlagEnabled(ctx, "cockpit_preview"); on {
		t.Fatal("activé sur base vide")
	}
	store.put(KindFlag, "cockpit_preview", true, t0)
	if on, _ := svc.FlagEnabled(ctx, "cockpit_preview"); on {
		t.Fatal("cache ignoré avant TTL")
	}
	if flags, _ := svc.CachedFlags(ctx); flags[0].Enabled {
		t.Fatal("CachedFlags a ignoré le cache")
	}
	clk.advance(TTL)
	if on, _ := svc.FlagEnabled(ctx, "cockpit_preview"); !on {
		t.Fatal("basculement non vu après TTL")
	}
}

// Une horloge qui recule ne prolonge pas le cache.
func TestCacheClockBackwards(t *testing.T) {
	svc, store, clk := setup(t)
	ctx := t.Context()
	_, _ = svc.ModuleEnabled(ctx, "cockpit")
	store.put(KindModule, "cockpit", true, t0)
	clk.advance(-time.Second)
	if on, _ := svc.ModuleEnabled(ctx, "cockpit"); !on {
		t.Fatal("cache gardé alors que l'horloge a reculé")
	}
}

// Un basculement vide le cache du processus qui le fait : effet immédiat.
func TestSetInvalidatesCache(t *testing.T) {
	svc, store, _ := setup(t)
	ctx := t.Context()
	store.put(KindModule, "cockpit", true, t0)
	if on, _ := svc.ModuleEnabled(ctx, "cockpit"); !on {
		t.Fatal("brique éteinte")
	}
	if _, err := svc.SetModule(ctx, "cockpit", false); err != nil {
		t.Fatal(err)
	}
	if on, _ := svc.ModuleEnabled(ctx, "cockpit"); on {
		t.Fatal("cache non vidé par le basculement")
	}
	if _, err := svc.SetFlag(ctx, "cockpit_preview", true); err != nil {
		t.Fatal(err)
	}
	if on, _ := svc.FlagEnabled(ctx, "cockpit_preview"); !on {
		t.Fatal("cache des flags non vidé par le basculement")
	}
}

// Les listes d'administration lisent la base, sans attendre TTL.
func TestAdminListsAreFresh(t *testing.T) {
	svc, store, _ := setup(t)
	ctx := t.Context()
	_, _ = svc.ModuleEnabled(ctx, "cockpit")
	store.put(KindModule, "cockpit", true, t0)
	mods, err := svc.Modules(ctx)
	if err != nil || !mods[0].Enabled || mods[0].UpdatedAt == nil || !mods[0].UpdatedAt.Equal(t0) {
		t.Fatalf("Modules = %+v %v", mods, err)
	}
	// Et la lecture fraîche rafraîchit le cache.
	if on, _ := svc.ModuleEnabled(ctx, "cockpit"); !on {
		t.Fatal("cache non rafraîchi par la liste")
	}
}

// Panne de base : l'erreur remonte (jamais une ouverture) et n'est pas mise
// en cache ; un cache périmé n'est pas servi.
func TestStoreError(t *testing.T) {
	svc, store, clk := setup(t)
	ctx := t.Context()
	store.put(KindModule, "cockpit", true, t0)
	_, _ = svc.ModuleEnabled(ctx, "cockpit")
	clk.advance(TTL)
	store.err = errors.New("pg : connexion refusée")
	if on, err := svc.ModuleEnabled(ctx, "cockpit"); err == nil || on {
		t.Fatalf("panne = %v %v, erreur attendue", on, err)
	}
	if on, err := svc.FlagEnabled(ctx, "cockpit_preview"); err == nil || on {
		t.Fatalf("panne = %v %v, erreur attendue", on, err)
	}
	if _, err := svc.SetModule(ctx, "cockpit", false); err == nil {
		t.Fatal("SetModule en panne sans erreur")
	}
	store.err = nil
	if on, err := svc.ModuleEnabled(ctx, "cockpit"); err != nil || !on {
		t.Fatalf("après la panne = %v %v", on, err)
	}
}

// Sous -race : lectures et basculements concurrents.
func TestConcurrent(t *testing.T) {
	svc, _, clk := setup(t)
	ctx := t.Context()
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			_, _ = svc.ModuleEnabled(ctx, "cockpit")
			_, _ = svc.SetFlag(ctx, "cockpit_preview", i%2 == 0)
			_, _ = svc.CachedFlags(ctx)
			clk.advance(time.Second)
		})
	}
	wg.Wait()
}

// Un basculement qui échoue après avoir écrit vide quand même le cache : la
// lecture suivante relit la base et voit la nouvelle valeur.
func TestFailedSetInvalidatesCache(t *testing.T) {
	svc, store, _ := setup(t)
	ctx := t.Context()
	store.put(KindModule, "cockpit", true, t0)
	if on, err := svc.ModuleEnabled(ctx, "cockpit"); err != nil || !on {
		t.Fatalf("= %v %v", on, err)
	}
	reads := store.reads
	store.setErr = errors.New("pg : connexion coupée après l'écriture")
	if _, err := svc.SetModule(ctx, "cockpit", false); err == nil {
		t.Fatal("SetModule en échec sans erreur")
	}
	store.setErr = nil
	on, err := svc.ModuleEnabled(ctx, "cockpit")
	if err != nil || on {
		t.Fatalf("après l'échec = %v %v, éteinte attendue", on, err)
	}
	if store.reads != reads+1 {
		t.Fatalf("%d lectures en base après l'échec, 1 attendue", store.reads-reads)
	}
}
