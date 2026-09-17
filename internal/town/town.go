// Package town defines a town: its lore, its locations and the characters who
// live there. Towns are authored as YAML (see towns/default.yaml).
package town

import (
	"fmt"
	"os"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/amirradjou/smalltown/internal/clock"
)

// Town is a complete, validated town definition.
type Town struct {
	Name       string      `yaml:"name"`
	Lore       string      `yaml:"lore"`
	Locations  []Location  `yaml:"locations"`
	Characters []Character `yaml:"characters"`
}

// Location is somewhere a character can be. ID is the stable key used by
// characters and events; Name is what prompts and logs show.
type Location struct {
	ID          string `yaml:"id"`
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// Character is a resident. Home and Work are location IDs. Wake and Sleep are
// "HH:MM" times of day. Relationships map another character's name to how this
// character sees them.
type Character struct {
	Name          string            `yaml:"name"`
	Age           int               `yaml:"age"`
	Occupation    string            `yaml:"occupation"`
	Home          string            `yaml:"home"`
	Work          string            `yaml:"work"`
	Wake          string            `yaml:"wake"`
	Sleep         string            `yaml:"sleep"`
	Traits        []string          `yaml:"traits"`
	Bio           string            `yaml:"bio"`
	Relationships map[string]string `yaml:"relationships"`
}

// WakeMinute returns the wake time as minutes since midnight.
func (c Character) WakeMinute() int { m, _ := clock.ParseClock(c.Wake); return m }

// SleepMinute returns the bedtime as minutes since midnight.
func (c Character) SleepMinute() int { m, _ := clock.ParseClock(c.Sleep); return m }

// Load reads and validates a town from a YAML file.
func Load(path string) (*Town, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse decodes and validates a town from YAML bytes.
func Parse(b []byte) (*Town, error) {
	var t Town
	if err := yaml.Unmarshal(b, &t); err != nil {
		return nil, fmt.Errorf("town: %w", err)
	}
	if err := t.Validate(); err != nil {
		return nil, err
	}
	return &t, nil
}

// Validate checks that every reference resolves and every field is usable.
func (t *Town) Validate() error {
	if t.Name == "" {
		return fmt.Errorf("town: name is required")
	}
	if len(t.Locations) == 0 || len(t.Characters) == 0 {
		return fmt.Errorf("town %q: needs at least one location and one character", t.Name)
	}
	locs := map[string]bool{}
	for _, l := range t.Locations {
		if l.ID == "" || l.Name == "" {
			return fmt.Errorf("town %q: every location needs an id and a name", t.Name)
		}
		if locs[l.ID] {
			return fmt.Errorf("town %q: duplicate location id %q", t.Name, l.ID)
		}
		locs[l.ID] = true
	}
	names := map[string]bool{}
	for _, c := range t.Characters {
		if c.Name == "" {
			return fmt.Errorf("town %q: every character needs a name", t.Name)
		}
		if names[c.Name] {
			return fmt.Errorf("town %q: duplicate character %q", t.Name, c.Name)
		}
		names[c.Name] = true
	}
	for _, c := range t.Characters {
		if !locs[c.Home] {
			return fmt.Errorf("character %q: home %q is not a location", c.Name, c.Home)
		}
		if c.Work != "" && !locs[c.Work] {
			return fmt.Errorf("character %q: work %q is not a location", c.Name, c.Work)
		}
		for _, hm := range []string{c.Wake, c.Sleep} {
			if _, err := clock.ParseClock(hm); err != nil {
				return fmt.Errorf("character %q: %w", c.Name, err)
			}
		}
		for other := range c.Relationships {
			if !names[other] {
				return fmt.Errorf("character %q: relationship with unknown character %q", c.Name, other)
			}
		}
	}
	return nil
}

// Location returns the location with the given ID.
func (t *Town) Location(id string) (Location, bool) {
	for _, l := range t.Locations {
		if l.ID == id {
			return l, true
		}
	}
	return Location{}, false
}

// Character returns the character with the given name.
func (t *Town) Character(name string) (Character, bool) {
	for _, c := range t.Characters {
		if c.Name == name {
			return c, true
		}
	}
	return Character{}, false
}

// LocationIDs returns every location ID, sorted, for use in schema enums.
func (t *Town) LocationIDs() []string {
	ids := make([]string, 0, len(t.Locations))
	for _, l := range t.Locations {
		ids = append(ids, l.ID)
	}
	sort.Strings(ids)
	return ids
}

// CharacterNames returns every character name, sorted.
func (t *Town) CharacterNames() []string {
	names := make([]string, 0, len(t.Characters))
	for _, c := range t.Characters {
		names = append(names, c.Name)
	}
	sort.Strings(names)
	return names
}
