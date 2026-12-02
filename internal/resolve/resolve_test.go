package resolve_test

import (
	"slices"
	"strings"
	"testing"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe/internal/lang/python"
	"github.com/kasir-barati/archdescribe/internal/model"
	"github.com/kasir-barati/archdescribe/internal/resolve"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

type project struct {
	t        *testing.T
	files    map[string]model.SourceFile
	resolver *resolve.Resolver
}

func newProject(t *testing.T, depth int, sources map[string]string) project {
	t.Helper()

	files := make(map[string]model.SourceFile, len(sources))
	list := make([]model.SourceFile, 0, len(sources))

	for path, source := range sources {
		file, err := python.New().Parse(path, []byte(source))
		if err != nil {
			t.Fatal(err)
		}

		files[path] = file
		list = append(list, file)
	}

	return project{
		t:        t,
		files:    files,
		resolver: resolve.New(list, depth, python.New()),
	}
}

// call resolves the first call to callee found in the file at path.
func (p project) call(path, callee string) resolve.Resolution {
	p.t.Helper()

	for _, call := range p.files[path].Calls {
		if call.Callee == callee {
			return p.resolver.Call(path, call)
		}
	}

	p.t.Fatalf("%s has no call to %s", path, callee)

	return resolve.Resolution{}
}

func symbols(targets []resolve.Target) []string {
	names := make([]string, len(targets))
	for i, target := range targets {
		names[i] = target.File + ":" + target.Symbol
	}

	return names
}

func (p project) assertCall(path, callee string, want ...string) {
	p.t.Helper()

	got := p.call(path, callee)
	if !slices.Equal(symbols(got.Targets), want) {
		p.t.Errorf(
			"%s in %s resolves to %v (%q), want %v",
			callee, path, symbols(got.Targets), got.Reason, want,
		)
	}
}

func (p project) assertUnresolved(path, callee, reason string) {
	p.t.Helper()

	got := p.call(path, callee)
	if got.Resolved() || !strings.Contains(got.Reason, reason) {
		p.t.Errorf(
			"%s in %s = %v (%q), want unresolved with %q",
			callee, path, symbols(got.Targets), got.Reason, reason,
		)
	}
}

func TestCallsResolveThroughImportsAliasesAndReExports(t *testing.T) {
	p := newProject(t, 8, map[string]string{
		"app/__init__.py":     "",
		"app/util.py":         "def slugify(text):\n    pass\n",
		"app/repo.py":         "class OrdersRepo:\n    def add(self):\n        pass\n",
		"app/pkg/__init__.py": "from ..repo import OrdersRepo\n",
		"app/orders.py": `import app.util as u
from . import util
from .pkg import OrdersRepo as Repo
from .repo import *
import sqlalchemy
from fastapi import APIRouter


def local():
    pass


def create():
    u.slugify("a")
    util.slugify("a")
    Repo()
    Repo.add(None)
    OrdersRepo.add(None)
    local()
    sqlalchemy.select()
    APIRouter()
    undefined_name()
    handlers[0]()
`,
	})

	p.assertCall("app/orders.py", "u.slugify", "app/util.py:slugify")
	p.assertCall("app/orders.py", "util.slugify", "app/util.py:slugify")
	p.assertCall("app/orders.py", "Repo", "app/repo.py:OrdersRepo")
	p.assertCall("app/orders.py", "Repo.add", "app/repo.py:OrdersRepo.add")
	p.assertCall(
		"app/orders.py",
		"OrdersRepo.add",
		"app/repo.py:OrdersRepo.add",
	)
	p.assertCall("app/orders.py", "local", "app/orders.py:local")
	p.assertUnresolved(
		"app/orders.py", "sqlalchemy.select",
		"imported from outside the project: sqlalchemy",
	)
	p.assertUnresolved(
		"app/orders.py", "APIRouter",
		"imported from outside the project: fastapi",
	)
	p.assertUnresolved(
		"app/orders.py", "undefined_name",
		"undefined_name is not defined in app/orders.py",
	)
	p.assertUnresolved(
		"app/orders.py",
		"handlers[0]",
		"not a plain dotted name",
	)
}

func TestCallsResolveInASourceRootLayout(t *testing.T) {
	p := newProject(t, 8, map[string]string{
		"src/shop/__init__.py": "",
		"src/shop/pay.py":      "def charge():\n    pass\n",
		"src/shop/cart.py":     "from shop.pay import charge\n\n\ndef checkout():\n    charge()\n",
	})

	p.assertCall("src/shop/cart.py", "charge", "src/shop/pay.py:charge")
}

func TestACallThroughAnAbstractBaseReachesTheImplementations(t *testing.T) {
	p := newProject(t, 8, map[string]string{
		"brokers.py": `from abc import ABC, abstractmethod


class Broker(ABC):
    @abstractmethod
    def publish(self, queue, body):
        ...

    def close(self):
        pass


class RabbitMqBroker(Broker):
    def publish(self, queue, body):
        self.close()


class FastRabbitMqBroker(RabbitMqBroker):
    def publish(self, queue, body):
        pass


class InMemoryBroker(Broker):
    def publish(self, queue, body):
        pass

    def close(self):
        pass


class Orphan(ABC):
    @abstractmethod
    def run(self):
        ...


class Sender:
    def send(self):
        Broker.publish(self, "orders", "{}")
        Orphan.run(self)
`,
	})

	p.assertCall(
		"brokers.py", "Broker.publish",
		"brokers.py:FastRabbitMqBroker.publish",
		"brokers.py:InMemoryBroker.publish",
		"brokers.py:RabbitMqBroker.publish",
	)
	p.assertUnresolved(
		"brokers.py", "Orphan.run",
		"Orphan.run is abstract and no class in the project implements it",
	)
	p.assertCall(
		"brokers.py", "self.close",
		"brokers.py:Broker.close",
		"brokers.py:InMemoryBroker.close",
	)
}

func TestACallOnSelfFindsTheMethodOnABaseClass(t *testing.T) {
	p := newProject(t, 8, map[string]string{
		"base.py": "class Base:\n    def helper(self):\n        pass\n",
		"child.py": `from .base import Base


class Child(Base):
    def run(self):
        self.helper()
        self.broker.publish()
        self.missing()
`,
	})

	p.assertCall("child.py", "self.helper", "base.py:Base.helper")
	p.assertUnresolved(
		"child.py", "self.broker.publish",
		"Child has no broker, and neither has a base class in the project",
	)
	p.assertUnresolved("child.py", "self.missing", "Child has no missing")
}

func TestValuesFollowConstantsAndClassAttributesAndReportTheRest(t *testing.T) {
	p := newProject(t, 8, map[string]string{
		"config.py": `QUEUE = "orders"
ALIAS = QUEUE
settings = load()
TOPIC = settings.topic
LIMIT = 1 + 2
TWICE = "a"
TWICE = "b"
RETRIES = 3


class Names:
    REFUNDS = "refunds"
`,
		"sender.py": `from .config import QUEUE, ALIAS, TOPIC, TWICE, RETRIES, LIMIT, Names
from . import config


class Base:
    PREFIX = "base"


class Sender(Base):
    OWN = "own"

    def go(self):
        pass
`,
	})

	cases := []struct {
		in     string
		expr   string
		want   string
		reason string
	}{
		{"", `"orders"`, "orders", ""},
		{"", "42", "42", ""},
		{"", "QUEUE", "orders", ""},
		{"", "ALIAS", "orders", ""},
		{"", "RETRIES", "3", ""},
		{"", "Names.REFUNDS", "refunds", ""},
		{"", "config.QUEUE", "orders", ""},
		{"Sender.go", "self.OWN", "own", ""},
		{"Sender.go", "self.PREFIX", "base", ""},
		{
			"",
			"TOPIC",
			"",
			"topic is an attribute of settings, a value whose type is not known",
		},
		{"", "LIMIT", "", "1 + 2, which is computed or read at run time"},
		{"", "TWICE", "", "TWICE is assigned more than once"},
		{"", `f"{QUEUE}.x"`, "", `is not a literal or a name`},
		{"", "settings.queue", "", "settings is not defined in sender.py"},
		{"", "TOPIC.name", "", "a value whose type is not known"},
		{"", "Names", "", "Names is not a constant"},
	}

	for _, tc := range cases {
		t.Run(tc.expr, func(t *testing.T) {
			got := p.resolver.Value("sender.py", tc.in, tc.expr)

			if got.Text != tc.want ||
				!strings.Contains(got.Reason, tc.reason) ||
				got.Resolved() != (tc.reason == "") {
				t.Errorf(
					"Value(%q) = %q (%q), want %q (%q)",
					tc.expr, got.Text, got.Reason, tc.want, tc.reason,
				)
			}
		})
	}
}

func TestImportCyclesTerminateWithAReason(t *testing.T) {
	p := newProject(t, 8, map[string]string{
		"a.py": "from .b import X\n",
		"b.py": "from .a import X\n",
		"c.py": "from .a import X\n\n\ndef run():\n    X()\n",
		"loop.py": `class A(B):
    pass


class B(A):
    pass


def run():
    A.missing()
`,
	})

	p.assertUnresolved("c.py", "X", "(resolve.depth)")
	p.assertUnresolved("loop.py", "A.missing", "has no missing")
}

func TestTheDepthLimitStopsALongChainOfConstants(t *testing.T) {
	sources := map[string]string{
		"chain.py": "C0 = \"end\"\nC1 = C0\nC2 = C1\nC3 = C2\nC4 = C3\n",
	}

	shallow := newProject(t, 3, sources).resolver.Value("chain.py", "", "C4")
	if shallow.Resolved() ||
		!strings.Contains(shallow.Reason, "(resolve.depth)") {
		t.Errorf(
			"depth 3 gave %q (%q), want a depth reason",
			shallow.Text,
			shallow.Reason,
		)
	}

	deep := newProject(t, 8, sources).resolver.Value("chain.py", "", "C4")
	if deep.Text != "end" {
		t.Errorf("depth 8 gave %q (%q), want end", deep.Text, deep.Reason)
	}
}

func TestReferenceTellsProjectNamesFromExternalOnes(t *testing.T) {
	p := newProject(t, 8, map[string]string{
		"src/shop/__init__.py": "",
		"src/shop/api.py":      "from fastapi import APIRouter as Router\nimport fastapi\nfrom fastapi import routing\n\nrouter = Router()\n\n\ndef make():\n    pass\n",
		"src/shop/app.py":      "from .api import router, make\nfrom .api import fastapi as fa\n\nsub = router\n",
	})

	cases := []struct {
		path, expr string
		kind       resolve.ReferenceKind
		want       string
	}{
		{"src/shop/api.py", "Router", resolve.External, "fastapi.APIRouter"},
		{
			"src/shop/api.py",
			"fastapi.FastAPI",
			resolve.External,
			"fastapi.FastAPI",
		},
		{
			"src/shop/api.py",
			"routing.APIRouter",
			resolve.External,
			"fastapi.routing.APIRouter",
		},
		{
			"src/shop/api.py",
			"router",
			resolve.ProjectVariable,
			"src/shop/api.py:router",
		},
		{
			"src/shop/app.py",
			"router",
			resolve.ProjectVariable,
			"src/shop/api.py:router",
		},
		{
			"src/shop/app.py",
			"make",
			resolve.ProjectSymbol,
			"src/shop/api.py:make",
		},
		{"src/shop/app.py", "fa.FastAPI", resolve.External, "fastapi.FastAPI"},
		{"src/shop/app.py", "missing", resolve.Unknown, ""},
		{"src/shop/app.py", "make()", resolve.Unknown, ""},
	}

	for _, tc := range cases {
		got := p.resolver.Reference(tc.path, "", tc.expr)

		name := got.External
		if got.Kind == resolve.ProjectSymbol ||
			got.Kind == resolve.ProjectVariable {
			name = got.Target.File + ":" + got.Target.Symbol
		}

		if got.Kind != tc.kind || name != tc.want {
			t.Errorf(
				"Reference(%s in %s) = kind %d, %q (%q), want kind %d, %q",
				tc.expr, tc.path, got.Kind, name, got.Reason, tc.kind, tc.want,
			)
		}
	}
}

func TestAVariableAssignedFromAClassBindsToThatClass(t *testing.T) {
	p := newProject(t, 8, map[string]string{
		"queues.py": "class Publisher:\n    def send(self, queue):\n        pass\n\n\nclass Other:\n    pass\n",
		"app.py": `from .queues import Publisher, Other

publisher = Publisher()
twice = Publisher()
twice = Other()
unknown = build()


def handle():
    local = Publisher()
    local.send("a")
    publisher.send("b")
    twice.send("c")
    unknown.send("d")


class Service:
    queue = Publisher()

    def run(self):
        self.queue.send("e")
`,
	})

	p.assertCall("app.py", "local.send", "queues.py:Publisher.send")
	p.assertCall("app.py", "publisher.send", "queues.py:Publisher.send")
	p.assertUnresolved(
		"app.py",
		"twice.send",
		"a value whose type is not known",
	)
	p.assertUnresolved(
		"app.py",
		"unknown.send",
		"a value whose type is not known",
	)
	p.assertCall("app.py", "self.queue.send", "queues.py:Publisher.send")

	got := p.resolver.Value("app.py", "handle", "local")
	if got.Resolved() ||
		!strings.Contains(got.Reason, "variable of a function") {
		t.Errorf("Value(local) = %q (%q), want a reason", got.Text, got.Reason)
	}
}

func TestAVariableDefinedFromItselfTerminates(t *testing.T) {
	p := newProject(t, 8, map[string]string{
		"loop.py": "def run(session):\n    session = session.begin()\n    session.commit()\n    a = b.start()\n    b = a.start()\n    a.go()\n",
	})

	p.assertUnresolved("loop.py", "session.commit", "")
	p.assertUnresolved("loop.py", "a.go", "")
}

func TestAMemberAClassInheritsFromAnOutsideBaseIsOutsideToo(t *testing.T) {
	p := newProject(t, 8, map[string]string{
		"src/shop/__init__.py": "",
		"src/shop/models.py":   "from pydantic import BaseModel\n\n\nclass Profile(BaseModel):\n    name: str\n",
		"src/shop/service.py":  "from .models import Profile\n\n\ndef change(profile: Profile):\n    profile.model_copy()\n    profile.missing_member()\n",
	})

	got := p.resolver.Reference(
		"src/shop/service.py",
		"change",
		"profile.model_copy",
	)
	if got.Kind != resolve.External ||
		got.External != "pydantic.BaseModel.model_copy" {
		t.Errorf("model_copy = %+v, want pydantic.BaseModel.model_copy", got)
	}
}

func TestAParameterTypedByAnAliasOfAnAnnotatedTypeReachesTheClass(
	t *testing.T,
) {
	p := newProject(t, 8, map[string]string{
		"src/shop/__init__.py": "",
		"src/shop/deps.py":     "from typing import Annotated\n\nfrom fastapi import Depends\n\n\nclass Broker:\n    def publish(self):\n        pass\n\n\nclass Services:\n    broker: Broker\n\n\ndef get_services():\n    pass\n\n\nDeps = Annotated[Services, Depends(get_services)]\n",
		"src/shop/router.py":   "from .deps import Deps\n\n\ndef start(services: Deps):\n    services.broker.publish()\n",
	})

	p.assertCall(
		"src/shop/router.py",
		"services.broker.publish",
		"src/shop/deps.py:Broker.publish",
	)
}
