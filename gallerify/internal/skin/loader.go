package skin

import (
	"embed"
	"fmt"
	"io/fs"
)

// FS is the embedded skin assets, set by the main package via go:embed.
var FS embed.FS

var Available = []string{"space", "family", "flowers", "city", "friends"}

// Validate returns an error if the skin name is unknown.
func Validate(name string) error {
	for _, s := range Available {
		if s == name {
			return nil
		}
	}
	return fmt.Errorf("unknown skin %q: choose from %v", name, Available)
}

// Sub returns the sub-filesystem rooted at skins/{name}.
func Sub(name string) (fs.FS, error) {
	return fs.Sub(FS, "skins/"+name)
}
