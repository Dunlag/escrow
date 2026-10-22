package engine

import (
	"reflect"
	"testing"
	"time"
)

// Tecnología de la Red suma un 5 % de Red generada por nivel.
func TestGridTechBoostsEnergy(t *testing.T) {
	u, p := newGame(1)
	p.Buildings["grid_plant"] = 5
	base, _ := u.Energy(p)
	u.Player("p1").Research["grid_tech"] = 4
	if got, _ := u.Energy(p); !near(got, base*1.2) {
		t.Fatalf("Red con grid_tech 4 = %v, quiero %v", got, base*1.2)
	}
}

// Computación cuántica acelera la investigación un 10 % por nivel; no las obras.
func TestComputingSpeedsResearch(t *testing.T) {
	u, p := newGame(1)
	p.Buildings["lab"] = 1
	res, obra := u.Duration(p, "armor_tech", 3), u.Duration(p, "ferrite_mine", 5)
	u.Player("p1").Research["computing"] = 5
	if got, want := u.Duration(p, "armor_tech", 3), time.Duration(float64(res)/1.5).Round(time.Second); got != want {
		t.Fatalf("investigación con computing 5 = %v, quiero %v", got, want)
	}
	if got := u.Duration(p, "ferrite_mine", 5); got != obra {
		t.Fatalf("computing cambia las obras: %v → %v", obra, got)
	}
}

func TestNextLevel(t *testing.T) {
	u, p := newGame(1)
	p.Buildings = map[string]int{"grid_plant": 3, "ferrite_mine": 2, "factory": 1}
	before := *p
	cases := []struct {
		id    string
		check func(Preview) bool
		what  string
	}{
		{"ferrite_mine", func(v Preview) bool {
			return v.Level == 3 && v.NextRates[Ferrite] > v.Rates[Ferrite] && v.NextCons > v.Cons
		},
			"más Ferrita y más consumo de Red"},
		{"grid_plant", func(v Preview) bool { return v.NextProd > v.Prod && v.NextCons == v.Cons }, "más Red generada"},
		{"ferrite_store", func(v Preview) bool { return v.NextCap[Ferrite] > v.Capacity[Ferrite] }, "más capacidad"},
		{"factory", func(v Preview) bool { return near(v.NextBuild/v.BuildDiv, 1.5) }, "obras 1,5 veces más rápidas (1+1 → 1+2)"},
		{"computing", func(v Preview) bool { return v.Level == 1 && near(v.NextLab/v.LabDiv, 1.1) }, "investigación un 10 % más rápida"},
		{"grid_tech", func(v Preview) bool { return near(v.NextProd, v.Prod*1.05) }, "un 5 % más de Red"},
	}
	for _, c := range cases {
		if v := u.NextLevel(p, c.id); !c.check(v) {
			t.Errorf("%s: quiero %s, tengo %+v", c.id, c.what, v)
		}
	}
	if !reflect.DeepEqual(*p, before) || u.Player("p1").Research["computing"] != 0 {
		t.Fatal("NextLevel cambió el universo")
	}
}

func TestUnlocks(t *testing.T) {
	cases := map[string][]string{
		"factory":   {"shipyard"},
		"computing": nil,
		"lab":       {"grid_tech", "computing", "chem_drive", "ion_drive", "licenses", "counterintel", "weapons_tech", "shield_tech", "armor_tech"},
	}
	for id, want := range cases {
		if got := Unlocks(id); !reflect.DeepEqual(got, want) {
			t.Errorf("Unlocks(%s) = %v, quiero %v", id, got, want)
		}
	}
}
