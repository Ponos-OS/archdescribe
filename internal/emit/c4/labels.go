package c4

import "github.com/kasir-barati/archdescribe/internal/model"

func verbs() map[model.OperationKind]string {
	return map[model.OperationKind]string{
		model.DBRead:          "SELECT",
		model.DBInsert:        "INSERT",
		model.DBUpdate:        "UPDATE",
		model.DBDelete:        "DELETE",
		model.CacheRead:       "GET",
		model.CacheWrite:      "SET",
		model.CacheDelete:     "DEL",
		model.CacheInvalidate: "INVALIDATE",
		model.BrokerPublish:   "PUBLISH",
		model.BrokerConsume:   "CONSUME",
		model.HTTPCall:        "CALL",
	}
}

func stepLabel(op model.Operation) string {
	verb, ok := verbs()[op.Kind]
	if !ok {
		verb = string(op.Kind)
	}

	label := verb + " " + op.Target
	if op.Origin == model.Declared {
		label += " (declared)"
	}

	return label
}
