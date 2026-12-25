package service

import (
	"context"
	"time"

	"github.com/pm6422/luix-db-admin/internal/config"
	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/store"
)

// preset is a connection from the environment, with what was changed in the interface.
type preset struct {
	config.Connection
	color string
}

func (s *Service) viewPreset(p preset) Connection {
	key := envPrefix + p.Key
	return Connection{
		Key: key, Name: p.Name, Engine: p.Engine, Host: p.Host, Port: p.Port, Username: p.Username,
		HasPassword: p.Password != "", Database: p.Database, FilePath: p.FilePath, TLSMode: p.TLSMode, ReadOnly: p.ReadOnly,
		Color: p.color, Preset: true, Connected: s.pool.Connected(key),
	}
}

func (s *Service) changedPresets(ctx context.Context) ([]preset, error) {
	rows, err := s.queries.ListPresetChanges(ctx)
	if err != nil {
		return nil, err
	}
	changes := map[string]store.PresetChange{}
	for _, row := range rows {
		changes[row.ConnectionKey] = row
	}
	out := make([]preset, 0, len(s.presets))
	for _, configured := range s.presets {
		out = append(out, combine(configured, changes[envPrefix+configured.Key]))
	}
	return out, nil
}

func (s *Service) changedPreset(ctx context.Context, key string) (preset, error) {
	presets, err := s.changedPresets(ctx)
	if err != nil {
		return preset{}, err
	}
	for _, p := range presets {
		if envPrefix+p.Key == key {
			return p, nil
		}
	}
	return preset{}, engine.ErrNotFound
}

func combine(configured config.Connection, change store.PresetChange) preset {
	p := preset{Connection: configured, color: change.Color}
	if change.Name != "" {
		p.Name = change.Name
	}
	if change.DatabaseName != "" {
		p.Database = change.DatabaseName
	}
	p.ReadOnly = p.ReadOnly || change.ReadOnly // the interface cannot take this protection away
	return p
}

// changePreset checks a form and returns the preset it leads to, with what has to be stored.
func (s *Service) changePreset(ctx context.Context, key string, form ConnectionForm) (preset, store.PresetChange, error) {
	fail := func(err error) (preset, store.PresetChange, error) { return preset{}, store.PresetChange{}, err }
	var configured *config.Connection
	for i := range s.presets {
		if envPrefix+s.presets[i].Key == key {
			configured = &s.presets[i]
		}
	}
	if configured == nil {
		return fail(engine.ErrNotFound)
	}
	c := configured
	if form.Engine != c.Engine || form.Host != c.Host || form.Port != c.Port || form.Username != c.Username ||
		form.FilePath != c.FilePath || form.TLSMode != c.TLSMode || form.Password != nil {
		return fail(ErrLocked)
	}
	if err := s.checkLabels(ctx, key, &form); err != nil {
		return fail(err)
	}
	if c.ReadOnly && !form.ReadOnly {
		return fail(engine.Invalid("Read-only is switched on in the environment, so it cannot be switched off here"))
	}
	change := store.PresetChange{
		ConnectionKey: key, ReadOnly: form.ReadOnly && !c.ReadOnly, Color: form.Color, UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if form.Name != c.Name {
		change.Name = form.Name
	}
	if form.Database != c.Database && c.Engine != engine.SQLite {
		change.DatabaseName = form.Database
	}
	return combine(*c, change), change, nil
}

func (s *Service) updatePreset(ctx context.Context, key string, form ConnectionForm) (Connection, error) {
	p, change, err := s.changePreset(ctx, key, form)
	if err != nil {
		return Connection{}, err
	}
	err = s.queries.SavePresetChange(ctx, store.SavePresetChangeParams(change))
	s.pool.Close(key)
	return s.viewPreset(p), err
}
