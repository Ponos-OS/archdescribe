package walk_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/goleak"

	"github.com/kasir-barati/archdescribe/internal/walk"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func tree(t *testing.T, files map[string]string) string {
	t.Helper()

	root := t.TempDir()

	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return root
}

func TestFilesReturnsTheFilesWithAWantedExtensionSortedAndSkipsGit(
	t *testing.T,
) {
	base := tree(t, map[string]string{
		"services/orders/routes.py":       "",
		"services/orders/models/order.py": "",
		"services/orders/README.md":       "",
		"services/orders/.git/hooks/x.py": "",
		"services/billing/invoices.py":    "",
	})

	got, err := walk.Files(walk.Options{
		Root: filepath.Join(
			base,
			"services/orders",
		),
		Base:       base,
		Extensions: []string{".py"},
	})

	want := []string{"models/order.py", "routes.py"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("files = %v, err = %v, want %v", got, err, want)
	}
}

func TestFilesHonorsTheGitignoreOfTheConfigurationDirectoryAndOfTheSubdirectories(
	t *testing.T,
) {
	base := tree(t, map[string]string{
		".gitignore":                          "__pycache__/\n*_generated.py\n",
		"services/orders/routes.py":           "",
		"services/orders/__pycache__/a.py":    "",
		"services/orders/schema_generated.py": "",
		"services/orders/legacy/.gitignore":   "old_*.py\n!old_keep.py\n",
		"services/orders/legacy/old_a.py":     "",
		"services/orders/legacy/old_keep.py":  "",
		"services/orders/legacy/new.py":       "",
	})

	got, err := walk.Files(walk.Options{
		Root: filepath.Join(
			base,
			"services/orders",
		),
		Base:       base,
		Extensions: []string{".py"},
	})

	want := []string{"legacy/new.py", "legacy/old_keep.py", "routes.py"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("files = %v, err = %v, want %v", got, err, want)
	}
}

func TestFilesHonorsTheGitignoreOfTheServiceRoot(t *testing.T) {
	base := tree(t, map[string]string{
		"services/orders/.gitignore": "scratch.py\n",
		"services/orders/scratch.py": "",
		"services/orders/routes.py":  "",
	})

	got, err := walk.Files(walk.Options{
		Root: filepath.Join(
			base,
			"services/orders",
		),
		Base:       base,
		Extensions: []string{".py"},
	})

	if err != nil || !slices.Equal(got, []string{"routes.py"}) {
		t.Errorf("files = %v, err = %v", got, err)
	}
}

func TestFilesLeavesOutWhatTheIgnoreGlobsMatchRelativeToTheConfigurationDirectory(
	t *testing.T,
) {
	base := tree(t, map[string]string{
		"services/orders/routes.py":               "",
		"services/orders/migrations/0001_init.py": "",
		"services/orders/tests/test_routes.py":    "",
	})

	got, err := walk.Files(walk.Options{
		Root: filepath.Join(
			base,
			"services/orders",
		),
		Base:       base,
		Extensions: []string{".py"},
		Ignore:     []string{"**/migrations/**", "services/*/tests/**"},
	})

	if err != nil || !slices.Equal(got, []string{"routes.py"}) {
		t.Errorf("files = %v, err = %v", got, err)
	}
}

func TestFilesDoesNotFollowSymbolicLinks(t *testing.T) {
	base := tree(t, map[string]string{
		"services/orders/routes.py": "",
		"shared/helpers.py":         "",
	})

	if err := os.Symlink(
		filepath.Join(base, "shared"),
		filepath.Join(base, "services/orders/shared"),
	); err != nil {
		t.Fatal(err)
	}

	got, err := walk.Files(walk.Options{
		Root: filepath.Join(
			base,
			"services/orders",
		),
		Base:       base,
		Extensions: []string{".py"},
	})

	if err != nil || !slices.Equal(got, []string{"routes.py"}) {
		t.Errorf("files = %v, err = %v", got, err)
	}
}

func collect[T, R any](
	t *testing.T,
	items []T,
	fn func(T) (R, error),
) ([]R, error) {
	t.Helper()

	var results []R

	err := walk.Each(t.Context(), items, fn, func(result R) error {
		results = append(results, result)

		return nil
	})

	return results, err
}

func TestEachHandsOverTheResultsInTheOrderOfTheItems(t *testing.T) {
	items := make([]int, 200)
	for i := range items {
		items[i] = i
	}

	got, err := collect(t, items, func(item int) (int, error) {
		if item%7 == 0 {
			time.Sleep(time.Millisecond)
		}

		return item * 2, nil
	})

	if err != nil || len(got) != len(items) {
		t.Fatalf("got %d results, err %v", len(got), err)
	}

	for i, value := range got {
		if value != i*2 {
			t.Fatalf("result %d = %d, want %d", i, value, i*2)
		}
	}
}

func TestEachNeverStartsMoreThanTwoItemsPerWorkerAheadOfTheSink(t *testing.T) {
	items := make([]int, 500)
	var started, handedOver, widest atomic.Int64

	err := walk.Each(t.Context(), items,
		func(int) (int, error) {
			ahead := started.Add(1) - handedOver.Load()
			raise(&widest, ahead)

			time.Sleep(50 * time.Microsecond)

			return 0, nil
		},
		func(int) error {
			handedOver.Add(1)
			time.Sleep(200 * time.Microsecond)

			return nil
		},
	)

	if limit := int64(
		2*runtime.GOMAXPROCS(0) + runtime.GOMAXPROCS(0),
	); err != nil ||
		widest.Load() > limit {
		t.Errorf(
			"up to %d items ahead of the sink, limit %d, err %v",
			widest.Load(),
			limit,
			err,
		)
	}
}

func TestEachStopsOnTheFirstErrorOfTheFunction(t *testing.T) {
	items := make([]int, 10_000)
	failure := errors.New("cannot read orders/routes.py")
	var calls atomic.Int64

	_, err := collect(t, items, func(int) (int, error) {
		if calls.Add(1) == 3 {
			return 0, failure
		}

		time.Sleep(10 * time.Microsecond)

		return 0, nil
	})

	if !errors.Is(err, failure) || calls.Load() >= int64(len(items)) {
		t.Errorf("err = %v after %d calls", err, calls.Load())
	}
}

func TestEachStopsOnTheFirstErrorOfTheSink(t *testing.T) {
	failure := errors.New("disk full")
	var handedOver int

	err := walk.Each(t.Context(), make([]int, 1000),
		func(item int) (int, error) { return item, nil },
		func(int) error {
			handedOver++

			if handedOver == 5 {
				return failure
			}

			return nil
		},
	)

	if !errors.Is(err, failure) || handedOver != 5 {
		t.Errorf("err = %v after %d results", err, handedOver)
	}
}

func TestEachStopsWhenTheContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := walk.Each(ctx, []int{1, 2, 3},
		func(item int) (int, error) { return item, nil },
		func(int) error { return nil },
	)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

func TestEachOfNoItemsHandsOverNothing(t *testing.T) {
	got, err := collect(
		t,
		[]string{},
		func(item string) (string, error) { return item, nil },
	)

	if err != nil || len(got) != 0 {
		t.Errorf("got = %v, err = %v", got, err)
	}
}

func raise(highest *atomic.Int64, value int64) {
	for current := highest.Load(); value > current; current = highest.Load() {
		if highest.CompareAndSwap(current, value) {
			return
		}
	}
}
