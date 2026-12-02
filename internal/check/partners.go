package check

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/kasir-barati/archdescribe/internal/model"
)

// site is a place that publishes or consumes a queue.
type site struct {
	service string
	at      model.Location
	by      string
}

func (s site) finding(message string) Finding {
	return Finding{
		Service: s.service, File: s.at.File, Line: s.at.Line, Message: message,
	}
}

type queueSites map[string][]site

// partners reports what has no counterpart: a queue published and not
// consumed or the reverse, and a call to a route the named service lacks.
func partners(services []model.Service) []Finding {
	published, consumed := queues(services)

	found := alone(published, consumed, "published", "consumes")
	found = append(
		found,
		alone(consumed, published, "consumed", "publishes")...)

	return append(found, routes(services)...)
}

// alone reports the queues of mine that none of the other side's has.
func alone(mine, other queueSites, verb, partner string) []Finding {
	var found []Finding

	for _, queue := range slices.Sorted(maps.Keys(mine)) {
		if _, taken := other[queue]; taken {
			continue
		}

		near := suggestion(queue, slices.Collect(maps.Keys(other)))

		for _, at := range mine[queue] {
			found = append(found, at.finding(fmt.Sprintf(
				"queue %q is %s by %s and nothing %s it%s",
				queue, verb, at.by, partner, near,
			)))
		}
	}

	return found
}

type queueIndex struct {
	published queueSites
	consumed  queueSites
	seen      map[string]bool
}

func (q *queueIndex) add(into queueSites, side, queue string, at site) {
	key := fmt.Sprintf("%s|%s|%s|%v", side, queue, at.service, at.at)
	if q.seen[key] || strings.Contains(queue, "{") {
		return
	}

	q.seen[key] = true
	into[queue] = append(into[queue], at)
}

// queues are the sites that publish and consume each queue, in the order of
// the services and their flows. A queue written with a {parameter} left in it
// is unresolved and is not matched.
func queues(services []model.Service) (queueSites, queueSites) {
	index := &queueIndex{
		published: queueSites{},
		consumed:  queueSites{},
		seen:      map[string]bool{},
	}

	for _, service := range services {
		for _, entry := range service.EntryPoints {
			if entry.Kind == model.Message {
				index.add(index.consumed, "consume", entry.Path, site{
					service: service.Name,
					at:      entry.Location,
					by:      "the entry point " + entry.ID,
				})
			}
		}

		for _, flow := range service.Flows {
			index.flow(service.Name, flow)
		}
	}

	return index.published, index.consumed
}

func (q *queueIndex) flow(service string, flow model.Flow) {
	for _, operation := range flow.Operations {
		at := site{
			service: service,
			at:      operation.Location,
			by:      "the flow " + flow.EntryPoint,
		}

		switch operation.Kind {
		case model.BrokerPublish:
			q.add(q.published, "publish", operation.Target, at)
		case model.BrokerConsume:
			q.add(q.consumed, "consume", operation.Target, at)
		case model.DBRead, model.DBInsert, model.DBUpdate, model.DBDelete,
			model.CacheRead, model.CacheWrite, model.CacheDelete,
			model.CacheInvalidate, model.HTTPCall:
		}
	}
}

// served are the routes each service answers, by the normalized name of the
// service.
func served(services []model.Service) map[string][]string {
	routes := map[string][]string{}

	for _, service := range services {
		name := normalized(service.Name)
		routes[name] = nil

		for _, entry := range service.EntryPoints {
			if entry.Kind == model.HTTP {
				routes[name] = append(routes[name], entry.ID)
			}
		}
	}

	return routes
}

// routes reports each call to a configured service for a route it does not
// serve.
func routes(services []model.Service) []Finding {
	serving := served(services)

	var found []Finding

	for _, service := range services {
		for _, flow := range service.Flows {
			found = append(found, missingRoutes(service, flow, serving)...)
		}
	}

	return slices.Compact(found)
}

func missingRoutes(
	service model.Service,
	flow model.Flow,
	serving map[string][]string,
) []Finding {
	var found []Finding

	for _, operation := range flow.Operations {
		known, configured := serving[normalized(operation.System)]
		if operation.Kind != model.HTTPCall || !configured ||
			slices.Contains(known, operation.Target) {
			continue
		}

		found = append(found, Finding{
			Service: service.Name,
			File:    operation.Location.File,
			Line:    operation.Location.Line,
			Message: fmt.Sprintf(
				"%q is called in the flow %s but %s has no such entry point%s",
				operation.Target, flow.EntryPoint, operation.System,
				suggestion(operation.Target, known),
			),
		})
	}

	return found
}
