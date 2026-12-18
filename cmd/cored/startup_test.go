package main

import (
	"slices"
	"testing"
)

func TestStartupCleanupOrder(t *testing.T) {
	var boot coredStartup
	var order []string
	for _, name := range []string{"store watcher", "delivery", "dispatch", "media"} {
		boot.onClose(func() { order = append(order, name) })
	}
	if len(order) > 0 {
		t.Fatal("a startup step closed a service before shutdown")
	}
	boot.close()
	boot.close()
	if want := []string{"media", "dispatch", "delivery", "store watcher"}; !slices.Equal(order, want) {
		t.Fatalf("got %v, want %v", order, want)
	}
}
