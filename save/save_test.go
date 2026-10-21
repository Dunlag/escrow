package save

import (
	"path/filepath"
	"reflect"
	"testing"
)

type partida struct {
	Name string
	N    int
	M    map[string]int
}

func TestSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "partida.json.gz")
	want := partida{Name: "alfa", N: 7, M: map[string]int{"a": 1, "b": 2}}
	// Dos veces: la segunda sobrescribe (en Windows renombrar sobre un archivo existente es un caso aparte).
	for range 2 {
		if err := Save(path, want); err != nil {
			t.Fatal(err)
		}
	}
	var got partida
	if err := Load(path, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load = %+v, quería %+v", got, want)
	}
}

func TestLoadInexistente(t *testing.T) {
	var v partida
	if err := Load(filepath.Join(t.TempDir(), "no.json.gz"), &v); err == nil {
		t.Error("Load de archivo inexistente no devolvió error")
	}
}
