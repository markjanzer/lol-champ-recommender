package crawler

import (
	"encoding/json"
	"testing"
)

// Participant 1: buys Long Sword, then completed item 3004, undoes it, buys 3078,
// sells it, then buys 3004 and 3031. First = 3078, second = 3004 (later purchase).
// Participant 2: buys only components. No completed items.
// Participant 3: undoes a sell (beforeId 0), which must not remove anything.
const timelineFixture = `{"info": {"frames": [
  {"events": [
    {"type": "ITEM_PURCHASED", "timestamp": 1000, "participantId": 1, "itemId": 1036},
    {"type": "ITEM_PURCHASED", "timestamp": 1100, "participantId": 2, "itemId": 1036},
    {"type": "ITEM_PURCHASED", "timestamp": 1200, "participantId": 3, "itemId": 3031}
  ]},
  {"events": [
    {"type": "ITEM_PURCHASED", "timestamp": 600000, "participantId": 1, "itemId": 3004},
    {"type": "ITEM_DESTROYED", "timestamp": 600000, "participantId": 1, "itemId": 1036},
    {"type": "ITEM_UNDO", "timestamp": 601000, "participantId": 1, "beforeId": 3004, "afterId": 0},
    {"type": "ITEM_SOLD", "timestamp": 602000, "participantId": 3, "itemId": 3031},
    {"type": "ITEM_UNDO", "timestamp": 602500, "participantId": 3, "beforeId": 0, "afterId": 3031}
  ]},
  {"events": [
    {"type": "ITEM_PURCHASED", "timestamp": 700000, "participantId": 1, "itemId": 3078},
    {"type": "ITEM_SOLD", "timestamp": 800000, "participantId": 1, "itemId": 3078},
    {"type": "ITEM_PURCHASED", "timestamp": 900000, "participantId": 1, "itemId": 3004},
    {"type": "ITEM_PURCHASED", "timestamp": 1000000, "participantId": 1, "itemId": 3031}
  ]}
]}}`

func TestExtractBuilds(t *testing.T) {
	var timeline Timeline
	if err := json.Unmarshal([]byte(timelineFixture), &timeline); err != nil {
		t.Fatal(err)
	}
	completed := map[int]bool{3004: true, 3078: true, 3031: true}
	builds := ExtractBuilds(&timeline, func(id int) bool { return completed[id] })

	p1 := builds[1]
	if p1.First == nil || p1.First.ItemID != 3078 || p1.First.TimestampMs != 700000 {
		t.Errorf("p1 first = %+v, want 3078 @ 700000", p1.First)
	}
	if p1.Second == nil || p1.Second.ItemID != 3004 || p1.Second.TimestampMs != 900000 {
		t.Errorf("p1 second = %+v, want 3004 @ 900000", p1.Second)
	}

	if p2 := builds[2]; p2.First != nil || p2.Second != nil {
		t.Errorf("p2 = %+v, want no completed items", p2)
	}

	p3 := builds[3]
	if p3.First == nil || p3.First.ItemID != 3031 {
		t.Errorf("p3 first = %+v, want 3031 (undone sell must not remove the purchase)", p3.First)
	}
	if p3.Second != nil {
		t.Errorf("p3 second = %+v, want nil", p3.Second)
	}

	if _, ok := builds[4]; ok {
		t.Errorf("unexpected build for participant with no events")
	}
}
