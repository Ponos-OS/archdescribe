package python_test

import (
	"reflect"
	"testing"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe/internal/lang/python"
	"github.com/kasir-barati/archdescribe/internal/model"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func parse(t *testing.T, source string) model.SourceFile {
	t.Helper()

	file, err := python.New().Parse("src/routes.py", []byte(source))
	if err != nil {
		t.Fatal(err)
	}

	return file
}

func TestParseReadsClassesFunctionsAndMethodsWithTheirQualifiedNames(
	t *testing.T,
) {
	source := `class OrderRepository(Repository, metaclass=Meta):
    def add(self, order):
        def audit():
            pass

    async def remove(self, order_id):
        pass


def create_order():
    pass
`

	file := parse(t, source)

	got := make([]model.Symbol, len(file.Symbols))
	for i, symbol := range file.Symbols {
		got[i] = model.Symbol{
			Kind: symbol.Kind, Name: symbol.Name, Qualified: symbol.Qualified,
			Line: symbol.Line, Async: symbol.Async, Bases: symbol.Bases,
		}
	}

	want := []model.Symbol{
		{
			Kind:      model.Class,
			Name:      "OrderRepository",
			Qualified: "OrderRepository",
			Line:      1,
			Bases:     []string{"Repository"},
		},
		{
			Kind:      model.Method,
			Name:      "add",
			Qualified: "OrderRepository.add",
			Line:      2,
		},
		{
			Kind:      model.Function,
			Name:      "audit",
			Qualified: "OrderRepository.add.audit",
			Line:      3,
		},
		{
			Kind:      model.Method,
			Name:      "remove",
			Qualified: "OrderRepository.remove",
			Line:      6,
			Async:     true,
		},
		{
			Kind:      model.Function,
			Name:      "create_order",
			Qualified: "create_order",
			Line:      10,
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("symbols =\n%+v\nwant\n%+v", got, want)
	}
}

func TestParseReadsDecoratorsWithTheirArgumentsOnTheSymbolBelow(t *testing.T) {
	source := `@router.post("/orders", response_model=Order, status_code=201)
@audited
async def create_order(order: OrderIn, db=Depends(get_db)) -> Order:
    pass
`

	file := parse(t, source)

	want := []model.Decorator{
		{
			Name: "router.post",
			Arguments: []model.Argument{
				{Value: `"/orders"`},
				{Name: "response_model", Value: "Order"},
				{Name: "status_code", Value: "201"},
			},
			Line: 1,
		},
		{Name: "audited", Line: 2},
	}
	if file.Symbols[0].Line != 3 ||
		!reflect.DeepEqual(file.Symbols[0].Decorators, want) {
		t.Errorf(
			"symbol = %+v, want line 3 with decorators %+v",
			file.Symbols[0],
			want,
		)
	}
}

func TestParseReadsEveryKindOfImport(t *testing.T) {
	source := `import os, sys as system
from orders.models import Order as Row, Customer
from . import utils
from ..shared import *
`

	file := parse(t, source)

	want := []model.Import{
		{Module: "os", Line: 1},
		{Module: "sys", Alias: "system", Line: 1},
		{
			Module: "orders.models",
			Line:   2,
			Names: []model.ImportedName{
				{Name: "Order", Alias: "Row"},
				{Name: "Customer"},
			},
		},
		{Module: ".", Line: 3, Names: []model.ImportedName{{Name: "utils"}}},
		{Module: "..shared", Line: 4, Wildcard: true},
	}
	if !reflect.DeepEqual(file.Imports, want) {
		t.Errorf("imports =\n%+v\nwant\n%+v", file.Imports, want)
	}
}

func TestParseReadsCallsWithTheirArgumentsAndTheSymbolTheyAreIn(t *testing.T) {
	source := `broker.connect()


class OrderService:
    async def place(self, order):
        await self.broker.publish("OrderPlaced", payload, *extra, **options)
        Order(name=order.name)
`

	file := parse(t, source)

	want := []model.Call{
		{Callee: "broker.connect", Line: 1},
		{
			Callee: "self.broker.publish",
			In:     "OrderService.place",
			Line:   6,
			Arguments: []model.Argument{
				{Value: `"OrderPlaced"`},
				{Value: "payload"},
				{Name: "*", Value: "extra"},
				{Name: "**", Value: "options"},
			},
		},
		{
			Callee: "Order", In: "OrderService.place", Line: 7,
			Arguments: []model.Argument{{Name: "name", Value: "order.name"}},
		},
	}
	if !reflect.DeepEqual(file.Calls, want) {
		t.Errorf("calls =\n%+v\nwant\n%+v", file.Calls, want)
	}
}

func TestParseReadsCallsNestedInArgumentsDefaultsAndDecorators(t *testing.T) {
	source := `@router.get("/orders", dependencies=[Depends(authenticate)])
def list_orders(db=Depends(get_db)):
    return db.query(Order).filter(Order.open).all()
`

	file := parse(t, source)

	got := make([]string, len(file.Calls))
	for i, call := range file.Calls {
		got[i] = call.In + ":" + call.Callee
	}

	want := []string{
		":Depends",
		"list_orders:Depends",
		"list_orders:db.query(Order).filter(Order.open).all",
		"list_orders:db.query(Order).filter",
		"list_orders:db.query",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
}

func TestParseReadsEveryComment(t *testing.T) {
	source := `# <archdescribe:flow title="Place an order">
# Creates the order and returns **immediately**.
# </archdescribe:flow>
def create_order():
    publish()  # fire and forget
`

	file := parse(t, source)

	want := []model.RawComment{
		{
			Text:    `# <archdescribe:flow title="Place an order">`,
			Content: `<archdescribe:flow title="Place an order">`,
			Line:    1,
		},
		{
			Text:    "# Creates the order and returns **immediately**.",
			Content: "Creates the order and returns **immediately**.",
			Line:    2,
		},
		{
			Text:    "# </archdescribe:flow>",
			Content: "</archdescribe:flow>",
			Line:    3,
		},
		{Text: "# fire and forget", Content: "fire and forget", Line: 5},
	}
	if !reflect.DeepEqual(file.Comments, want) {
		t.Errorf("comments =\n%+v\nwant\n%+v", file.Comments, want)
	}
}

func TestParseReportsASyntaxErrorAndStillReadsTheRestOfTheFile(t *testing.T) {
	source := `import os


def broken(:
    pass


def fine():
    publish("OrderPlaced")
`

	file := parse(t, source)

	if len(file.SyntaxErrors) == 0 || file.SyntaxErrors[0].Line != 4 {
		t.Errorf("syntax errors = %+v, want one on line 4", file.SyntaxErrors)
	}

	if len(file.Imports) != 1 || file.Imports[0].Module != "os" {
		t.Errorf("imports = %+v", file.Imports)
	}

	if len(file.Calls) == 0 ||
		file.Calls[len(file.Calls)-1].Callee != "publish" {
		t.Errorf("calls = %+v, want the one after the error", file.Calls)
	}
}

func TestParseOfAnEmptyFileHasNothingInIt(t *testing.T) {
	file := parse(t, "")

	if len(
		file.Symbols,
	)+len(
		file.Imports,
	)+len(
		file.Calls,
	)+len(
		file.Comments,
	)+len(
		file.SyntaxErrors,
	) != 0 {
		t.Errorf("file = %+v", file)
	}
}

func TestParseCutsAnArgumentLongerThanTheLimit(t *testing.T) {
	value := make([]byte, 2000)
	for i := range value {
		value[i] = 'x'
	}

	file := parse(t, `record("`+string(value)+`")`)

	got := file.Calls[0].Arguments[0].Value
	if len(got) > 520 || got[len(got)-len("…"):] != "…" {
		t.Errorf(
			"argument has %d bytes and ends with %q",
			len(got),
			got[len(got)-3:],
		)
	}
}

func TestParseReadsConstantsAndKeepsOnlyPlainValuesOfFunctions(t *testing.T) {
	source := `ORDERS = "orders"
RETRIES: int = 3
ALIAS = names.ORDERS
TOPIC = f"{prefix}.orders"
QUEUE = settings.queue_name()
BYTES = b"orders"
TRIPLE = """a b"""
local = "not recorded"


class Queues:
    REFUNDS = 'refunds'

    def run(self):
        inside = "not recorded"
`

	file := parse(t, source)

	want := []model.Constant{
		{
			Name:      "ORDERS",
			Qualified: "ORDERS",
			Kind:      model.StringValue,
			Value:     "orders",
			Line:      1,
		},
		{
			Name:      "RETRIES",
			Qualified: "RETRIES",
			Kind:      model.NumberValue,
			Value:     "3",
			Line:      2,
		},
		{
			Name:      "ALIAS",
			Qualified: "ALIAS",
			Kind:      model.NameValue,
			Value:     "names.ORDERS",
			Line:      3,
		},
		{
			Name:      "TOPIC",
			Qualified: "TOPIC",
			Kind:      model.ExpressionValue,
			Value:     `f"{prefix}.orders"`,
			Line:      4,
		},
		{
			Name:      "QUEUE",
			Qualified: "QUEUE",
			Kind:      model.ExpressionValue,
			Value:     "settings.queue_name()",
			Line:      5,
		},
		{
			Name:      "BYTES",
			Qualified: "BYTES",
			Kind:      model.ExpressionValue,
			Value:     `b"orders"`,
			Line:      6,
		},
		{
			Name:      "TRIPLE",
			Qualified: "TRIPLE",
			Kind:      model.StringValue,
			Value:     "a b",
			Line:      7,
		},
		{
			Name:      "local",
			Qualified: "local",
			Kind:      model.StringValue,
			Value:     "not recorded",
			Line:      8,
		},
		{
			Name:      "REFUNDS",
			Qualified: "Queues.REFUNDS",
			Kind:      model.StringValue,
			Value:     "refunds",
			Line:      12,
		},
		{
			Name:      "inside",
			Qualified: "Queues.run.inside",
			Kind:      model.StringValue,
			Value:     "not recorded",
			Line:      15,
		},
	}

	if !reflect.DeepEqual(file.Constants, want) {
		t.Errorf("constants =\n%+v\nwant\n%+v", file.Constants, want)
	}
}

func TestParseStillReadsTheCallsOnTheRightOfAnAssignment(t *testing.T) {
	file := parse(t, "client = connect(url)\n")

	if len(file.Calls) != 1 || file.Calls[0].Callee != "connect" {
		t.Errorf("calls = %+v, want one call to connect", file.Calls)
	}
}

func TestModuleNamesAreThePathAndTheNameBelowTheSourceRoot(t *testing.T) {
	paths := []string{
		"src/shop/__init__.py",
		"src/shop/pay.py",
		"src/shop/sub/__init__.py",
		"src/shop/sub/tax.py",
		"scripts/seed.py",
	}

	got := python.New().ModuleNames(paths)

	want := map[string][]string{
		"src/shop/__init__.py":     {"src.shop", "shop"},
		"src/shop/pay.py":          {"src.shop.pay", "shop.pay"},
		"src/shop/sub/__init__.py": {"src.shop.sub", "shop.sub"},
		"src/shop/sub/tax.py":      {"src.shop.sub.tax", "shop.sub.tax"},
		"scripts/seed.py":          {"scripts.seed", "seed"},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("module names = %v, want %v", got, want)
	}
}

func TestQualifyTurnsRelativeImportsIntoFullModuleNames(t *testing.T) {
	cases := []struct {
		file, module, want string
		ok                 bool
	}{
		{"app/orders.py", "app.util", "app.util", true},
		{"app/orders.py", ".util", "app.util", true},
		{"app/orders.py", ".", "app", true},
		{"app/orders.py", "..shared", "shared", true},
		{"app/orders.py", "...shared", "", false},
		{"app/__init__.py", ".util", "app.util", true},
		{"app/pkg/__init__.py", "..repo", "app.repo", true},
		{"main.py", ".config", "config", true},
		{"main.py", ".", "", true},
	}

	for _, tc := range cases {
		got, ok := python.New().Qualify(tc.file, tc.module)
		if got != tc.want || ok != tc.ok {
			t.Errorf(
				"Qualify(%q, %q) = %q, %v, want %q, %v",
				tc.file, tc.module, got, ok, tc.want, tc.ok,
			)
		}
	}
}

func TestLiteralReadsPlainStringsAndNumbersOnly(t *testing.T) {
	cases := map[string]string{
		`"orders"`: "orders",
		`'orders'`: "orders",
		"42":       "42",
	}

	for expr, want := range cases {
		if got, ok := python.New().Literal(expr); !ok || got != want {
			t.Errorf("Literal(%s) = %q, %v, want %q", expr, got, ok, want)
		}
	}

	for _, expr := range []string{`f"a"`, `b"a"`, `"a" "b"`, `"a"+x`, "x", "1.5", ""} {
		if got, ok := python.New().Literal(expr); ok {
			t.Errorf("Literal(%s) = %q, want it rejected", expr, got)
		}
	}
}

func TestAbstractIsAnAbstractMethodOrAProtocolMethod(t *testing.T) {
	parser := python.New()
	abstract := model.Symbol{
		Decorators: []model.Decorator{{Name: "abc.abstractmethod"}},
	}
	plain := model.Symbol{}
	protocol := model.Symbol{Bases: []string{"typing.Protocol"}}
	regular := model.Symbol{Bases: []string{"Base"}}

	if !parser.Abstract(abstract, regular) || parser.Abstract(plain, regular) ||
		!parser.Abstract(plain, protocol) {
		t.Error(
			"Abstract does not tell abstract methods and Protocol methods apart",
		)
	}
}

func TestParseRemembersWhatACallIsAssignedTo(t *testing.T) {
	source := `router = APIRouter(prefix="/orders")


def make():
    app = FastAPI()
    other = wrap(Inner())
    return app
`

	file := parse(t, source)

	got := map[string]string{}
	for _, call := range file.Calls {
		got[call.Callee+"@"+call.In] = call.AssignedTo
	}

	want := map[string]string{
		"APIRouter@":   "router",
		"FastAPI@make": "app",
		"wrap@make":    "other",
		"Inner@make":   "",
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("assigned = %v, want %v", got, want)
	}
}

func TestParseReadsReturnTypesAndDocstrings(t *testing.T) {
	source := `def make() -> FastAPI:
    """Builds the app.

    Longer text.
    """
    return FastAPI()


class Orders:
    'Orders live here.'

    def plain(self):
        pass
`

	file := parse(t, source)

	if got := file.Symbols[0]; got.Returns != "FastAPI" ||
		got.Doc != "Builds the app.\n\n    Longer text.\n    " {
		t.Errorf("make = returns %q, doc %q", got.Returns, got.Doc)
	}

	if got := file.Symbols[1]; got.Doc != "Orders live here." ||
		got.Returns != "" {
		t.Errorf("Orders = returns %q, doc %q", got.Returns, got.Doc)
	}

	if got := file.Symbols[2]; got.Doc != "" {
		t.Errorf("plain doc = %q, want none", got.Doc)
	}
}

func TestParseReadsParametersWithTheirTypes(t *testing.T) {
	file := parse(
		t,
		"def f(self, a, b: int, c: str = \"x\", *args, d=1, **kw) -> int:\n    pass\n",
	)

	want := []model.Parameter{
		{Name: "self"},
		{Name: "a"},
		{Name: "b", Annotation: "int"},
		{Name: "c", Annotation: "str"},
		{Name: "d"},
	}

	if got := file.Symbols[0].Parameters; !reflect.DeepEqual(got, want) {
		t.Errorf("parameters = %+v, want %+v", got, want)
	}
}

func TestParseReadsTheFieldsOfAClass(t *testing.T) {
	source := `class Broker:
    queue: str
    retries: int = 3

    def __init__(self, url, channel: Channel):
        self._url = url
        self._channel: Channel = channel
        self._connection: Connection
        local = 1
`

	want := []model.Attribute{
		{Name: "queue", In: "Broker", Annotation: "str", Line: 2},
		{Name: "retries", In: "Broker", Annotation: "int", Value: "3", Line: 3},
		{Name: "_url", In: "Broker.__init__", Value: "url", Line: 6},
		{
			Name:       "_channel",
			In:         "Broker.__init__",
			Annotation: "Channel",
			Value:      "channel",
			Line:       7,
		},
		{
			Name:       "_connection",
			In:         "Broker.__init__",
			Annotation: "Connection",
			Line:       8,
		},
	}

	if got := parse(t, source).Attributes; !reflect.DeepEqual(got, want) {
		t.Errorf("attributes = %+v, want %+v", got, want)
	}
}

func TestParseReadsTheContentOfACommentWithoutItsMarker(t *testing.T) {
	file := parse(
		t,
		"# <archdescribe:step title=\"a\">  \n#   indented\n#\n##two\nx = 1  # trailing   \n",
	)

	got := make([]string, len(file.Comments))
	for i, comment := range file.Comments {
		got[i] = comment.Content
	}

	want := []string{
		`<archdescribe:step title="a">`,
		"  indented",
		"",
		"#two",
		"trailing",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("contents = %q, want %q", got, want)
	}
}

func TestParseReadsWhereASymbolEnds(t *testing.T) {
	file := parse(
		t,
		"class A:\n    def f(self):\n        pass\n\n    def g(self):\n        pass\n",
	)

	got := make([][2]int, len(file.Symbols))
	for i, symbol := range file.Symbols {
		got[i] = [2]int{symbol.Line, symbol.EndLine}
	}

	want := [][2]int{{1, 6}, {2, 3}, {5, 6}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
}

func TestParseRemembersAwaitedAndWithCallsAssignedToANameToo(t *testing.T) {
	source := `async def f():
    a = await first()
    async with second() as b:
        pass
    with third(1) as c, fourth() as d:
        pass
`

	got := map[string]string{}
	for _, call := range parse(t, source).Calls {
		got[call.Callee] = call.AssignedTo
	}

	want := map[string]string{
		"first": "a", "second": "b", "third": "c", "fourth": "d",
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("assigned = %v, want %v", got, want)
	}
}

func TestPatternReadsFormattedStringsOnly(t *testing.T) {
	cases := map[string]string{
		`f"userinfo:{user.id}"`:  "userinfo:{user.id}",
		`f'{a!r:>5}-{b}'`:        "{a}-{b}",
		`rf"{x}{{literal}}"`:     "{x}{literal}",
		`F"""{x}"""`:             "{x}",
		`f"no fields"`:           "no fields",
		`f"{items[0]} {d['k']}"`: "{items[0]} {d['k']}",
	}

	for expr, want := range cases {
		if got, ok := python.New().Pattern(expr); !ok || got != want {
			t.Errorf("Pattern(%s) = %q, %v, want %q", expr, got, ok, want)
		}
	}

	for _, expr := range []string{`PREFIX + "x"`, `"plain"`, `b"{x}"`, `fb"{x}"`, `name`, ""} {
		if got, ok := python.New().Pattern(expr); ok {
			t.Errorf("Pattern(%s) = %q, want it rejected", expr, got)
		}
	}
}

func TestTypeNameAndResultReadWhatAnAnnotationDeclares(t *testing.T) {
	cases := []struct{ annotation, typeName, result string }{
		{"Redis", "Redis", "Redis"},
		{
			"redis.asyncio.Redis | None",
			"redis.asyncio.Redis",
			"redis.asyncio.Redis",
		},
		{"None | Cache", "Cache", "Cache"},
		{`"Cache"`, "Cache", "Cache"},
		{"Optional[Cache]", "Cache", "Cache"},
		{"Annotated[Cache, Depends()]", "Cache", "Cache"},
		{"dict[str, Any]", "dict", "dict"},
		{"AsyncGenerator[RedisCache]", "AsyncGenerator", "RedisCache"},
		{"Iterator[Session, None, None]", "Iterator", "Session"},
		{"Awaitable[Broker]", "Awaitable", "Broker"},
		{"", "", ""},
	}

	for _, tc := range cases {
		parser := python.New()

		if got := parser.TypeName(tc.annotation); got != tc.typeName {
			t.Errorf(
				"TypeName(%q) = %q, want %q",
				tc.annotation,
				got,
				tc.typeName,
			)
		}

		if got := parser.Result(tc.annotation); got != tc.result {
			t.Errorf("Result(%q) = %q, want %q", tc.annotation, got, tc.result)
		}
	}
}

func TestCalleeReadsWhatACallWrittenOutCalls(t *testing.T) {
	parser := python.New()

	if got, ok := parser.Callee(`Orders(a, b=1)`); !ok || got != "Orders" {
		t.Errorf("Callee = %q, %v", got, ok)
	}

	if got, ok := parser.Callee(`a + f(x)`); ok {
		t.Errorf("Callee(a + f(x)) = %q, want it rejected", got)
	}
}
