package c4_test

import (
	"slices"
	"testing"

	"github.com/kasir-barati/archdescribe/internal/emit/c4"
	"github.com/kasir-barati/archdescribe/internal/model"
)

func TestBuildViewsListsTheCallerThenEachOperationInCallOrder(t *testing.T) {
	extracted := model.Extracted{Services: []model.Service{{
		Name: "orders-api",
		EntryPoints: []model.EntryPoint{
			{
				ID:      "POST /orders",
				Method:  "POST",
				Path:    "/orders",
				Summary: "Place an order",
			},
		},
		Operations: []model.Operation{
			{
				EntryPoint: "POST /orders",
				Kind:       model.DBInsert,
				Target:     "orders",
				System:     "PostgreSQL",
			},
			{
				EntryPoint: "GET /orders",
				Kind:       model.DBRead,
				Target:     "orders",
				System:     "PostgreSQL",
			},
			{
				EntryPoint: "POST /orders",
				Kind:       model.BrokerConsume,
				Target:     "Refunds",
				System:     "RabbitMQ",
			},
		},
	}}}

	got := c4.BuildViews(extracted)

	want := []c4.View{{
		ID:          "orders_api_post_orders",
		Title:       "POST /orders",
		Description: "Place an order",
		Steps: []c4.Step{
			{From: "caller", To: "orders_api", Label: "POST /orders"},
			{From: "orders_api", To: "postgresql", Label: "INSERT orders"},
			{From: "rabbitmq", To: "orders_api", Label: "CONSUME Refunds"},
		},
	}}
	if len(got) != 1 || !slices.Equal(got[0].Steps, want[0].Steps) ||
		got[0].ID != want[0].ID || got[0].Title != want[0].Title ||
		got[0].Description != want[0].Description {
		t.Errorf("views = %+v, want %+v", got, want)
	}
}

func TestRenderViewsWritesTheLikeC4Syntax(t *testing.T) {
	views := []c4.View{
		{
			ID:    "orders_api_get_orders",
			Title: `GET "orders"`,
			Steps: []c4.Step{
				{From: "caller", To: "orders_api", Label: "GET /orders"},
			},
		},
	}

	got := c4.RenderViews(views)

	want := `
views {

  dynamic view orders_api_get_orders {
    title "GET 'orders'"
    caller -> orders_api "GET /orders"
  }
}
`
	if got != want {
		t.Errorf("views =\n%s\nwant\n%s", got, want)
	}
}
