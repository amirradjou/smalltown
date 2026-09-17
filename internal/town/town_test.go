package town

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadDefaultTown(t *testing.T) {
	tn, err := Load(filepath.Join("..", "..", "towns", "default.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if tn.Name != "Ashford Hollow" || len(tn.Characters) != 5 {
		t.Fatalf("got %q with %d characters", tn.Name, len(tn.Characters))
	}
	mira, ok := tn.Character("Mira Okafor")
	if !ok || mira.Work != "cafe" || mira.WakeMinute() != 6*60+30 {
		t.Fatalf("Mira = %+v", mira)
	}
	if _, ok := tn.Location("cafe"); !ok {
		t.Fatal("cafe location missing")
	}
	if ids := tn.LocationIDs(); ids[0] != "bakery" {
		t.Fatalf("LocationIDs not sorted: %v", ids)
	}
}

func TestValidation(t *testing.T) {
	base := `
name: T
locations:
  - {id: home, name: Home}
characters:
  - {name: A, home: home, wake: "07:00", sleep: "22:00"}
`
	if _, err := Parse([]byte(base)); err != nil {
		t.Fatalf("valid town rejected: %v", err)
	}
	for name, bad := range map[string]string{
		"unknown home":         strings.Replace(base, "home: home", "home: nowhere", 1),
		"bad wake":             strings.Replace(base, `wake: "07:00"`, `wake: "7am"`, 1),
		"unknown relationship": base + "    relationships: {B: friend}\n",
		"duplicate character":  base + "  - {name: A, home: home, wake: \"07:00\", sleep: \"22:00\"}\n",
	} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
