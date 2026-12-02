package fastapi_test

import (
	"reflect"
	"strings"
	"testing"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe/internal/detect"
	"github.com/kasir-barati/archdescribe/internal/detect/fastapi"
	"github.com/kasir-barati/archdescribe/internal/lang/python"
	"github.com/kasir-barati/archdescribe/internal/model"
	"github.com/kasir-barati/archdescribe/internal/resolve"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func detectIn(t *testing.T, sources map[string]string) detect.Result {
	t.Helper()

	parser := python.New()
	files := make([]model.SourceFile, 0, len(sources))

	for path, source := range sources {
		file, err := parser.Parse(path, []byte(source))
		if err != nil {
			t.Fatal(err)
		}

		files = append(files, file)
	}

	return fastapi.New().EntryPoints(detect.Input{
		Service:  "orders-api",
		Files:    files,
		Resolver: resolve.New(files, 8, parser),
	})
}

func ids(result detect.Result) []string {
	found := make([]string, len(result.EntryPoints))
	for i, entry := range result.EntryPoints {
		found[i] = entry.ID
	}

	return found
}

func TestRoutesOfRoutersGetTheirPrefixesAndTheIncludePrefix(t *testing.T) {
	result := detectIn(t, map[string]string{
		"orders/router.py": `from fastapi import APIRouter

router = APIRouter(prefix="/orders")


@router.post("/", status_code=201)
async def create_order():
    """Places an order.

    Longer text.
    """


@router.get("/{order_id}", summary="Fetch one order")
async def get_order(order_id: str):
    pass
`,
		"main.py": `from fastapi import FastAPI
from orders.router import router as orders

app = FastAPI()
app.include_router(orders, prefix="/v1")


@app.get("/health")
def health():
    pass
`,
	})

	want := []string{
		"GET /health",
		"POST /v1/orders/",
		"GET /v1/orders/{order_id}",
	}

	if got := ids(result); !reflect.DeepEqual(got, want) {
		t.Errorf("entry points = %v, want %v", got, want)
	}

	create := result.EntryPoints[1]
	if create.Handler != "create_order" ||
		create.Summary != "Places an order." ||
		create.Method != "POST" ||
		create.Kind != model.HTTP ||
		create.Location.File != "orders/router.py" ||
		create.Location.Line != 7 {
		t.Errorf("create = %+v", create)
	}

	if got := result.EntryPoints[2].Summary; got != "Fetch one order" {
		t.Errorf("summary = %q, want the summary keyword", got)
	}
}

func TestRoutersIncludedInALoopAndAppsBuiltInAFunctionAreFound(t *testing.T) {
	result := detectIn(t, map[string]string{
		"users/api.py": "from fastapi import APIRouter\n\nrouter = APIRouter()\n\n\n@router.get(\"/users\")\ndef list_users():\n    pass\n",
		"runs/api.py":  "from fastapi import APIRouter\n\nrouter = APIRouter(prefix=\"/runs\")\n\n\n@router.delete(\"/{run_id}\")\ndef stop_run():\n    pass\n",
		"app.py": `from fastapi import Depends, FastAPI
from runs.api import router as runs
from users.api import router as users


def create_app() -> FastAPI:
    app = FastAPI()
    for router in (users, runs):
        app.include_router(router, dependencies=[Depends(login)])

    @app.get("/health")
    def health():
        pass

    return app
`,
		"main.py": "from .app import create_app\n\napp = create_app()\n\n\n@app.get(\"/version\")\ndef version():\n    pass\n",
	})

	want := []string{
		"GET /health", "DELETE /runs/{run_id}", "GET /users", "GET /version",
	}

	if got := ids(result); !reflect.DeepEqual(got, want) {
		t.Errorf("entry points = %v, want %v", got, want)
	}
}

func TestRoutesFollowConstantsAndSkipWhatIsNotAnApp(t *testing.T) {
	result := detectIn(t, map[string]string{
		"paths.py": "BASE = \"/orders\"\nHIDDEN = False\n",
		"api.py": `from fastapi import APIRouter, FastAPI
from paths import BASE
import flask

router = APIRouter(prefix=BASE)
app = FastAPI()
app.include_router(router)
other = flask.Flask()


@router.get("/ping", include_in_schema=False)
def ping():
    pass


@other.get("/flask")
def flask_view():
    pass


@router.get(settings.path)
def computed():
    pass
`,
	})

	if got, want := ids(
		result,
	), []string{
		"GET /orders/ping",
	}; !reflect.DeepEqual(
		got,
		want,
	) {
		t.Errorf("entry points = %v, want %v", got, want)
	}

	if !result.EntryPoints[0].Hidden {
		t.Error("a route with include_in_schema=False must be hidden")
	}

	reasons := make([]string, len(result.Unresolved))
	for i, unresolved := range result.Unresolved {
		reasons[i] = unresolved.Reason
	}

	joined := strings.Join(reasons, "\n")
	for _, want := range []string{"other is not created by FastAPI() or APIRouter()", "path settings.path"} {
		if !strings.Contains(joined, want) {
			t.Errorf("unresolved %q does not mention %q", joined, want)
		}
	}
}

func TestARouterThatIsNeverIncludedHasNoEntryPoints(t *testing.T) {
	result := detectIn(t, map[string]string{
		"api.py": "from fastapi import APIRouter\n\nrouter = APIRouter()\n\n\n@router.get(\"/x\")\ndef x():\n    pass\n",
	})

	if len(result.EntryPoints) != 0 {
		t.Errorf("entry points = %v, want none", ids(result))
	}
}

func TestIncludeCyclesEndAndAnUnreadablePrefixIsReported(t *testing.T) {
	result := detectIn(t, map[string]string{
		"api.py": `from fastapi import APIRouter, FastAPI

app = FastAPI()
a = APIRouter(prefix="/a")
b = APIRouter(prefix=compute())
app.include_router(a)
a.include_router(b)
b.include_router(a)


@b.get("/x")
def x():
    pass
`,
	})

	if got, want := ids(
		result,
	), []string{
		"GET /a/x",
	}; !reflect.DeepEqual(
		got,
		want,
	) {
		t.Errorf("entry points = %v, want %v", got, want)
	}

	if len(result.Unresolved) != 1 ||
		!strings.Contains(result.Unresolved[0].Reason, "prefix compute()") {
		t.Errorf(
			"unresolved = %+v, want the prefix reported",
			result.Unresolved,
		)
	}
}
