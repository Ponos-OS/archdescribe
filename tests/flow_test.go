//go:build integration

package tests_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const twoServicesConfig = `version: 1
services:
  - name: orders-api
    root: orders-api
    language: python
  - name: billing
    root: billing
    language: python
extraction:
  dir: extracted
outputs:
  - format: c4
    dir: out
    options:
      project: shop
`

const ordersSource = `class Orders:
    # <archdescribe:does db.insert="orders" via="PostgreSQL" />
    def save(self, order):
        pass


class Cache:
    # <archdescribe:does cache.write="order:{id}" via="Redis" />
    def put(self, id, order):
        pass


class Broker:
    # <archdescribe:does broker.publish="{queue}" via="RabbitMQ" payload="OrderPlaced" />
    def publish(self, queue, message):
        pass


class Service:
    orders: Orders
    cache: Cache
    broker: Broker

    def place(self, order):
        self.orders.save(order)
        self.cache.put("42", order)
        self.broker.publish("OrderPlaced", order)


# <archdescribe:entry http="POST /orders" title="Place an order" />
def create(service: Service, order):
    service.place(order)
`

const billingSource = `class Invoices:
    # <archdescribe:does db.update="invoices" via="PostgreSQL" />
    def mark(self):
        pass


# <archdescribe:entry message="OrderPlaced" title="Invoice an order" />
def on_order_placed(invoices: Invoices):
    invoices.mark()
`

func TestAFlowIsWalkedThroughServicesAndLinkedToTheConsumerOfItsQueue(
	t *testing.T,
) {
	workspace := twoServices(t)

	views, err := os.ReadFile(filepath.Join(workspace, "out", "views.c4"))
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		`caller -> orders_api "POST /orders"`,
		`orders_api -> postgresql "INSERT orders"`,
		`orders_api -> redis "SET order:42"`,
		`orders_api -> rabbitmq "PUBLISH OrderPlaced" {`,
		"navigateTo billing_consume_orderplaced",
		`caller -> billing "CONSUME OrderPlaced"`,
		`billing -> postgresql "UPDATE invoices"`,
	} {
		if !strings.Contains(string(views), want) {
			t.Errorf("views.c4 lacks %q:\n%s", want, views)
		}
	}

	explained, err := archdescribeWith(t, workspace, "explain", "POST /orders")
	if err != nil || !strings.Contains(
		explained, "3. broker.publish OrderPlaced via RabbitMQ",
	) || !strings.Contains(explained, "-> billing: CONSUME OrderPlaced") {
		t.Errorf("explain = %v\n%s", err, explained)
	}

	validate(t, filepath.Join(workspace, "out"))
}

// twoServices writes the project and runs extract and generate on it.
func twoServices(t *testing.T) string {
	t.Helper()

	workspace := t.TempDir()

	files := map[string]string{
		"archdescribe.yaml":       twoServicesConfig,
		"orders-api/orders.py":    ordersSource,
		"billing/consumer.py":     billingSource,
		"billing/.placeholder":    "",
		"orders-api/.placeholder": "",
	}

	for name, content := range files {
		path := filepath.Join(workspace, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for _, command := range []string{"extract", "generate"} {
		if output, err := archdescribe(t, workspace, command); err != nil {
			t.Fatalf("%s failed: %v\n%s", command, err, output)
		}
	}

	return workspace
}

func archdescribeWith(
	t *testing.T,
	workspace string,
	arguments ...string,
) (string, error) {
	t.Helper()

	run := exec.CommandContext(
		t.Context(),
		"go", append(
			[]string{"run", "../cmd/archdescribe"},
			append(
				arguments,
				"--config",
				filepath.Join(workspace, "archdescribe.yaml"),
			)...,
		)...,
	)
	output, err := run.CombinedOutput()

	return string(output), err
}

func validate(t *testing.T, project string) {
	t.Helper()

	likec4 := os.Getenv("LIKEC4_BIN")
	if likec4 == "" {
		t.Fatal(
			"LIKEC4_BIN must point to the likec4 executable; run make integration_test",
		)
	}

	output, err := exec.CommandContext(
		t.Context(), likec4, "validate", "--max-warnings", "0", project,
	).CombinedOutput()
	if err != nil {
		t.Errorf("likec4 validate failed: %v\n%s", err, output)
	}
}
