package flow_test

import (
	"fmt"
	"slices"
	"testing"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe/internal/comments"
	"github.com/kasir-barati/archdescribe/internal/flow"
	"github.com/kasir-barati/archdescribe/internal/lang/python"
	"github.com/kasir-barati/archdescribe/internal/model"
	"github.com/kasir-barati/archdescribe/internal/resolve"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// build reads python sources as extract does and walks their entry points.
func build(t *testing.T, depth int, sources map[string]string) []model.Flow {
	t.Helper()

	return buildWatching(t, depth, nil, sources)
}

func buildWatching(
	t *testing.T,
	depth int,
	watch []string,
	sources map[string]string,
) []model.Flow {
	t.Helper()

	parser := python.New()
	input := flow.Input{Depth: depth, Watch: watch}

	for _, path := range sortedKeys(sources) {
		file, err := parser.Parse(path, []byte(sources[path]))
		if err != nil {
			t.Fatal(err)
		}

		declared := comments.Read(file)
		if len(declared.Problems) != 0 {
			t.Fatalf("%s: %+v", path, declared.Problems)
		}

		input.Files = append(input.Files, file)
		input.Comments = append(input.Comments, declared.Comments...)
		input.Operations = append(input.Operations, declared.Operations...)
		input.EntryPoints = append(input.EntryPoints, declared.EntryPoints...)
	}

	input.Resolver = resolve.New(input.Files, 8, parser)

	return flow.Build(input)
}

func sortedKeys(sources map[string]string) []string {
	keys := make([]string, 0, len(sources))
	for key := range sources {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	return keys
}

func operations(found model.Flow) []string {
	lines := make([]string, len(found.Operations))

	for i, operation := range found.Operations {
		lines[i] = fmt.Sprintf("%s %s", operation.Kind, operation.Target)
		if operation.When != "" {
			lines[i] += " when " + operation.When
		}
	}

	return lines
}

func reasons(found model.Flow) []string {
	lines := make([]string, len(found.Unresolved))
	for i, unresolved := range found.Unresolved {
		lines[i] = unresolved.Reason
	}

	return lines
}

func only(t *testing.T, flows []model.Flow) model.Flow {
	t.Helper()

	if len(flows) != 1 {
		t.Fatalf("got %d flows, want 1: %+v", len(flows), flows)
	}

	return flows[0]
}

func assertEqual(t *testing.T, name string, got, want []string) {
	t.Helper()

	if !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", name, got, want)
	}
}

const wrapperSource = `class RedisCache:
    # <archdescribe:does cache.read="{key}" via="Redis" />
    async def get(self, key):
        pass


class Profiles:
    _cache: RedisCache

    async def show(self, user):
        await self._cache.get("profile:42")
        await self._cache.get(f"profile:{user}")
        await self._cache.get(compute())


# <archdescribe:entry http="GET /profile" />
async def profile(profiles: Profiles):
    await profiles.show("7")
`

func TestAWrapperShowsTheValueEachCallerGivesInTheOrderOfTheCalls(
	t *testing.T,
) {
	found := only(t, build(t, 0, map[string]string{"shop.py": wrapperSource}))

	assertEqual(t, "operations", operations(found), []string{
		"cache.read profile:42",
		"cache.read profile:7",
		"cache.read {key}",
	})
}

func TestAComputedValueIsListedAsUnresolvedWithItsReason(t *testing.T) {
	found := only(t, build(t, 0, map[string]string{"shop.py": wrapperSource}))

	want := "the value of {key} is not known: compute() is not a literal or a name"
	if got := reasons(found); !slices.Contains(got, want) {
		t.Errorf("reasons = %q, want one to be %q", got, want)
	}

	for _, unresolved := range found.Unresolved {
		if unresolved.Location != (model.Location{File: "shop.py", Line: 13}) {
			t.Errorf("%q is at %+v, want the call on line 13",
				unresolved.Reason, unresolved.Location)
		}
	}
}

const branchSource = `class Billing:
    # <archdescribe:does http.call="POST /charges" via="Stripe" />
    def charge(self):
        pass


# <archdescribe:entry http="POST /orders" />
def create(billing: Billing, card, paid):
    # <archdescribe:when title="paid by card" />
    if card:
        billing.charge()
    elif paid:
        billing.charge()
    else:
        billing.charge()
`

func TestAnOperationInABranchCarriesTheConditionOrTheWhenTitle(t *testing.T) {
	found := only(t, build(t, 0, map[string]string{"shop.py": branchSource}))

	assertEqual(t, "operations", operations(found), []string{
		"http.call POST /charges when paid by card",
		"http.call POST /charges when paid",
		"http.call POST /charges when else",
	})
}

const cycleSource = `# <archdescribe:entry http="GET /ping" />
def ping():
    # <archdescribe:does db.read="a" via="PostgreSQL" />
    session.execute()
    pong()


def pong():
    ping()
`

func TestACallAlreadyOnThePathIsNotEnteredAgain(t *testing.T) {
	found := only(t, build(t, 0, map[string]string{"shop.py": cycleSource}))

	assertEqual(t, "operations", operations(found), []string{"db.read a"})
}

const deepSource = `# <archdescribe:entry http="GET /deep" />
def first():
    second()


def second():
    third()


def third():
    fourth()


def fourth():
    # <archdescribe:does db.read="deep" via="PostgreSQL" />
    session.execute()
`

func TestTheWalkStopsAtTheDepthLimitAndSaysSo(t *testing.T) {
	found := only(t, build(t, 2, map[string]string{"shop.py": deepSource}))

	assertEqual(t, "operations", operations(found), nil)

	want := []string{
		"the walk stopped before fourth: it is more than 2 calls deep",
	}
	assertEqual(t, "reasons", reasons(found), want)

	whole := only(t, build(t, 0, map[string]string{"shop.py": deepSource}))
	assertEqual(t, "operations", operations(whole), []string{"db.read deep"})
}

const abstractSource = `from abc import ABC, abstractmethod


class Store(ABC):
    @abstractmethod
    def save(self):
        ...


class PgStore(Store):
    def save(self):
        # <archdescribe:does db.insert="orders" via="PostgreSQL" />
        self.session.execute()


class Service:
    store: Store

    def place(self):
        self.store.save()


# <archdescribe:entry http="POST /orders" />
def create(service: Service):
    service.place()
`

func TestAnAbstractMethodReachesItsImplementations(t *testing.T) {
	found := only(t, build(t, 0, map[string]string{"shop.py": abstractSource}))

	assertEqual(
		t,
		"operations",
		operations(found),
		[]string{"db.insert orders"},
	)
}

const ignoredSource = `# <archdescribe:ignore />
def audit():
    # <archdescribe:does db.insert="audit" via="PostgreSQL" />
    session.execute()


def notify():
    # <archdescribe:ignore />
    audit_again()
    # <archdescribe:does cache.write="seen" via="Redis" />
    cache.set()


def audit_again():
    # <archdescribe:does db.insert="audit" via="PostgreSQL" />
    session.execute()


# <archdescribe:entry http="POST /x" />
def handle():
    audit()
    notify()
`

func TestIgnoredCodeIsLeftOutOfTheFlow(t *testing.T) {
	found := only(t, build(t, 0, map[string]string{"shop.py": ignoredSource}))

	assertEqual(
		t,
		"operations",
		operations(found),
		[]string{"cache.write seen"},
	)
}

func TestTheCallsEnteredAreListedWithTheirDepth(t *testing.T) {
	found := only(t, build(t, 0, map[string]string{"shop.py": deepSource}))

	got := make([]string, len(found.Calls))
	for i, call := range found.Calls {
		got[i] = fmt.Sprintf("%d %s", call.Depth, call.Callee)
	}

	assertEqual(t, "calls", got, []string{"1 second", "2 third", "3 fourth"})
}

func TestLinkTiesAPublishToItsConsumerAndACallToItsRoute(t *testing.T) {
	services := []model.Service{
		{
			Name: "orders-api",
			Flows: []model.Flow{{
				EntryPoint: "POST /orders",
				Operations: []model.Operation{
					{Kind: model.BrokerPublish, Target: "OrderPlaced"},
					{Kind: model.BrokerPublish, Target: "Typo"},
					{
						Kind:   model.HTTPCall,
						Target: "POST /invoices",
						System: " Billing ",
					},
					{
						Kind:   model.HTTPCall,
						Target: "POST /refunds",
						System: "billing",
					},
					{Kind: model.DBRead, Target: "orders"},
				},
			}},
		},
		{
			Name: "billing",
			EntryPoints: []model.EntryPoint{
				{
					ID:   "CONSUME OrderPlaced",
					Kind: model.Message,
					Path: "OrderPlaced",
				},
				{ID: "POST /invoices", Kind: model.HTTP},
			},
		},
	}

	flow.Link(services)

	got := make([]string, 0, 5)

	for _, operation := range services[0].Flows[0].Operations {
		link := "-"
		if operation.Link != nil {
			link = operation.Link.Service + " " + operation.Link.EntryPoint
		}

		got = append(got, link)
	}

	assertEqual(t, "links", got, []string{
		"billing CONSUME OrderPlaced",
		"-",
		"billing POST /invoices",
		"-",
		"-",
	})
}

const watchedSource = `from redis.asyncio import Redis
from sqlalchemy.ext.asyncio import AsyncSession
import httpx


class Repo:
    session: AsyncSession
    cache: Redis

    def covered(self):
        # <archdescribe:does db.read="users" via="PostgreSQL" />
        self.session.execute()

    def bare(self):
        self.session.execute()
        self.cache.get("a")
        httpx.get("https://example.com")
        len("a")

    # <archdescribe:ignore />
    def skipped(self):
        self.session.execute()


# <archdescribe:entry http="GET /users" />
def users(repo: Repo):
    repo.covered()
    repo.bare()
    repo.skipped()
`

func TestACallIntoAWatchedPackageNoCommentCoversIsListedWithItsPackage(
	t *testing.T,
) {
	found := only(t, buildWatching(
		t, 0, []string{"sqlalchemy", "redis"},
		map[string]string{"shop.py": watchedSource},
	))

	got := make([]string, len(found.Watched))
	for i, watched := range found.Watched {
		got[i] = fmt.Sprintf(
			"%s %s %d",
			watched.Package,
			watched.Callee,
			watched.Location.Line,
		)
	}

	assertEqual(t, "watched", got, []string{
		"sqlalchemy self.session.execute 15",
		"redis self.cache.get 16",
	})
	assertEqual(t, "operations", operations(found), []string{"db.read users"})
}

func TestNothingIsWatchedWhenTheConfigurationNamesNoPackage(t *testing.T) {
	found := only(t, build(t, 0, map[string]string{"shop.py": watchedSource}))

	if len(found.Watched) != 0 {
		t.Errorf("watched = %+v, want none", found.Watched)
	}
}

func TestBuiltinsAndOutsideCallsAreNotListedAsUnresolved(t *testing.T) {
	found := only(t, buildWatching(
		t, 0, []string{"sqlalchemy"},
		map[string]string{"shop.py": watchedSource},
	))

	assertEqual(t, "reasons", reasons(found), nil)
}

const orchestratorSource = `from sqlalchemy.ext.asyncio import AsyncSession


class Nests:
    session: AsyncSession

    # <archdescribe:does db.read="nest_members" via="PostgreSQL" />
    def role_in(self):
        self.session.execute()

    # <archdescribe:does db.insert="tasks" via="PostgreSQL" />
    def create_task(self):
        self.role_in()
        self.session.add()
        self.session.flush()


# <archdescribe:entry http="POST /tasks" />
def handle(nests: Nests):
    nests.create_task()
`

func TestAFunctionACommentDeclaresStillFollowsItsCallsIntoTheProject(
	t *testing.T,
) {
	found := only(t, buildWatching(
		t, 0, []string{"sqlalchemy"},
		map[string]string{"shop.py": orchestratorSource},
	))

	assertEqual(t, "operations", operations(found), []string{
		"db.insert tasks",
		"db.read nest_members",
	})

	if len(found.Watched) != 0 {
		t.Errorf(
			"watched = %+v, want none: the comments cover both bodies",
			found.Watched,
		)
	}
}

const routeSource = `class Persistor:
    # <archdescribe:does http.call="GET /profiles/{profile_id}" via="persistor" />
    def get_profile(self, profile_id):
        pass


# <archdescribe:entry http="GET /profiles/{profile_id}" />
def show(persistor: Persistor, profile_id):
    persistor.get_profile(profile_id)
`

func TestARouteTemplateInAnHTTPCallKeepsItsBraces(t *testing.T) {
	found := only(t, build(t, 0, map[string]string{"shop.py": routeSource}))

	assertEqual(t, "operations", operations(found), []string{
		"http.call GET /profiles/{profile_id}",
	})
	assertEqual(t, "reasons", reasons(found), nil)
}
