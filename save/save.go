// Package save guarda y carga la partida en disco como JSON comprimido con gzip.
package save

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
)

// Save serializa v a JSON, lo comprime con gzip y lo escribe de forma atómica:
// primero a path+".tmp" y después renombra sobre path, para no dejar la partida
// a medio escribir si el proceso se corta.
func Save(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw := gzip.NewWriter(f)
	err = json.NewEncoder(zw).Encode(v)
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = f.Sync() // a disco antes del rename: un apagón no deja la partida vacía
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// Load abre path, descomprime gzip y decodifica el JSON en v.
func Load(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer zr.Close()
	return json.NewDecoder(zr).Decode(v)
}

// DefaultPath devuelve la ruta de la partida en el directorio de configuración del usuario.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "escrow", "partida.json.gz"), nil
}
