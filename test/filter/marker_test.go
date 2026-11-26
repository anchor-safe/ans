package filter_test

import (
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestPluginDiscoveryIsMarkerScoped proves AC-013 at the configuration level:
// the CMP activates only when the source contains ans.yaml.
func TestPluginDiscoveryIsMarkerScoped(t *testing.T) {
	raw, err := os.ReadFile("../../deploy/plugin/plugin.yaml")
	if err != nil {
		t.Fatalf("read plugin.yaml: %v", err)
	}
	var plugin struct {
		APIVersion string `yaml:"apiVersion"`
		Kind       string `yaml:"kind"`
		Metadata   struct {
			Name string `yaml:"name"`
		} `yaml:"metadata"`
		Spec struct {
			Discover struct {
				Find struct {
					Glob string `yaml:"glob"`
				} `yaml:"find"`
			} `yaml:"discover"`
			Generate struct {
				Command []string `yaml:"command"`
			} `yaml:"generate"`
		} `yaml:"spec"`
	}
	if err := yaml.Unmarshal(raw, &plugin); err != nil {
		t.Fatalf("parse plugin.yaml: %v", err)
	}
	if plugin.APIVersion != "argoproj.io/v1alpha1" || plugin.Kind != "ConfigManagementPlugin" {
		t.Fatalf("unexpected plugin document: %s/%s", plugin.APIVersion, plugin.Kind)
	}
	if plugin.Metadata.Name != "ans" {
		t.Fatalf("plugin name = %q", plugin.Metadata.Name)
	}
	if plugin.Spec.Discover.Find.Glob != "**/ans.yaml" {
		t.Fatalf("discovery glob = %q", plugin.Spec.Discover.Find.Glob)
	}
	command := plugin.Spec.Generate.Command
	if len(command) != 2 || command[0] != "ans" || command[1] != "generate" {
		t.Fatalf("generate command = %v", command)
	}
}
