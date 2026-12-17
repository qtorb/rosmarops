package state

import "fmt"

// MapIntroSeen is whether the person already closed «How to read the map»,
// the explanation the map window shows the first time it opens.
func (s State) MapIntroSeen() bool { return s.UI != nil && s.UI.MapIntroSeen }

// MarkMapIntroSeen records in the state at path that the person closed «How
// to read the map», so the map window does not show it by itself again. It
// changes nothing else in the state, and does not write when it is already
// recorded.
func MarkMapIntroSeen(path string) error {
	st, err := LoadState(path)
	if err != nil {
		return fmt.Errorf("map intro: %w", err)
	}
	if st.MapIntroSeen() {
		return nil
	}
	if st.UI == nil {
		st.UI = &UI{}
	}
	st.UI.MapIntroSeen = true
	if err := SaveState(path, st); err != nil {
		return fmt.Errorf("map intro: %w", err)
	}
	return nil
}
