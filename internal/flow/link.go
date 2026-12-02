package flow

import (
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// Link ties each publish of a queue to the entry point that consumes the
// queue, and each call of a route to the entry point of the service that
// serves it. When several entry points consume one queue, the first in
// service and entry point order is linked.
func Link(services []model.Service) {
	consumers, routes := index(services)

	for s := range services {
		for f := range services[s].Flows {
			operations := services[s].Flows[f].Operations
			for o := range operations {
				operations[o].Link = target(operations[o], consumers, routes)
			}
		}
	}
}

func index(
	services []model.Service,
) (map[string]model.EntryRef, map[string]map[string]model.EntryRef) {
	consumers := map[string]model.EntryRef{}
	routes := map[string]map[string]model.EntryRef{}

	for _, service := range services {
		name := normalized(service.Name)

		for _, entry := range service.EntryPoints {
			ref := model.EntryRef{Service: service.Name, EntryPoint: entry.ID}

			switch entry.Kind {
			case model.Message:
				if _, taken := consumers[entry.Path]; !taken {
					consumers[entry.Path] = ref
				}
			case model.HTTP:
				if routes[name] == nil {
					routes[name] = map[string]model.EntryRef{}
				}

				routes[name][entry.ID] = ref
			case model.Schedule, model.Command:
			}
		}
	}

	return consumers, routes
}

func target(
	operation model.Operation,
	consumers map[string]model.EntryRef,
	routes map[string]map[string]model.EntryRef,
) *model.EntryRef {
	switch operation.Kind {
	case model.BrokerPublish:
		if ref, found := consumers[operation.Target]; found {
			return &ref
		}
	case model.HTTPCall:
		if ref, found := routes[normalized(operation.System)][operation.Target]; found {
			return &ref
		}
	case model.DBRead, model.DBInsert, model.DBUpdate, model.DBDelete,
		model.CacheRead, model.CacheWrite, model.CacheDelete,
		model.CacheInvalidate, model.BrokerConsume:
	}

	return nil
}

func normalized(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}
