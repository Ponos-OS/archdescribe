package check_test

import (
	"slices"
	"testing"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe/internal/check"
	"github.com/kasir-barati/archdescribe/internal/model"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func publishing(queue string) model.Operation {
	return model.Operation{
		Kind:     model.BrokerPublish,
		Target:   queue,
		System:   "RabbitMQ",
		Location: model.Location{File: "src/queues.py", Line: 12},
	}
}

func consuming(queue string) model.EntryPoint {
	return model.EntryPoint{
		ID:       "CONSUME " + queue,
		Kind:     model.Message,
		Method:   "CONSUME",
		Path:     queue,
		Location: model.Location{File: "src/consumers.py", Line: 8},
	}
}

func messages(result []check.Finding) []string {
	found := make([]string, len(result))
	for i, finding := range result {
		found[i] = finding.Message
	}

	return found
}

func assertMessages(t *testing.T, got []check.Finding, want ...string) {
	t.Helper()

	if !slices.Equal(messages(got), want) {
		t.Errorf("messages = %q, want %q", messages(got), want)
	}
}

func TestAQueueWithAOneLetterTypoIsReportedOnBothSidesWithASuggestion(
	t *testing.T,
) {
	services := []model.Service{{
		Name:        "orders-api",
		EntryPoints: []model.EntryPoint{consuming("ResearchRequest")},
		Flows: []model.Flow{{
			EntryPoint: "POST /orders",
			Operations: []model.Operation{publishing("ResearchRequests")},
		}},
	}}

	result := check.Run(check.Input{Services: services})

	assertMessages(
		t,
		result.Errors,
		`queue "ResearchRequests" is published by the flow POST /orders and nothing consumes it; did you mean "ResearchRequest"?`,
		`queue "ResearchRequest" is consumed by the entry point CONSUME ResearchRequest and nothing publishes it; did you mean "ResearchRequests"?`,
	)

	if got := result.Errors[0]; got.File != "src/queues.py" || got.Line != 12 ||
		got.Service != "orders-api" {
		t.Errorf("finding = %+v, want the publish at src/queues.py:12", got)
	}
}

func TestAQueueFarFromEveryOtherNameGetsNoSuggestion(t *testing.T) {
	services := []model.Service{{
		Name:        "orders-api",
		EntryPoints: []model.EntryPoint{consuming("Invoices")},
		Flows: []model.Flow{{
			EntryPoint: "POST /orders",
			Operations: []model.Operation{publishing("ResearchRequests")},
		}},
	}}

	assertMessages(
		t,
		check.Run(check.Input{Services: services}).Errors,
		`queue "ResearchRequests" is published by the flow POST /orders and nothing consumes it`,
		`queue "Invoices" is consumed by the entry point CONSUME Invoices and nothing publishes it`,
	)
}

func TestTwoQueuesThatDifferOnlyInCaseAreTwoQueues(t *testing.T) {
	services := []model.Service{{
		Name:        "orders-api",
		EntryPoints: []model.EntryPoint{consuming("orders")},
		Flows: []model.Flow{{
			EntryPoint: "POST /orders",
			Operations: []model.Operation{publishing("Orders")},
		}},
	}}

	got := check.Run(check.Input{Services: services}).Errors

	if len(got) != 2 {
		t.Fatalf("errors = %q, want the two queues reported", messages(got))
	}
}

func TestAPublishedQueueAConsumerAnywhereHasIsNotReported(t *testing.T) {
	services := []model.Service{
		{
			Name: "orders-api",
			Flows: []model.Flow{{
				EntryPoint: "POST /orders",
				Operations: []model.Operation{publishing("OrderPlaced")},
			}},
		},
		{
			Name:        "billing",
			EntryPoints: []model.EntryPoint{consuming("OrderPlaced")},
		},
	}

	if got := check.Run(check.Input{Services: services}).Errors; len(got) != 0 {
		t.Errorf("errors = %q, want none", messages(got))
	}
}

func TestAQueueThatStillHasAParameterInItIsNotMatched(t *testing.T) {
	services := []model.Service{{
		Name: "orders-api",
		Flows: []model.Flow{{
			EntryPoint: "POST /orders",
			Operations: []model.Operation{publishing("{queue}")},
		}},
	}}

	if got := check.Run(check.Input{Services: services}).Errors; len(got) != 0 {
		t.Errorf("errors = %q, want none", messages(got))
	}
}

func TestACallToARouteTheNamedServiceLacksIsReportedWithASuggestion(
	t *testing.T,
) {
	call := model.Operation{
		Kind:     model.HTTPCall,
		Target:   "POST /invoice",
		System:   "billing",
		Location: model.Location{File: "src/clients.py", Line: 9},
	}
	services := []model.Service{
		{
			Name: "orders-api",
			Flows: []model.Flow{{
				EntryPoint: "POST /orders", Operations: []model.Operation{call},
			}},
		},
		{
			Name: "billing",
			EntryPoints: []model.EntryPoint{
				{ID: "POST /invoices", Kind: model.HTTP},
			},
		},
	}

	assertMessages(
		t,
		check.Run(check.Input{Services: services}).Errors,
		`"POST /invoice" is called in the flow POST /orders but billing has no such entry point; did you mean "POST /invoices"?`,
	)
}

func TestACallToASystemThatIsNotAConfiguredServiceIsLeftAlone(t *testing.T) {
	services := []model.Service{{
		Name: "orders-api",
		Flows: []model.Flow{{
			EntryPoint: "POST /orders",
			Operations: []model.Operation{{
				Kind: model.HTTPCall, Target: "POST /charges", System: "Stripe",
			}},
		}},
	}}

	if got := check.Run(check.Input{Services: services}).Errors; len(got) != 0 {
		t.Errorf("errors = %q, want none", messages(got))
	}
}

func TestACallIntoAWatchedPackageIsAnErrorNamingTheFlow(t *testing.T) {
	services := []model.Service{{
		Name: "orders-api",
		Flows: []model.Flow{{
			EntryPoint: "GET /profile",
			Watched: []model.Watched{{
				Callee:   "session.execute",
				Package:  "sqlalchemy",
				Location: model.Location{File: "src/repo.py", Line: 21},
			}},
		}},
	}}

	got := check.Run(check.Input{Services: services}).Errors

	assertMessages(
		t,
		got,
		"session.execute calls into sqlalchemy, which is watched, and no does or ignore comment covers it (flow GET /profile)",
	)

	if got[0].File != "src/repo.py" || got[0].Line != 21 {
		t.Errorf("finding = %+v, want src/repo.py:21", got[0])
	}
}

func TestUnresolvedCallsAreWarningsUnlessTheConfigurationSaysError(
	t *testing.T,
) {
	services := []model.Service{{
		Name: "orders-api",
		Flows: []model.Flow{{
			EntryPoint: "GET /profile",
			Unresolved: []model.Unresolved{{
				Reason:   "self._broker.publish: _broker has no known type",
				Location: model.Location{File: "src/service.py", Line: 30},
			}},
		}},
	}}

	warned := check.Run(check.Input{Services: services})
	if len(warned.Errors) != 0 || len(warned.Warnings) != 1 {
		t.Errorf("warn: %+v, want one warning and no error", warned)
	}

	failed := check.Run(check.Input{
		Services: services, UnresolvedIsError: true,
	})
	if len(failed.Errors) != 1 || len(failed.Warnings) != 0 {
		t.Errorf("error: %+v, want one error and no warning", failed)
	}
}

func operationVia(system, file string, line int) model.Operation {
	return model.Operation{
		Kind:     model.HTTPCall,
		Target:   "GET /listings",
		System:   system,
		Location: model.Location{File: file, Line: line},
	}
}

func TestASystemWrittenInSeveralWaysIsWarnedAboutWithTheFirstSpellingShown(
	t *testing.T,
) {
	services := []model.Service{{
		Name: "scraper",
		Flows: []model.Flow{
			{
				EntryPoint: "RUN b",
				Operations: []model.Operation{
					operationVia("IMMOWELT", "src/b.py", 9),
					operationVia("Immowelt", "src/b.py", 12),
				},
			},
			{
				EntryPoint: "RUN a",
				Operations: []model.Operation{
					operationVia("immowelt", "src/a.py", 3),
				},
			},
		},
	}}

	got := check.Run(check.Input{Services: services}).Warnings

	assertMessages(
		t,
		got,
		`the system "immowelt" is also written "IMMOWELT" (src/b.py:9), "Immowelt" (src/b.py:12); unify the spelling`,
	)

	if got[0].File != "src/a.py" || got[0].Line != 3 {
		t.Errorf("finding = %+v, want the first spelling at src/a.py:3", got[0])
	}
}

func TestASystemWrittenOneWayEverywhereIsNotWarnedAbout(t *testing.T) {
	services := []model.Service{{
		Name: "scraper",
		Flows: []model.Flow{{
			EntryPoint: "RUN a",
			Operations: []model.Operation{
				operationVia("Immowelt", "src/a.py", 3),
				operationVia("Immowelt", "src/a.py", 5),
			},
		}},
	}}

	if got := check.Run(
		check.Input{Services: services},
	).Warnings; len(
		got,
	) != 0 {
		t.Errorf("warnings = %q, want none", messages(got))
	}
}
