package service_test

import (
	"emojix/service"
	"testing"
	"time"
)

func TestGameNotifier_SlowSubscriberIsDroppedWithoutBlocking(t *testing.T) {
	gn := service.NewGameNotifier()
	slow, unsubSlow := gn.Sub("g", "slow")
	fast, _ := gn.Sub("g", "fast")

	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 1000 {
			gn.PubAll("g", testNotif{notiftype: "x"})
			<-fast
		}
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("slow subscriber blocked the publisher")
	}

	if subs := gn.Subs("g"); len(subs) != 1 || subs[0] != "fast" {
		t.Errorf("subs = %v, want only fast", subs)
	}
	for range slow { // ends only if the channel was closed
	}
	unsubSlow() // must be safe after being dropped
}
