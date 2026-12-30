package storage

import (
	"testing"
	"time"
)

func TestThin(t *testing.T) {
	var l []Snapshot
	start := time.Now().Add(-1000 * 24 * time.Hour)
	for i := range 2000 {
		l = thin(append(l, Snapshot{Time: start.Add(time.Duration(i) * 12 * time.Hour)}))
	}
	if len(l) > 180 || !l[0].Time.Equal(start) || !l[len(l)-1].Time.Equal(start.Add(1999*12*time.Hour)) {
		t.Errorf("kept %d, from %v to %v", len(l), l[0].Time, l[len(l)-1].Time)
	}
	for i := 1; i < len(l); i++ {
		if !l[i].Time.After(l[i-1].Time) {
			t.Fatal("out of order")
		}
	}
}
