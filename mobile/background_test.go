package mobile

import (
	"testing"
	"time"
)

func TestResumeTasksOnce(t *testing.T) {
	defer func() { PauseBackground(); Stop(); instance = nil }()
	if err := ConfigureSecure(t.TempDir(), make([]byte, 32), false); err != nil {
		t.Fatal(err)
	}
	received := make(chan int, 4)
	for range 3 {
		startTasks(false, func(n int) { received <- n })
		startTasks(true, func(n int) { received <- 99 })
		select {
		case n := <-received:
			if n != 0 {
				t.Fatal("unexpected first alert", n)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("no initial event")
		}
		PauseBackground()
		if len(received) != 0 {
			t.Fatal("observer left running")
		}
	}
}
