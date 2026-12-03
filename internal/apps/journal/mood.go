package journal

// mood is one mood an entry can carry: the value stored and the label shown.
type mood struct{ Value, Label string }

// moods are the moods an entry can carry, best first. "" is no mood. This is
// the one list: validation, labels, the mood chips and the stats all read it.
var moods = []mood{
	{"great", "Great"},
	{"good", "Good"},
	{"steady", "Steady"},
	{"low", "Low"},
	{"rough", "Rough"},
}

// MoodOptions are the moods for the journal-mood-chips template, which
// draws one chip per mood; the composer and the timeline's quick capture
// pass them in.
func (composeView) MoodOptions() []mood { return moods }

// MoodOptions are the moods for quick capture's chips; see composeView's.
func (indexView) MoodOptions() []mood { return moods }

// MoodLabel is the label shown for mood m: "" for no mood or an unknown value.
func MoodLabel(m string) string {
	for _, md := range moods {
		if md.Value == m {
			return md.Label
		}
	}
	return ""
}

// validMood reports whether m is no mood or one of moods.
func validMood(m string) bool { return m == "" || MoodLabel(m) != "" }
