package detect_test

import (
	"reflect"
	"strings"
	"testing"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe/internal/detect"
	"github.com/kasir-barati/archdescribe/internal/lang/python"
	"github.com/kasir-barati/archdescribe/internal/model"
	"github.com/kasir-barati/archdescribe/internal/resolve"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

type stub struct{ name, language string }

func (s stub) Name() string                         { return s.name }
func (s stub) Language() string                     { return s.language }
func (stub) EntryPoints(detect.Input) detect.Result { return detect.Result{} }

func names(detectors []detect.Detector) []string {
	found := make([]string, len(detectors))
	for i, detector := range detectors {
		found[i] = detector.Name()
	}

	return found
}

func TestRegistryListsByLanguageThenNameAndFiltersByLanguageAndSwitches(
	t *testing.T,
) {
	registry := detect.NewRegistry(
		stub{"strawberry", "python"},
		stub{"express", "typescript"},
		stub{"fastapi", "python"},
	)

	if got, want := names(registry.All()), []string{
		"fastapi", "strawberry", "express",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("All = %v, want %v", got, want)
	}

	if got, want := registry.Names(), []string{
		"express", "fastapi", "strawberry",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("Names = %v, want %v", got, want)
	}

	if got, want := names(registry.For("python", []string{"strawberry"})),
		[]string{"fastapi"}; !reflect.DeepEqual(got, want) {
		t.Errorf("For python without strawberry = %v, want %v", got, want)
	}
}

const wrappers = `import redis.asyncio as redis
from .queues import Publisher


QUEUE = "orders"
publisher = Publisher()


async def create(session, client):
    publisher.send(QUEUE, {})
    publisher.send(name, {})
    await client.get("k")
    other()
    redis.Redis.get("user:1")
    redis.Redis.get(key="user:2")
    redis.Redis.get()
`

func operations(t *testing.T, rules []detect.Rule) detect.Result {
	t.Helper()

	parser := python.New()
	sources := map[string]string{
		"shop/__init__.py": "",
		"shop/queues.py":   "class Publisher:\n    def send(self, queue, body):\n        pass\n",
		"shop/orders.py":   wrappers,
	}

	files := make([]model.SourceFile, 0, len(sources))

	for path, source := range sources {
		file, err := parser.Parse(path, []byte(source))
		if err != nil {
			t.Fatal(err)
		}

		files = append(files, file)
	}

	return detect.Operations(rules, detect.Input{
		Service:  "orders-api",
		Files:    files,
		Resolver: resolve.New(files, 8, parser),
	})
}

func TestARuleMakesAProjectWrapperAnOperationWithoutCode(t *testing.T) {
	result := operations(t, []detect.Rule{{
		Name:   "publisher",
		Call:   "shop.queues.Publisher.send",
		Kind:   model.BrokerPublish,
		Index:  0,
		System: "RabbitMQ",
	}})

	got := make([]string, len(result.Operations))
	for i, operation := range result.Operations {
		got[i] = string(operation.Kind) + " " + operation.Target + " " +
			operation.System + " " + string(operation.Origin)
	}

	want := []string{"broker.publish orders RabbitMQ detected"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("operations = %v, want %v", got, want)
	}

	reasons := make([]string, len(result.Unresolved))
	for i, unresolved := range result.Unresolved {
		reasons[i] = unresolved.Reason
	}

	if len(reasons) != 1 ||
		!strings.Contains(
			reasons[0],
			"rule publisher: the target of shop.queues.Publisher.send is not known: name is not defined",
		) {
		t.Errorf("unresolved = %q, want the unknown name reported", reasons)
	}
}

func TestARuleCanNameALibraryFunctionAndTakeAKeywordArgument(t *testing.T) {
	result := operations(t, []detect.Rule{{
		Name:    "cache-read",
		Call:    "redis.asyncio.Redis.get",
		Kind:    model.CacheRead,
		Keyword: "key",
	}})

	if len(result.Operations) != 1 || result.Operations[0].Target != "user:2" ||
		result.Operations[0].Location.Line != 15 {
		t.Errorf(
			"operations = %+v, want the keyword call on line 15",
			result.Operations,
		)
	}

	if len(result.Unresolved) != 2 {
		t.Errorf(
			"unresolved = %+v, want the two calls without the keyword",
			result.Unresolved,
		)
	}
}
