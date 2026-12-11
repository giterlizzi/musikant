// Package stdlib is the standard library of musikant: voices, instruments,
// patterns and rhythms written in .mus files. They are built into the
// program, so that "use bassi" works anywhere, with no -I.
package stdlib

import (
	"embed"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
)

//go:embed *.mus vintage/*.mus
var files embed.FS

// Dir is the name of the library among the directories where "use"
// looks, the last one. It is not a directory on disk: a path under it is
// read from the program.
const Dir = "(stdlib)"

// Is tells whether a path is in the library.
func Is(p string) bool {
	return strings.HasPrefix(filepath.ToSlash(p), Dir+"/")
}

// Read reads a file of the library, as "(stdlib)/bassi.mus". A file it
// does not have gives an error that matches fs.ErrNotExist.
func Read(p string) ([]byte, error) {
	name, ok := strings.CutPrefix(filepath.ToSlash(p), Dir+"/")
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
	}
	return files.ReadFile(path.Clean(name))
}

// Files lists the files of the library, as "use" names them: "bassi.mus",
// "vintage/808.mus".
func Files() []string {
	var out []string
	fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	return out
}
