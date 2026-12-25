// Package comfy puts ComfyUI together, the engine for pictures and clips. Its parts arrive with the models that need it.
package comfy

import (
	"context"
	"embed"
	"encoding/json"
	"path"
	"slices"
	"strings"

	"localai/internal/catalogue"
	"localai/internal/engines"
	"localai/internal/llm"
	"localai/internal/pykit"
	"localai/internal/storage"
)

// Kind is that of the engine in the catalogue.
const Kind = "comfy"

const pathsFile = "app/extra_model_paths.yaml"

//go:embed terms
var terms embed.FS

// Terms returns the licences of the models, which each person accepts once before the download.
func Terms() (string, error) {
	var all []string
	for _, name := range []string{"minimax-h3.txt", "minimax-h3-image.txt"} {
		b, err := terms.ReadFile("terms/" + name)
		if err != nil {
			return "", err
		}
		all = append(all, string(b))
	}
	return strings.Join(all, "\n\n"), nil
}

// Kit unpacks the engine once and says how to start it.
type Kit struct{ pykit.Kit }

func New(store *storage.Store, files pykit.Files) *Kit {
	return &Kit{pykit.Kit{Store: store, Files: files, Folder: "engines/comfy", Mark: "app/main.py", Most: 12 << 30}} // the parts have about 6.5 GB
}

// Launch says how to start the engine with every model of the list that is here. It gives llm.ErrNoEngine when there is none, or while the engine is not unpacked.
func (k *Kit) Launch(ctx context.Context, all []*catalogue.Model) (engines.ComfyLaunch, error) {
	var dirs []string
	var m *catalogue.Model
	for _, one := range all {
		more, err := k.Dirs(ctx, one)
		if err != nil {
			return engines.ComfyLaunch{}, err
		}
		for _, dir := range more {
			if m = one; !slices.Contains(dirs, dir) {
				dirs = append(dirs, dir)
			}
		}
	}
	if m == nil || !k.Ready(m) {
		return engines.ComfyLaunch{}, llm.ErrNoEngine
	}
	// JSON is also YAML. Written each time, because the data folder may have moved.
	in := strings.Join(dirs, "\n")
	b, err := json.Marshal(map[string]any{"app": map[string]string{"diffusion_models": in, "text_encoders": in, "vae": in, "loras": in}})
	if err != nil {
		return engines.ComfyLaunch{}, err
	}
	root, err := k.Store.Root()
	if err != nil {
		return engines.ComfyLaunch{}, err
	}
	defer root.Close()
	if err := root.WriteFile(path.Join(k.Home(m), pathsFile), b, 0o600); err != nil {
		return engines.ComfyLaunch{}, err
	}
	return engines.ComfyLaunch{Python: k.Python(m), Home: k.Dir(m) + "/app"}, nil
}
