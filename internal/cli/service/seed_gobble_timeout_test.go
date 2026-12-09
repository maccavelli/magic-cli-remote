package service

import (
	"os"
	"path/filepath"
	"testing"

	yaml "go.yaml.in/yaml/v3"
)

// MADR 0257 AR5: gobble's prompts wait until they are answered, so no file the
// repository ships, the setup seed first, holds providers.gobble's
// permission_timeout_seconds. The other providers keep theirs.
func TestSeedHasNoGobbleTimeout(t *testing.T) {
	files := map[string][]byte{"defaults_mcremote.yaml": defaultConfigMcremote}
	for _, name := range []string{"config.example.yaml", "config.prod.example.yaml", "config.mesh-grok.yaml"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "configs", name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = b
	}
	for name, body := range files {
		var doc struct {
			Providers map[string]map[string]any `yaml:"providers"`
		}
		if err := yaml.Unmarshal(body, &doc); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		gobble, ok := doc.Providers["gobble"]
		if !ok {
			t.Errorf("[AR5] %s has no providers.gobble block", name)
			continue
		}
		if v, present := gobble["permission_timeout_seconds"]; present {
			t.Errorf("[AR5] %s: providers.gobble.permission_timeout_seconds = %v, want the key left out (MADR 0257 AR5)", name, v)
		}
		if _, present := doc.Providers["grok"]["permission_timeout_seconds"]; !present {
			t.Errorf("[AR5] %s: providers.grok.permission_timeout_seconds is gone, want it kept", name)
		}
	}
}
