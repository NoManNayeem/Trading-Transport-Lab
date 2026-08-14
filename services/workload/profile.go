package workload

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// LoadProfile reads a workload profile from a YAML file.
func LoadProfile(path string) (Profile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Profile{}, err
	}
	var p Profile
	if err := yaml.Unmarshal(b, &p); err != nil {
		return Profile{}, fmt.Errorf("parse profile %s: %w", path, err)
	}
	if p.DurationSeconds <= 0 {
		return Profile{}, fmt.Errorf("profile %s: duration_seconds must be > 0", path)
	}
	return p, nil
}
