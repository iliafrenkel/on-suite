package journal

// Moods are the moods an entry can carry, best first. "" is no mood.
var Moods = []string{"great", "good", "steady", "low", "rough"}

var moodLabels = map[string]string{
	"great":  "Great",
	"good":   "Good",
	"steady": "Steady",
	"low":    "Low",
	"rough":  "Rough",
}

// MoodLabel is the label shown for mood m: "" for no mood or an unknown value.
func MoodLabel(m string) string { return moodLabels[m] }

// validMood reports whether m is no mood or one of Moods.
func validMood(m string) bool {
	if m == "" {
		return true
	}
	_, ok := moodLabels[m]
	return ok
}
