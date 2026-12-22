package state

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

func TestQueueAndModesRoundTrip(t *testing.T) {
	testutil.Isolate(t)
	q, err := LoadQueue()
	if err != nil || len(q) != 0 {
		t.Fatalf("missing queue file: %v %v", q, err)
	}
	md, err := LoadModes()
	if err != nil || md == nil || len(md) != 0 {
		t.Fatalf("missing modes file gives an empty, writable map: %v %v", md, err)
	}
	front, err := LoadQueueFront()
	if err != nil || front == nil || len(front) != 0 {
		t.Fatalf("missing queue-front file gives an empty, writable map: %v %v", front, err)
	}
	front["acme/web#9"] = true
	if err := front.Save(); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadQueueFront(); err != nil || !reflect.DeepEqual(got, front) {
		t.Fatalf("queue front = %v %v", got, err)
	}
	q = Queue{"acme/api#5", "acme/web#9"}
	md["acme/api#5"] = "autopilot"
	if err := q.Save(); err != nil {
		t.Fatal(err)
	}
	if err := md.Save(); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadQueue(); err != nil || !reflect.DeepEqual(got, q) {
		t.Fatalf("queue keeps its order: %v %v", got, err)
	}
	if got, err := LoadModes(); err != nil || !reflect.DeepEqual(got, md) {
		t.Fatalf("modes = %v %v", got, err)
	}
	for _, f := range []string{"queue.json", "queue-front.json", "modes.json"} {
		if _, err := os.Stat(filepath.Join(Dir(), f)); err != nil {
			t.Errorf("%s not written: %v", f, err)
		}
	}
}
