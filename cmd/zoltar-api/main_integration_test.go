//go:build integration

package main

import (
	"testing"

	"github.com/Lordkode/zoltar/internal/platform/pgtest"
)

// Sur une base neuve après migrate, chaque brique déclarée a sa ligne,
// allumée, et chaque flag déclaré la sienne, désactivée : les migrations
// suivent le registre de cmd.
func TestMigrationsMatchRegistry(t *testing.T) {
	pool := pgtest.New(t)
	ctx := t.Context()
	flags := coreFlags()
	for _, b := range declaredBricks() {
		var on bool
		if err := pool.QueryRow(ctx, `SELECT enabled FROM noyau.modules WHERE name = $1`, b.Name).Scan(&on); err != nil || !on {
			t.Errorf("brique %s : enabled = %v (%v), ligne allumée attendue", b.Name, on, err)
		}
		flags = append(flags, b.Flags...)
	}
	for _, f := range flags {
		on := true
		if err := pool.QueryRow(ctx, `SELECT enabled FROM noyau.flags WHERE name = $1`, string(f)).Scan(&on); err != nil || on {
			t.Errorf("flag %s : enabled = %v (%v), ligne désactivée attendue", f, on, err)
		}
	}
}
