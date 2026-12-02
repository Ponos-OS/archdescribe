package config_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kasir-barati/archdescribe/internal/config"
)

const validFile = `version: 1

services:
  - name: orders-api
    root: services/orders-api
    language: python
  - name: billing
    root: services/billing
    language: python

extraction:
  dir: .archdescribe/extracted

outputs:
  - format: c4
    dir: architecture/generated
    options:
      project: shop

ignore:
  - "**/migrations/**"

unresolved: warn

detectors:
  rules: []
`

func known() config.Known {
	return config.Known{
		Languages:      []string{"python"},
		OperationKinds: []string{"broker.publish", "cache.read"},
		Detectors:      []string{"fastapi", "strawberry"},
		Formats: map[string]config.OptionsValidator{
			"c4": func(options map[string]any) []config.OptionError {
				var problems []config.OptionError

				for key := range options {
					if key != "project" {
						problems = append(problems, config.OptionError{
							Key:     key,
							Message: "is not accepted by c4; accepted options: project",
						})
					}
				}

				if _, ok := options["project"]; !ok {
					problems = append(problems, config.OptionError{
						Key:     "project",
						Message: "is required by c4",
					})
				}

				return problems
			},
		},
	}
}

func workspace(t *testing.T, content string, dirs ...string) string {
	t.Helper()

	root := t.TempDir()

	for _, dir := range dirs {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.WriteFile(
		filepath.Join(root, "archdescribe.yaml"),
		[]byte(content),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	return filepath.Join(root, "archdescribe.yaml")
}

func problems(t *testing.T, content string, dirs ...string) []string {
	t.Helper()

	path := workspace(t, content, dirs...)

	_, err := config.Load(path, known())
	if err == nil {
		return nil
	}

	text := strings.ReplaceAll(err.Error(), filepath.Dir(path)+"/", "")

	return strings.Split(text, "\n")
}

func serviceDirs() []string {
	return []string{"services/orders-api", "services/billing"}
}

func replace(old, replacement string) string {
	return strings.Replace(validFile, old, replacement, 1)
}

func TestLoadAcceptsAValidFileAndResolvesPathsAgainstItsDirectory(
	t *testing.T,
) {
	withRules := replace(
		"rules: []",
		`disable: [strawberry]
  rules:
    - name: publisher
      call: shop.queues.Publisher.send
      kind: broker.publish
      target: 0
      system: RabbitMQ
    - {name: cache, call: redis.Redis.get, kind: cache.read, target: key}`,
	)
	path := workspace(t, withRules+"\nresolve:\n  depth: 3\n", serviceDirs()...)

	cfg, err := config.Load(path, known())
	if err != nil {
		t.Fatalf("a valid file was rejected: %v", err)
	}

	wantDetectors := config.Detectors{
		Disable: []string{"strawberry"},
		Rules: []config.Rule{
			{
				Name: "publisher", Call: "shop.queues.Publisher.send",
				Kind: "broker.publish", System: "RabbitMQ", Line: 28,
			},
			{
				Name: "cache", Call: "redis.Redis.get", Kind: "cache.read",
				Keyword: "key", Line: 33,
			},
		},
	}
	if !reflect.DeepEqual(cfg.Detectors, wantDetectors) {
		t.Errorf("Detectors = %+v, want %+v", cfg.Detectors, wantDetectors)
	}

	if cfg.ResolveDepth != 3 {
		t.Errorf("ResolveDepth = %d, want 3", cfg.ResolveDepth)
	}

	base := filepath.Dir(path)

	if cfg.Dir != base {
		t.Errorf("Dir = %q, want the file's directory %q", cfg.Dir, base)
	}

	if got, want := cfg.Services[1].Root, filepath.Join(
		base,
		"services/billing",
	); got != want {
		t.Errorf("service root = %q, want %q", got, want)
	}

	if got, want := cfg.Outputs[0].Dir, filepath.Join(
		base,
		"architecture/generated",
	); got != want {
		t.Errorf("output dir = %q, want %q", got, want)
	}

	if got, want := cfg.ExtractionDir, filepath.Join(
		base,
		".archdescribe/extracted",
	); got != want {
		t.Errorf("extraction dir = %q, want %q", got, want)
	}

	if got := cfg.Outputs[0].Options["project"]; got != "shop" {
		t.Errorf("project option = %v, want shop", got)
	}
}

func TestLoadReportsEachProblem(t *testing.T) {
	cases := []struct {
		name string
		file string
		dirs []string
		want []string
	}{
		{
			name: "an unknown top-level key",
			file: replace("ignore:", "cache: true\nignore:"),
			dirs: serviceDirs(),
			want: []string{
				"archdescribe.yaml:20: cache is not a known key; accepted keys: version, services, extraction, outputs, ignore, unresolved, resolve, detectors",
			},
		},
		{
			name: "an unknown nested key",
			file: replace(
				"    language: python\n  - name: billing",
				"    language: python\n    port: 8000\n  - name: billing",
			),
			dirs: serviceDirs(),
			want: []string{
				"archdescribe.yaml:7: services[0].port is not a known key; accepted keys: name, root, language",
			},
		},
		{
			name: "a resolve depth out of range",
			file: validFile + "\nresolve:\n  depth: 0\n",
			dirs: serviceDirs(),
			want: []string{
				"archdescribe.yaml:29: resolve.depth 0 is not accepted; accepted values: 1 to 50",
			},
		},
		{
			name: "a resolve section without a depth and with an unknown key",
			file: validFile + "\nresolve:\n  deph: 3\n",
			dirs: serviceDirs(),
			want: []string{
				"archdescribe.yaml:29: resolve.deph is not a known key; accepted keys: depth",
				"archdescribe.yaml:29: resolve.depth is required",
			},
		},
		{
			name: "a missing required key",
			file: replace("    root: services/billing\n", ""),
			dirs: serviceDirs(),
			want: []string{"archdescribe.yaml:7: services[1].root is required"},
		},
		{
			name: "a value of the wrong type",
			file: replace("version: 1", `version: "1"`),
			dirs: serviceDirs(),
			want: []string{"archdescribe.yaml:1: version must be an integer"},
		},
		{
			name: "a list where a mapping belongs",
			file: replace(
				"extraction:\n  dir: .archdescribe/extracted",
				"extraction:\n  - dir",
			),
			dirs: serviceDirs(),
			want: []string{
				"archdescribe.yaml:12: extraction must be a mapping",
			},
		},
		{
			name: "an unsupported version",
			file: replace("version: 1", "version: 2"),
			dirs: serviceDirs(),
			want: []string{
				"archdescribe.yaml:1: version 2 is not supported; supported versions: 1",
			},
		},
		{
			name: "an unknown format",
			file: replace("format: c4", "format: c5"),
			dirs: serviceDirs(),
			want: []string{
				`archdescribe.yaml:15: outputs[0].format "c5" is not a known format; known formats: c4`,
			},
		},
		{
			name: "an option the format does not accept",
			file: replace(
				"      project: shop",
				"      project: shop\n      theme: dark",
			),
			dirs: serviceDirs(),
			want: []string{
				"archdescribe.yaml:19: outputs[0].options.theme is not accepted by c4; accepted options: project",
			},
		},
		{
			name: "an option the format requires",
			file: replace("    options:\n      project: shop\n", ""),
			dirs: serviceDirs(),
			want: []string{
				"archdescribe.yaml:15: outputs[0].options.project is required by c4",
			},
		},
		{
			name: "an unknown language",
			file: replace(
				"language: python\n  - name: billing",
				"language: cobol\n  - name: billing",
			),
			dirs: serviceDirs(),
			want: []string{
				`archdescribe.yaml:6: services[0].language "cobol" is not a known language; known languages: python`,
			},
		},
		{
			name: "a duplicate service name",
			file: replace("name: billing", "name: orders-api"),
			dirs: serviceDirs(),
			want: []string{
				`archdescribe.yaml:7: services[1].name "orders-api" is already used by services[0].name`,
			},
		},
		{
			name: "a service root that does not exist",
			file: replace("root: services/billing", "root: services/biling"),
			dirs: serviceDirs(),
			want: []string{
				`archdescribe.yaml:8: services[1].root "services/biling" does not exist (did you mean "services/billing"?)`,
			},
		},
		{
			name: "a service root inside another service root",
			file: replace(
				"root: services/billing",
				"root: services/orders-api/billing",
			),
			dirs: []string{"services/orders-api/billing"},
			want: []string{
				`archdescribe.yaml:8: services[1].root "services/orders-api/billing" overlaps services[0].root "services/orders-api": a service root must not be inside another`,
			},
		},
		{
			name: "an output directory inside a service root",
			file: replace(
				"dir: architecture/generated",
				"dir: services/billing/diagrams",
			),
			dirs: serviceDirs(),
			want: []string{
				`archdescribe.yaml:16: outputs[0].dir "services/billing/diagrams" is inside services[1].root "services/billing", which is read by extract`,
			},
		},
		{
			name: "an invalid glob",
			file: replace(`"**/migrations/**"`, `"[a-"`),
			dirs: serviceDirs(),
			want: []string{
				`archdescribe.yaml:21: ignore[0] "[a-" is not a valid glob`,
			},
		},
		{
			name: "a detector rule that is not a mapping",
			file: replace("rules: []", "rules:\n    - publish_event"),
			dirs: serviceDirs(),
			want: []string{
				"archdescribe.yaml:27: detectors.rules[0] must be a mapping",
			},
		},
		{
			name: "a rule with an unknown kind and an unknown key",
			file: replace(
				"rules: []",
				"rules:\n    - name: p\n      call: a.b\n      kind: db.nope\n      target: 0\n      colour: red",
			),
			dirs: serviceDirs(),
			want: []string{
				`archdescribe.yaml:29: detectors.rules[0].kind "db.nope" is not an operation kind; known kinds: broker.publish, cache.read`,
				"archdescribe.yaml:31: detectors.rules[0].colour is not a known key; accepted keys: name, call, kind, target, system",
			},
		},
		{
			name: "a rule without a name, a call or a target",
			file: replace("rules: []", "rules:\n    - kind: cache.read"),
			dirs: serviceDirs(),
			want: []string{
				"archdescribe.yaml:27: detectors.rules[0].name is required",
				"archdescribe.yaml:27: detectors.rules[0].call is required",
				"archdescribe.yaml:27: detectors.rules[0].target is required",
			},
		},
		{
			name: "a rule target that is neither a position nor a keyword",
			file: replace(
				"rules: []",
				"rules:\n    - name: p\n      call: a.b\n      kind: cache.read\n      target: -1",
			),
			dirs: serviceDirs(),
			want: []string{
				"archdescribe.yaml:30: detectors.rules[0].target must be the position of the argument (0, 1, ...) or the name of a keyword argument",
			},
		},
		{
			name: "two rules with the same name",
			file: replace(
				"rules: []",
				"rules:\n    - {name: p, call: a.b, kind: cache.read, target: 0}\n    - {name: p, call: a.c, kind: cache.read, target: key}",
			),
			dirs: serviceDirs(),
			want: []string{
				`archdescribe.yaml:28: detectors.rules[1].name "p" is already used by detectors.rules[0].name`,
			},
		},
		{
			name: "a detector switched off that does not exist",
			file: replace("rules: []", "disable: [fastapi, flask]"),
			dirs: serviceDirs(),
			want: []string{
				`archdescribe.yaml:26: detectors.disable[1] "flask" is not a built-in detector; built-in detectors: fastapi, strawberry`,
			},
		},
		{
			name: "an unresolved value that is neither warn nor error",
			file: replace("unresolved: warn", "unresolved: ignore"),
			dirs: serviceDirs(),
			want: []string{
				`archdescribe.yaml:23: unresolved "ignore" is not accepted; accepted values: warn, error`,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := problems(t, tc.file, tc.dirs...)

			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf(
					"problems =\n%s\nwant\n%s",
					strings.Join(got, "\n"),
					strings.Join(tc.want, "\n"),
				)
			}
		})
	}
}

func TestLoadRejectsAServiceRootThatIsAFile(t *testing.T) {
	path := workspace(t, validFile, "services/orders-api", "services")
	if err := os.WriteFile(
		filepath.Join(filepath.Dir(path), "services/billing"),
		nil,
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	_, err := config.Load(path, known())

	want := `archdescribe.yaml:8: services[1].root "services/billing" is not a directory`
	if err == nil ||
		!strings.HasSuffix(strings.Split(err.Error(), "\n")[0], want) {
		t.Errorf("error = %v, want one ending with %q", err, want)
	}
}

func TestLoadRejectsOutputDirectoriesThatOverlap(t *testing.T) {
	file := replace(
		"ignore:",
		"  - format: c4\n    dir: architecture/generated/deeper\n    options:\n      project: other\n\nignore:",
	)

	got := problems(t, file, serviceDirs()...)

	want := `archdescribe.yaml:21: outputs[1].dir "architecture/generated/deeper" overlaps outputs[0].dir "architecture/generated": outputs must not share a directory`
	if len(got) != 1 || got[0] != want {
		t.Errorf("problems = %q, want [%q]", got, want)
	}
}

func TestLoadAcceptsAnOutputDirectoryThatDoesNotExistYet(
	t *testing.T,
) {
	path := workspace(t, validFile, serviceDirs()...)

	_, err := config.Load(path, known())
	if err != nil {
		t.Fatalf("a missing output directory was rejected: %v", err)
	}
}

func TestLoadRejectsAnOutputDirectoryThatIsAFile(t *testing.T) {
	path := workspace(t, validFile, append(serviceDirs(), "architecture")...)
	if err := os.WriteFile(
		filepath.Join(filepath.Dir(path), "architecture/generated"),
		nil,
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	_, err := config.Load(path, known())

	want := `archdescribe.yaml:16: outputs[0].dir "architecture/generated" is not a directory`
	if err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("error = %v, want one ending with %q", err, want)
	}
}

func TestLoadReportsEveryProblemInOneRun(t *testing.T) {
	file := replace("version: 1", "version: 3")
	file = strings.Replace(file, "format: c4", "format: c5", 1)
	file = strings.Replace(file, "unresolved: warn", "unresolved: fatal", 1)

	got := problems(t, file, serviceDirs()...)

	want := []string{
		"archdescribe.yaml:1: version 3 is not supported; supported versions: 1",
		`archdescribe.yaml:15: outputs[0].format "c5" is not a known format; known formats: c4`,
		`archdescribe.yaml:23: unresolved "fatal" is not accepted; accepted values: warn, error`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf(
			"problems =\n%s\nwant\n%s",
			strings.Join(got, "\n"),
			strings.Join(want, "\n"),
		)
	}
}

func TestLoadReportsAnEmptyFile(t *testing.T) {
	got := problems(t, "")

	if len(got) != 1 || got[0] != "archdescribe.yaml:1: the file is empty" {
		t.Errorf("problems = %q", got)
	}
}

func TestLoadAppliesTheDefaultOfEveryOptionalSetting(t *testing.T) {
	minimal := `version: 1

services:
  - name: orders-api
    root: services/orders-api
    language: python

extraction:
  dir: .archdescribe/extracted

outputs:
  - format: c4
    dir: architecture/generated
    options:
      project: shop
`

	cfg, err := config.Load(workspace(t, minimal, serviceDirs()...), known())
	if err != nil {
		t.Fatal(err)
	}

	if len(cfg.Ignore) != 0 {
		t.Errorf("Ignore = %q, want none", cfg.Ignore)
	}

	if cfg.FailOnUnresolved {
		t.Error("FailOnUnresolved = true, want false (unresolved: warn)")
	}

	if len(cfg.Detectors.Rules) != 0 || len(cfg.Detectors.Disable) != 0 {
		t.Errorf("Detectors = %+v, want none", cfg.Detectors)
	}

	if cfg.ResolveDepth != config.DefaultResolveDepth {
		t.Errorf(
			"ResolveDepth = %d, want %d",
			cfg.ResolveDepth,
			config.DefaultResolveDepth,
		)
	}
}
