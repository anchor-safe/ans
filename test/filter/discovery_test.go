package filter_test

import (
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestPluginHasNoDiscovery proves the CMP is selected only by an explicit
// plugin name: without discover rules Argo CD never auto-activates ans.
func TestPluginHasNoDiscovery(t *testing.T) {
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
			Discover map[string]any `yaml:"discover"`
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
	if len(plugin.Spec.Discover) != 0 {
		t.Fatalf("plugin.yaml configures discovery: %v", plugin.Spec.Discover)
	}
	command := plugin.Spec.Generate.Command
	if len(command) != 2 || command[0] != "ans" || command[1] != "generate" {
		t.Fatalf("generate command = %v", command)
	}
}
