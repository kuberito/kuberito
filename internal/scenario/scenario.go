// Package scenario loads a declarative lab scenario and plans the objects of each cluster with the
// creation and change times they must show once aged.
package scenario

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"sigs.k8s.io/yaml"
)

// SchemaVersion of scenario files this build reads.
const SchemaVersion = 1

//go:embed scenarios/*.yaml crds/*.yaml
var files embed.FS

// Sides of the lab.
const (
	Source = "source"
	Target = "target"
)

// Scenario is the declarative description of both clusters.
type Scenario struct {
	SchemaVersion int                    `json:"schema_version"`
	Name          string                 `json:"name"`
	Description   string                 `json:"description"`
	Clusters      map[string]ClusterSpec `json:"clusters"`
	Teams         []Team                 `json:"teams"`
	Apps          []App                  `json:"apps"`
}

// ClusterSpec sets the flavor simulated on a side: openshift, eks or kubernetes.
type ClusterSpec struct {
	Flavor string `json:"flavor"`
}

// Team owns namespaces.
type Team struct {
	Name       string   `json:"name"`
	Namespaces []string `json:"namespaces"`
}

// App is one application and how it looks on each side.
type App struct {
	Name        string `json:"name"`
	Namespace   string `json:"namespace"`
	Kind        string `json:"kind"`
	Manager     string `json:"manager"`
	Replicas    *int   `json:"replicas,omitempty"`
	Image       string `json:"image"`
	Expose      string `json:"expose,omitempty"`
	ConfigMaps  int    `json:"configmaps,omitempty"`
	Secrets     int    `json:"secrets,omitempty"`
	PDB         bool   `json:"pdb,omitempty"`
	HPA         bool   `json:"hpa,omitempty"`
	Storage     string `json:"storage,omitempty"`
	LegacyToken bool   `json:"legacy_token,omitempty"`
	Source      *Side  `json:"source,omitempty"`
	Target      *Side  `json:"target,omitempty"`
}

// Side holds the per-cluster view of an app. Ages are days before the seed moment.
type Side struct {
	Created int    `json:"created"`
	Changed int    `json:"changed,omitempty"`
	Wave    Wave   `json:"wave,omitempty"`
	Manager string `json:"manager,omitempty"`
	Expose  string `json:"expose,omitempty"`
	Drift   string `json:"drift,omitempty"`
}

// Wave accepts a number or a word ("new") in YAML.
type Wave string

// UnmarshalJSON accepts both 2 and "new".
func (w *Wave) UnmarshalJSON(b []byte) error {
	var n int
	if err := json.Unmarshal(b, &n); err == nil {
		*w = Wave(strconv.Itoa(n))
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("wave: %w", err)
	}
	*w = Wave(s)
	return nil
}

// Load reads a scenario file, or the embedded default when path is empty.
func Load(path string) (*Scenario, error) {
	var raw []byte
	var err error
	if path == "" {
		raw, err = files.ReadFile("scenarios/migration.yaml")
	} else {
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	js, err := yaml.YAMLToJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("scenario: %w", err)
	}
	var s Scenario
	if err := json.Unmarshal(js, &s); err != nil {
		return nil, fmt.Errorf("scenario: %w", err)
	}
	if s.SchemaVersion < 1 || s.SchemaVersion > SchemaVersion {
		return nil, fmt.Errorf("scenario: schema_version %d not supported", s.SchemaVersion)
	}
	return &s, s.validate()
}

var validKinds = map[string]bool{"Deployment": true, "StatefulSet": true, "CronJob": true, "DeploymentConfig": true, "Pod": true}
var validManagers = map[string]bool{"helm": true, "argocd": true, "flux": true, "kubectl": true, "operator": true}

func (s *Scenario) validate() error {
	nsTeam := map[string]string{}
	for _, t := range s.Teams {
		for _, ns := range t.Namespaces {
			nsTeam[ns] = t.Name
		}
	}
	seen := map[string]bool{}
	for _, a := range s.Apps {
		key := a.Namespace + "/" + a.Name
		switch {
		case seen[key]:
			return fmt.Errorf("scenario: app %s declared twice", key)
		case nsTeam[a.Namespace] == "":
			return fmt.Errorf("scenario: app %s in a namespace without team", key)
		case !validKinds[a.Kind]:
			return fmt.Errorf("scenario: app %s has unsupported kind %q", key, a.Kind)
		case !validManagers[a.Manager]:
			return fmt.Errorf("scenario: app %s has unsupported manager %q", key, a.Manager)
		case a.Source == nil && a.Target == nil:
			return fmt.Errorf("scenario: app %s is on no side", key)
		case a.Kind == "DeploymentConfig" && a.Target != nil:
			return fmt.Errorf("scenario: app %s: DeploymentConfig exists only on the openshift source", key)
		}
		seen[key] = true
	}
	return nil
}

// TeamOf returns the team of a namespace.
func (s *Scenario) TeamOf(ns string) string {
	for _, t := range s.Teams {
		for _, n := range t.Namespaces {
			if n == ns {
				return t.Name
			}
		}
	}
	return ""
}

// CRD returns an embedded CRD manifest by file name.
func CRD(name string) ([]byte, error) { return files.ReadFile("crds/" + name) }

func yamlToJSON(doc string) ([]byte, error) { return yaml.YAMLToJSON([]byte(doc)) }
