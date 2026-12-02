package comments_test

import (
	"reflect"
	"strings"
	"testing"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe/internal/comments"
	"github.com/kasir-barati/archdescribe/internal/lang/python"
	"github.com/kasir-barati/archdescribe/internal/model"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func read(t *testing.T, source string) comments.Declared {
	t.Helper()

	file, err := python.New().Parse("src/cache.py", []byte(source))
	if err != nil {
		t.Fatal(err)
	}

	return comments.Read(file)
}

func problems(declared comments.Declared) []string {
	found := make([]string, len(declared.Problems))
	for i, problem := range declared.Problems {
		found[i] = problem.Message
		_ = problem.Line
	}

	return found
}

func TestADoesAboveAStatementIsAnOperationOfTheFunctionItIsIn(t *testing.T) {
	declared := read(t, `class Orders:
    async def create(self, order):
        # <archdescribe:does db.insert="orders" via=" PostgreSQL "  payload="Order" />
        await self.session.add(order)
`)

	want := []model.Operation{{
		Kind:     model.DBInsert,
		Target:   "orders",
		System:   "PostgreSQL",
		Payload:  "Order",
		Origin:   model.Declared,
		In:       "Orders.create",
		Covers:   model.Span{From: 4, To: 4},
		Location: model.Location{File: "src/cache.py", Line: 3},
	}}

	if len(declared.Problems) != 0 ||
		!reflect.DeepEqual(declared.Operations, want) {
		t.Errorf("operations = %+v, problems = %v, want %+v",
			declared.Operations, problems(declared), want)
	}
}

func TestADoesAboveAFunctionIsAWrapperWhoseTargetNamesItsParameters(
	t *testing.T,
) {
	declared := read(t, `class RedisCache:
    # <archdescribe:does cache.read="userinfo:{key}" via="Redis" />
    async def get(self, key):
        pass

    # <archdescribe:does cache.write="{other}" via="Redis" />
    async def put(self, key):
        pass
`)

	if len(declared.Operations) != 1 {
		t.Fatalf(
			"operations = %+v, want only the valid one",
			declared.Operations,
		)
	}

	got := declared.Operations[0]
	if got.In != "RedisCache.get" || got.Covers.Symbol != "RedisCache.get" ||
		got.Covers.From != 3 || got.Target != "userinfo:{key}" {
		t.Errorf("operation = %+v", got)
	}

	want := []string{"{other} is not a parameter of RedisCache.put"}
	if !reflect.DeepEqual(problems(declared), want) {
		t.Errorf("problems = %v, want %v", problems(declared), want)
	}
}

func TestAnEntryDeclaresWhatStartsAFlowAboveAFunction(t *testing.T) {
	declared := read(
		t,
		`# <archdescribe:entry message="ResearchRequests" title="Research a profile" />
async def handle(request):
    """Handles a request."""


# <archdescribe:entry http="POST /orders" />
def create():
    """Creates an order.

    Longer text.
    """


# <archdescribe:entry schedule="every 5 minutes" />
def sweep():
    pass
`,
	)

	got := make([]string, len(declared.EntryPoints))
	for i, entry := range declared.EntryPoints {
		got[i] = string(entry.Kind) + "|" + entry.ID + "|" + entry.Handler +
			"|" + entry.Summary
	}

	want := []string{
		"message|CONSUME ResearchRequests|handle|Research a profile",
		"http|POST /orders|create|Creates an order.",
		"schedule|SCHEDULE every 5 minutes|sweep|",
	}

	if !reflect.DeepEqual(got, want) || len(declared.Problems) != 0 {
		t.Errorf("entry points = %q, problems = %v, want %q",
			got, problems(declared), want)
	}
}

func TestAPairedTagKeepsTheMarkdownBetweenItsTagsTidied(t *testing.T) {
	declared := read(t, `# <archdescribe:flow title="Start a run">
#
# Creates the run and returns **immediately**.
#
#
# See [[Persistor]].
# </archdescribe:flow>
# <archdescribe:entry http="POST /runs" />
def start():
    pass
`)

	if len(declared.Problems) != 0 {
		t.Fatalf("problems = %v", problems(declared))
	}

	flow := declared.Comments[0]
	wantBody := "Creates the run and returns **immediately**.\n\nSee [[Persistor]]."

	if flow.Tag != "flow" || flow.Body != wantBody ||
		flow.Attributes["title"] != "Start a run" || flow.Covers.Symbol != "start" {
		t.Errorf("flow = %+v", flow)
	}
}

func TestATagClosedAfterCodeCoversTheCodeBetween(t *testing.T) {
	declared := read(t, `def run(broker):
    # <archdescribe:step title="Hand over">
    # Hands the work over.
    first()
    second()
    # </archdescribe:step>
    third()
`)

	if len(declared.Problems) != 0 || len(declared.Comments) != 1 {
		t.Fatalf(
			"comments = %+v, problems = %v",
			declared.Comments,
			problems(declared),
		)
	}

	step := declared.Comments[0]
	if step.Covers != (model.Span{From: 4, To: 5}) ||
		step.Body != "Hands the work over." || step.In != "run" {
		t.Errorf("step = %+v", step)
	}
}

func TestEveryWayACommentCanBeWrongIsReportedWithItsLine(t *testing.T) {
	declared := read(t, `# <archdescribe:nope />
def a():
    pass


# <archdescribe:does db.nope="x" via="y" />
def b():
    pass


# <archdescribe:does db.read="x" />
def c():
    pass


# <archdescribe:does db.read="x" via="" />
def d():
    pass


# <archdescribe:does db.read="x" via="y" colour="red" />
def e():
    pass


# <archdescribe:does db.read="x" db.read="z" via="y" />
def f():
    pass


# <archdescribe:entry message="q" />
x = 1


# <archdescribe:entry />
def g():
    pass


# <archdescribe:entry http="orders" />
def h():
    pass


# <archdescribe:flow title="x" />
x = 2


# <archdescribe:does db.read="x" via="y" />



def i():
    pass


def k():
    # <archdescribe:step title="a">
    pass


def l():
    # </archdescribe:step>
    pass


# <archdescribe:does db.read="x" via="y"
def m():
    pass
`)

	got := problems(declared)
	for _, want := range []string{
		"<archdescribe:nope> is not a tag",
		"does takes exactly one of db.read",
		"does needs via",
		"via is empty",
		"colour is not an attribute of does",
		"db.read is written twice",
		"entry has to be above a function",
		"entry takes exactly one of command, http, message, schedule",
		`http is written "METHOD /path"`,
		"flow has to be above a function",
		"covers no code: nothing follows it",
		"the tag is not closed with >",
	} {
		if !contains(got, want) {
			t.Errorf("problems %q do not include %q", got, want)
		}
	}

	if len(declared.Operations) != 0 || len(declared.EntryPoints) != 0 {
		t.Errorf("a wrong comment declared %+v and %+v",
			declared.Operations, declared.EntryPoints)
	}
}

func contains(messages []string, want string) bool {
	for _, message := range messages {
		if strings.Contains(message, want) {
			return true
		}
	}

	return false
}

func TestATagCanBeWrittenOverSeveralLinesAndAfterOneBlankLine(t *testing.T) {
	declared := read(t, `# <archdescribe:does
#   cache.read="a key"
#   via="Redis"
# />

def get():
    pass
`)

	if len(declared.Problems) != 0 || len(declared.Operations) != 1 ||
		declared.Operations[0].Target != "a key" {
		t.Errorf("operations = %+v, problems = %v",
			declared.Operations, problems(declared))
	}
}

func TestATagThatIsNeverClosedOrClosesNothingOrCrossesAFunctionIsReported(
	t *testing.T,
) {
	cases := map[string]string{
		"<archdescribe:step> is never closed": "def a():\n" +
			"    # <archdescribe:step title=\"x\">\n    pass\n",
		"</archdescribe:step> closes nothing that is open": "def a():\n" +
			"    pass\n    # </archdescribe:step>\n",
		"is closed in another function": "def a():\n" +
			"    # <archdescribe:step title=\"x\">\n    pass\n\n\n" +
			"def b():\n    pass\n    # </archdescribe:step>\n",
	}

	for want, source := range cases {
		declared := read(t, source)

		if !contains(problems(declared), want) || len(declared.Comments) != 0 {
			t.Errorf("problems = %q, comments = %+v, want %q",
				problems(declared), declared.Comments, want)
		}
	}
}

func TestOrdinaryCommentsAreLeftAlone(t *testing.T) {
	declared := read(
		t,
		`# Creates the order, see <archdescribe:nope> in the docs
# nothing here is a tag
def create():
    # explains the next line
    pass
`,
	)

	if len(declared.Comments) != 0 || len(declared.Problems) != 0 {
		t.Errorf(
			"comments = %+v, problems = %v",
			declared.Comments,
			problems(declared),
		)
	}
}
