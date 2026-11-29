package crawler

// Timeline is the subset of the match-v5 timeline response we use.
type Timeline struct {
	Info struct {
		Frames []struct {
			Events []TimelineEvent `json:"events"`
		} `json:"frames"`
	} `json:"info"`
}

type TimelineEvent struct {
	Type          string `json:"type"`
	Timestamp     int64  `json:"timestamp"`
	ParticipantID int    `json:"participantId"`
	ItemID        int    `json:"itemId"`
	BeforeID      int    `json:"beforeId"`
	AfterID       int    `json:"afterId"`
}

// ItemPurchase is one completed item and when it was bought (ms since game start).
type ItemPurchase struct {
	ItemID      int
	TimestampMs int64
}

// Build holds a participant's first and second completed items. Either may be nil.
type Build struct {
	First  *ItemPurchase
	Second *ItemPurchase
}

// ExtractBuilds walks a timeline and returns each participant's first two
// completed items, keyed by participantId (1-10).
//
// Purchases that were undone are removed. Sells and destroys are ignored:
// selling an item doesn't change what was bought first, and components are
// destroyed whenever they're combined.
func ExtractBuilds(timeline *Timeline, isCompleted func(itemID int) bool) map[int]Build {
	purchases := make(map[int][]ItemPurchase)

	for _, frame := range timeline.Info.Frames {
		for _, event := range frame.Events {
			switch event.Type {
			case "ITEM_PURCHASED":
				purchases[event.ParticipantID] = append(purchases[event.ParticipantID], ItemPurchase{
					ItemID:      event.ItemID,
					TimestampMs: event.Timestamp,
				})
			case "ITEM_UNDO":
				// beforeId != 0 means a purchase was undone (afterId != 0 is an undone sell).
				if event.BeforeID == 0 {
					continue
				}
				list := purchases[event.ParticipantID]
				for i := len(list) - 1; i >= 0; i-- {
					if list[i].ItemID == event.BeforeID {
						purchases[event.ParticipantID] = append(list[:i], list[i+1:]...)
						break
					}
				}
			}
		}
	}

	builds := make(map[int]Build)
	for participantID, list := range purchases {
		var build Build
		for i := range list {
			if !isCompleted(list[i].ItemID) {
				continue
			}
			p := list[i]
			if build.First == nil {
				build.First = &p
			} else {
				build.Second = &p
				break
			}
		}
		builds[participantID] = build
	}
	return builds
}
