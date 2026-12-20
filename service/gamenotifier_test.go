package service_test

import (
	"emojix/service"
	"slices"
	"testing"
)

type testNotif string

func (t testNotif) GetType() string { return string(t) }

func (t testNotif) GetData() string { return "" }

func TestGameNotifier_ReachesTheOthersInTheSameGame(t *testing.T) {
	gn := service.NewGameNotifier()
	subs := map[string]<-chan service.GameNotification{}
	for _, userID := range []string{"ann", "bob"} {
		subs[userID], _ = gn.Sub("g1", userID)
	}
	subs["bob on a tablet"], _ = gn.Sub("g1", "bob")
	subs["other game"], _ = gn.Sub("g2", "cid")
	_, leave := gn.Sub("g1", "dan")
	leave()

	gn.Pub("g1", "ann", testNotif("first"))
	gn.PubAll("g1", testNotif("second"))

	for who, want := range map[string][]string{
		"ann": {"second"}, "bob": {"first", "second"}, "bob on a tablet": {"first", "second"}, "other game": {},
	} {
		got := []string{}
		for len(subs[who]) > 0 {
			got = append(got, (<-subs[who]).GetType())
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s got %v, want %v", who, got, want)
		}
	}
	if online := gn.Subs("g1"); !slices.Equal(online, []string{"ann", "bob"}) {
		t.Errorf("online = %v, want ann and bob once", online)
	}
}

func TestGameNotifier_SlowSubscriberIsDroppedWithoutBlocking(t *testing.T) {
	gn := service.NewGameNotifier()
	slow, unsubSlow := gn.Sub("g", "slow")
	fast, _ := gn.Sub("g", "fast")

	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 1000 {
			gn.PubAll("g", testNotif("x"))
			<-fast
		}
		for range slow {
		}
	}()
	wait(t, done, "the publisher, and the channel of the slow subscriber to be closed")

	if subs := gn.Subs("g"); len(subs) != 1 || subs[0] != "fast" {
		t.Errorf("subs = %v, want only fast", subs)
	}
	unsubSlow()
}
