package main

import "testing"

func TestQueueStatusIsWorking(t *testing.T) {
	if !isWorking("queued") {
		t.Fatal("queued must count as working so it cannot be run twice")
	}
}
