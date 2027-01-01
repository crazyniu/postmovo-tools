package api

import "testing"

// ObserveViews tells what every answer is read into.
func ObserveViews(t *testing.T, observe func(method, path string, view any)) {
	onView = observe
	t.Cleanup(func() { onView = nil })
}
