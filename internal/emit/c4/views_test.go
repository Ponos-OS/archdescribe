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
		Flows: []model.Flow{
			{
				EntryPoint: "GET /orders",
				Operations: []model.Operation{
					{
						Kind:   model.DBRead,
						Target: "orders",
						System: "PostgreSQL",
					},
				},
			},
			{
				EntryPoint: "POST /orders",
				Operations: []model.Operation{
					{
						Kind:   model.DBInsert,
						Target: "orders",
						System: "PostgreSQL",
					},
					{
						Kind:   model.BrokerConsume,
						Target: "Refunds",
						System: "RabbitMQ",
					},
					{
						Kind:   model.BrokerPublish,
						Target: "Receipts",
						System: "RabbitMQ",
						Link: &model.EntryRef{
							Service:    "mailer",
							EntryPoint: "CONSUME Receipts",
						},
					},
				},
			},
		},
	}, {
		Name: "mailer",
		EntryPoints: []model.EntryPoint{
			{ID: "CONSUME Receipts", Method: "CONSUME", Path: "Receipts"},
		},
		Flows: []model.Flow{{
			EntryPoint: "CONSUME Receipts",
			Operations: []model.Operation{
				{
					Kind:   model.BrokerConsume,
					Target: "Receipts",
					System: "RabbitMQ",
				},
			},
		}},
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
			{
				From:       "orders_api",
				To:         "rabbitmq",
				Label:      "PUBLISH Receipts",
				NavigateTo: "mailer_consume_receipts",
			},
		},
	}}
	if len(got) != 2 || !slices.Equal(got[0].Steps, want[0].Steps) ||
		got[0].ID != want[0].ID || got[0].Title != want[0].Title ||
		got[0].Description != want[0].Description {
		t.Errorf("views = %+v, want %+v", got, want)
	}
}

func TestBuildViewsKeepsOnlyFlowsThatCrossABoundaryOrAreMarked(t *testing.T) {
	file := "modules/orders/router.py"
	extracted := model.Extracted{Services: []model.Service{{
		Name: "orders-api",
		EntryPoints: []model.EntryPoint{
			{
				ID:      "GET /orders",
				Method:  "GET",
				Path:    "/orders",
				Handler: "list_orders",
			},
			{
				ID:       "GET /orders/{id}",
				Method:   "GET",
				Path:     "/orders/{id}",
				Handler:  "get_order",
				Location: model.Location{File: file},
			},
			{
				ID:      "POST /orders",
				Method:  "POST",
				Path:    "/orders",
				Handler: "place_order",
			},
		},
		Flows: []model.Flow{
			{
				EntryPoint: "GET /orders",
				Operations: []model.Operation{
					{
						Kind:   model.DBRead,
						Target: "orders",
						System: "PostgreSQL",
					},
				},
			},
			{
				EntryPoint: "GET /orders/{id}",
				Operations: []model.Operation{
					{
						Kind:   model.DBRead,
						Target: "orders",
						System: "PostgreSQL",
					},
				},
			},
			{
				EntryPoint: "POST /orders",
				Operations: []model.Operation{
					{
						Kind:   model.BrokerPublish,
						Target: "Receipts",
						System: "RabbitMQ",
					},
				},
			},
		},
		Comments: []model.Comment{{
			Tag:        "flow",
			Attributes: map[string]string{"title": "Show an order"},
			Covers:     model.Span{Symbol: "get_order"},
			Location:   model.Location{File: file, Line: 10},
		}},
	}}}

	got := c4.BuildViews(extracted)

	ids := make([]string, 0, len(got))
	titles := make([]string, 0, len(got))
	for _, view := range got {
		ids = append(ids, view.ID)
		titles = append(titles, view.Title)
	}

	wantIDs := []string{"orders_api_get_orders_id", "orders_api_post_orders"}
	wantTitles := []string{"Show an order", "POST /orders"}

	if !slices.Equal(ids, wantIDs) || !slices.Equal(titles, wantTitles) {
		t.Errorf("views = %v %v, want %v %v", ids, titles, wantIDs, wantTitles)
	}
}

func TestRenderViewsWritesTheLikeC4Syntax(t *testing.T) {
	views := []c4.View{
		{
			ID:    "orders_api_get_orders",
			Title: `GET "orders"`,
			Steps: []c4.Step{
				{From: "caller", To: "orders_api", Label: "GET /orders"},
				{
					From:       "orders_api",
					To:         "rabbitmq",
					Label:      "PUBLISH Receipts",
					NavigateTo: "mailer_consume_receipts",
				},
			},
		},
	}

	got := c4.RenderViews(views)

	want := `
views {

  dynamic view orders_api_get_orders {
    title "GET 'orders'"
    caller -> orders_api "GET /orders"
    orders_api -> rabbitmq "PUBLISH Receipts" {
      navigateTo mailer_consume_receipts
    }
  }
}
`
	if got != want {
		t.Errorf("views =\n%s\nwant\n%s", got, want)
	}
}
