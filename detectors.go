package archdescribe

import (
	"fmt"
	"slices"
)

// Origin says where a detector comes from.
type Origin string

const (
	BuiltIn       Origin = "built-in"
	Configuration Origin = "configuration"
)

// DetectorInfo is one detector in effect or switched off.
type DetectorInfo struct {
	Name     string
	Origin   Origin
	Language string
	// Disabled is true for a built-in detector the configuration switches
	// off.
	Disabled bool
	// Detail says what a configuration rule matches and where it is written.
	Detail string
}

// ListDetectors lists the built-in detectors and the rules of the
// configuration.
func (t Tool) ListDetectors(configPath string) ([]DetectorInfo, error) {
	cfg, err := t.load(configPath)
	if err != nil {
		return nil, err
	}

	var infos []DetectorInfo

	for _, detector := range t.Detectors.All() {
		infos = append(infos, DetectorInfo{
			Name:     detector.Name(),
			Origin:   BuiltIn,
			Language: detector.Language(),
			Disabled: slices.Contains(cfg.Detectors.Disable, detector.Name()),
			Detail:   "",
		})
	}

	for _, rule := range cfg.Detectors.Rules {
		infos = append(infos, DetectorInfo{
			Name:     rule.Name,
			Origin:   Configuration,
			Language: "",
			Disabled: false,
			Detail: fmt.Sprintf(
				"%s:%d: %s is %s", configPath, rule.Line, rule.Call, rule.Kind,
			),
		})
	}

	return infos, nil
}
