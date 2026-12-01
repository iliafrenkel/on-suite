package journal

// prompts are the quiet one-line nudges the new-entry composer offers. Twelve
// to a group; each is one line, sentence case, plain.
var prompts = [...]string{
	// Observation.
	"What surprised you today?",
	"What did you notice on the way home?",
	"What sounds can you hear right now?",
	"What was the best thing you ate today?",
	"What did the light look like this morning?",
	"Who did you see today, and how did they seem?",
	"What changed in your neighbourhood lately?",
	"What did you see today that you almost missed?",
	"What was the weather like, and how did it feel?",
	"What did your hands do today?",
	"What was on your desk or table when the day ended?",
	"What did you overhear that stayed with you?",

	// Reflection.
	"What took more energy than it should have today?",
	"What did you put off, and why?",
	"What are you still thinking about from this week?",
	"What would you do differently if today came round again?",
	"What did you learn today, even a small thing?",
	"What are you avoiding right now?",
	"What felt easy today, and what felt hard?",
	"Where did your time go today?",
	"What do you want more of next week?",
	"What did you say yes to that you could have said no to?",
	"What is one thing you are unsure about?",
	"What would make tomorrow a good day?",

	// Gratitude.
	"Who made today easier, and how?",
	"Describe a small thing that went right.",
	"What is something you own that you are glad to have?",
	"Which part of your routine do you quietly enjoy?",
	"Who would you like to thank, and for what?",
	"What was kind about today?",
	"What did you have enough of today?",
	"What place are you glad to have nearby?",
	"What meal, drink or snack did you enjoy today?",
	"What went better than you expected?",
	"What is something your body did for you today?",
	"Who is easy to be around, and why?",

	// Memory.
	"What do you remember about your first job?",
	"Describe a room from your childhood.",
	"What is a smell that takes you back somewhere?",
	"What was the last great meal you shared with someone?",
	"Which teacher do you still remember, and why?",
	"What is the oldest thing you still use?",
	"Describe a trip you would take again.",
	"What song belongs to a particular year of your life?",
	"What did you do on summer days as a child?",
	"What do you remember about the day you moved somewhere new?",
	"Who taught you something you still use?",
	"What is a small moment from last year that you have kept?",

	// Perspective.
	"What would you tell yourself a year ago?",
	"What will matter about today in a year?",
	"How would a friend describe your week?",
	"What looks different now than it did a month ago?",
	"What would you ask someone older and wiser than you?",
	"What problem might look smaller from far away?",
	"What would you do today if nobody was watching?",
	"What would you keep if you had to simplify your life?",
	"What is someone else's view of a thing that bothers you?",
	"What are you looking forward to, however small?",
	"What do you know now that you did not know last year?",
	"What would you like to be true a year from now?",
}

// Prompts returns a copy of the prompt list.
func Prompts() []string {
	return append([]string(nil), prompts[:]...)
}

// PickPrompt returns a uniformly chosen prompt index not in exclude, using
// intn for the randomness. Indexes outside the list are ignored. When
// everything is excluded it returns any index but exclude's last, so a
// shuffle always changes the line.
func PickPrompt(exclude []int, intn func(int) int) int {
	n := len(prompts)
	skip := make(map[int]bool, len(exclude))
	for _, i := range exclude {
		if i >= 0 && i < n {
			skip[i] = true
		}
	}
	if len(skip) >= n {
		last := -1
		if len(exclude) > 0 {
			last = exclude[len(exclude)-1]
		}
		avail := make([]int, 0, n)
		for i := 0; i < n; i++ {
			if i != last {
				avail = append(avail, i)
			}
		}
		return avail[intn(len(avail))]
	}
	avail := make([]int, 0, n-len(skip))
	for i := 0; i < n; i++ {
		if !skip[i] {
			avail = append(avail, i)
		}
	}
	return avail[intn(len(avail))]
}

// Starter is one of the four built-in templates: fixed text, no tags, never
// stored.
type Starter struct{ Key, Name, Body string }

var starters = [...]Starter{
	{"evening", "Evening Check-in", "## What went well\n\n\n## What challenged me\n\n\n## One thing for tomorrow\n"},
	{"morning", "Morning Pages", "## What's on my mind\n\n\n## Top focus for today\n"},
	{"three-good-things", "Three Good Things", "Three good things from today, and why they happened.\n\n1. \n2. \n3. \n"},
	{"weekly", "Weekly Reflection", "## Highlights\n\n\n## Lessons\n\n\n## Looking ahead\n"},
}

// Starters returns a copy of the built-in templates, in display order.
func Starters() []Starter {
	return append([]Starter(nil), starters[:]...)
}

// StarterByKey finds a built-in template by its key.
func StarterByKey(key string) (Starter, bool) {
	for _, s := range starters {
		if s.Key == key {
			return s, true
		}
	}
	return Starter{}, false
}
