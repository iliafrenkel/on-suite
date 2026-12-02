package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
)

// journalDemo is one demo entry: daysAgo is counted back from now in the
// local time zone, at is the local time of day.
type journalDemo struct {
	daysAgo int
	// yearsAgo, when set, puts the entry on the same date that many years
	// back, so On This Day has something to show.
	yearsAgo int
	at       string // HH:MM
	title    string
	body     string
	tags     string
	place    string
	mood     string
	photos   []demoPhoto
	trashed  bool
}

// demoPhoto is one generated demo image: which picture and its caption.
type demoPhoto struct {
	img     int // index into demoImages
	caption string
}

// seedJournal gives the demo account a year of entries: a busy last six
// weeks with a streak ending yesterday, a thin spread over the months
// before (a few of them long enough for the heatmap's darker shades), and
// two from exactly a year ago for On This Day. Mostly short moments, three
// titled essays (two with photos), a couple of places, moods on about half
// of them, one custom template, and one entry in the trash. The content is
// generic on purpose: no real names, places or details.
func seedJournal(ctx context.Context, st *journal.Store, userID int64, now time.Time) error {
	st.SetClock(at(now))
	local := now.In(time.Local)
	processed := make([]journal.ProcessedPhoto, len(demoImages))
	for i, gen := range demoImages {
		var buf bytes.Buffer
		if err := png.Encode(&buf, gen()); err != nil {
			return fmt.Errorf("journal demo image %d: %w", i, err)
		}
		p, err := journal.ProcessPhoto(buf.Bytes(), time.Local)
		if err != nil {
			return fmt.Errorf("journal demo image %d: %w", i, err)
		}
		processed[i] = p
	}
	for _, d := range journalDemos {
		in := journal.EntryInput{
			Title: d.title,
			Body:  d.body,
			Date:  local.AddDate(-d.yearsAgo, 0, -d.daysAgo).Format("2006-01-02"),
			Time:  d.at,
			Tags:  d.tags,
			Place: d.place,
			Mood:  d.mood,
		}
		for _, dp := range d.photos {
			p, err := st.AddPhoto(ctx, userID, processed[dp.img])
			if err != nil {
				return fmt.Errorf("journal photo %q: %w", dp.caption, err)
			}
			in.Photos = append(in.Photos, journal.PhotoInput{ID: p.ID, Caption: dp.caption})
		}
		f, err := in.Parse(time.Local)
		if err != nil {
			return fmt.Errorf("journal entry %q: %w", d.body, err)
		}
		e, err := st.Create(ctx, userID, f)
		if err != nil {
			return err
		}
		if d.trashed {
			if err := st.Trash(ctx, userID, e.ID); err != nil {
				return err
			}
		}
	}
	_, err := st.CreateTemplate(ctx, userID, journal.TemplateFields{
		Name: "Reading notes",
		Body: "## Book\n\n\n## What stayed with me", // trimmed, as the template form saves it
		Tags: journal.ParseTags("reading"),
	})
	return err
}

var journalDemos = []journalDemo{
	{yearsAgo: 1, at: "20:05", mood: "steady", title: "A year ago, give or take", tags: "reading", body: "Started a new notebook today and promised myself I would fill it. The first page is mostly a list of things I want to notice more: the sky at the end of the day, the first coffee, the walk home."},
	{yearsAgo: 1, at: "08:30", body: "Early train, empty carriage, a good book. A fine way to begin.", tags: "commute"},
	{daysAgo: 350, at: "19:00", body: "A short note to mark the start of something. Nothing special, just a line."},
	{daysAgo: 322, at: "21:10", mood: "good", tags: "family", body: `The rain finally stopped around noon, and by then the house had that restless feeling a wet weekend gives you. We put on our coats and went out anyway.

The streets were shiny and nearly empty. Every gutter was running like a small river, and we spent a good ten minutes just watching leaves race each other down the hill. Nobody said much. It was the kind of walk where the conversation arrives in small pieces, a few steps apart, and nobody minds the gaps.

On the way back we stopped at the corner shop for bread and a bag of oranges, and stood in the doorway while another shower passed over. The shopkeeper told us it would clear by evening, and for once it did.

Dinner was simple: toast, soup, the oranges for dessert. Afterwards I sat by the window and watched the last of the light go. I think I like weekends best when they begin badly and get better.`},
	{daysAgo: 290, at: "18:20", body: "Rain all day. Soup, a blanket and a very long chapter.", tags: "reading"},
	{daysAgo: 261, at: "07:40", mood: "great", tags: "walks", body: `I rearranged the spare room today, which I have been promising to do since the start of the year.

It began with one small job, moving the desk away from the wall, and turned into the whole afternoon. Once the desk moved, the shelves looked wrong, and once the shelves moved, the lamp had nowhere to go. By three o'clock the floor was covered in books, cables and a surprising number of old notebooks.

I sat on the floor and read a few of the notebooks, which was a mistake in the best possible way. Most of what I had written was ordinary: shopping lists, half-finished ideas, the odd line copied from a book. But now and then there was a sentence I had forgotten and was glad to find again.

By evening the room was finished. The desk now faces the window, so I can see the sky while I work, and the good chair finally has a corner of its own. I put one notebook on the desk, open to a blank page, as a promise to myself.

It is a small room, but it feels larger already.`},
	{daysAgo: 233, at: "12:15", body: "Lunch outside for the first time this year.", tags: "walks"},
	{daysAgo: 205, at: "20:45", mood: "steady", body: "A quiet week. Not much to report, and that is fine."},
	{daysAgo: 176, at: "09:30", mood: "good", tags: "commute", body: `Notes from the long walk, written the same night while I still remember it all.

I set out early, before the town was properly awake, with a flask, two apples and no real plan except to follow the river as far as it would take me. The first hour was flat and easy: reeds, a few fishermen, a heron that watched me pass without much interest. The path was soft underfoot from the week's rain, and the air smelled of wet earth and cut grass.

Around mid-morning the path left the water and climbed through a stand of old trees. This was the best part. The light came down in long pieces, and everything was so quiet that I could hear my own footsteps and, now and then, a woodpecker somewhere above. I stopped for a while on a fallen log and ate the first apple slowly, because there was no reason to hurry.

## The turning point

At the top of the rise there was a bench with a view back over the valley, and I could see the whole route I had walked, a thin silver line through green. It is a strange feeling to see a morning laid out like that. It looked much shorter from above than it had felt on foot.

I thought about turning back there. My legs had started to complain, and the sky in the west had gone a little grey. But the path on the far side looked inviting, so I carried on, and I am glad I did. It led down into a village with a tiny bakery that was just taking its last loaves from the oven. I bought one, still warm, and ate half of it on the step outside.

## The way home

The bus back was nearly empty. I sat at the back, watched the same fields go past in the other direction, and fell asleep before the third stop. When I woke up I was only a few minutes from home, with crumbs on my coat and a very good tired feeling.

Things I want to remember:

- Start early; the first hours belong to you alone
- Carry less than you think you need, except water
- Do not turn back just because the sky looks uncertain
- Buy the warm bread

I think I will do the same route in autumn, when the trees will look completely different, and see how much of it I recognise.`},
	{daysAgo: 149, at: "17:50", body: "Tried a new route home and found a bakery I never knew about.", tags: "commute"},
	{daysAgo: 121, at: "21:30", mood: "low", body: "Tired. Early night."},
	{daysAgo: 94, at: "10:10", mood: "good", tags: "family, walks", body: `A friend lent me a thick old novel last month and I finally finished it this evening. I want to get down a few thoughts about it before they fade.

It is a slow book. Nothing happens for the first hundred pages except weather, meals and long conversations about nothing in particular. I nearly gave up twice. But somewhere in the middle the small details began to add up, and I realised I cared about the people far more than I had noticed. The author never tells you to. You simply find that you are worried about them.

## What I liked

The writing is patient. Whole chapters go by in a single afternoon, and then a year is covered in a paragraph. It taught me something about how to pay attention: the quiet scenes matter just as much as the loud ones.

I also liked how the ending refuses to tie everything up. A few questions are left open, and I have been turning them over all evening.

## What I did not like

The middle drags, and there is one long speech that I skimmed. I would not recommend it to someone who wants a quick read.

Still, I am glad I stayed with it. I will pass it on to someone else next week, with a small note tucked in at the page where it finally got good.`},
	{daysAgo: 66, at: "19:25", body: "Cooked something new and it worked. Leftovers tomorrow.", tags: "family"},
	{daysAgo: 40, at: "08:15", mood: "low", body: "Cold start to the week. The train was packed, so I stood the whole way and listened to an album I had forgotten I loved.", tags: "commute"},
	{daysAgo: 37, at: "19:40", body: "Pancakes for dinner, because it felt like a pancake kind of night. Flour on the ceiling again.", tags: "family"},
	{daysAgo: 34, at: "21:05", mood: "great", title: "On finishing a long book", tags: "reading", place: "Home", photos: []demoPhoto{{1, "The book, back on the shelf."}}, body: `I finished the big novel tonight, a few weeks later than I planned.

## What stayed with me

The last hundred pages moved faster than the first four hundred, and I think that was the point. A slow start makes the ending feel earned.

> The best endings don't explain themselves. They let you walk around inside them for a while.

## What I want to do next

- Reread the opening chapter now that I know where it goes
- Find something short and light
- Write down three favourite passages before I forget them

For now, the book goes back on the shelf, and I'm leaving the next one unchosen for a day or two.`},
	{daysAgo: 31, at: "07:50", mood: "good", body: "Fog on the river path. Everything quiet, even the ducks.", tags: "walks"},
	{daysAgo: 29, at: "17:30", body: "Bus ran late and I read a whole chapter standing at the stop. Not the worst trade.", tags: "commute, reading"},
	{daysAgo: 26, at: "12:20", mood: "good", body: "Quick lunchtime walk around the block. The trees are in blossom, and the whole street smells sweet.", tags: "walks"},
	{daysAgo: 23, at: "20:10", mood: "great", title: "A slower Sunday", tags: "family, walks", photos: []demoPhoto{{0, "Low tide, just after lunch."}, {1, "Tea on the grass."}, {0, "Puddles, as promised."}}, body: `We had no plans, which felt like a small luxury.

## The morning

Late breakfast, then a long walk to the park with a flask of tea. Nobody was in a hurry, so we stopped for every puddle and every interesting stick.

## The afternoon

- Rearranged the furniture just to see how it felt
- Read two short stories out loud, with voices
- Burnt the first batch of cookies, ate them anyway

> Some days the whole job is just to be around.

I'd like more Sundays like this one.`},
	{daysAgo: 21, at: "09:00", body: "Note to self: the short route to the station is faster, but the long one has the good coffee cart.", tags: "commute"},
	{daysAgo: 19, at: "18:45", mood: "steady", body: "A friend read me a story over the phone tonight, all the way through, without skipping a word. I tried not to sound too impressed.", tags: "family"},
	{daysAgo: 17, at: "06:55", body: "Up early for no reason. Walked to the top of the hill and watched the light change.", tags: "walks"},
	{daysAgo: 15, at: "22:10", mood: "steady", body: "Reread a favourite short story before bed. It is even better when you know how it ends.", tags: "reading"},
	{daysAgo: 12, at: "08:05", mood: "good", title: "Notes on a better commute", tags: "commute", body: `Three small changes this month made the trip nicer.

## What I changed

1. Leave ten minutes earlier, and skip the rush
2. Swap the news for an audiobook
3. Get off one stop early and walk the last bit

## What I noticed

> The trip didn't get shorter. It just stopped feeling like lost time.

I'll keep going for another month and see whether it lasts.`},
	{daysAgo: 9, at: "16:20", mood: "rough", body: "Rainy afternoon, so we made a map of the area from memory. We remembered places I had completely forgotten.", tags: "family"},
	{daysAgo: 6, at: "13:00", mood: "steady", body: "Walked the creek trail on my break. Saw a heron, standing perfectly still, which was more focus than I had managed all morning.", tags: "walks"},
	{daysAgo: 3, at: "18:30", body: "Someone left a stack of paperbacks on the train seat with a note: take one. I took a mystery.", tags: "commute, reading", place: "Train home"},
	{daysAgo: 2, at: "20:30", body: "Half-written thought that I won't miss: something about lists. Deleting this one.", trashed: true},
	{daysAgo: 4, at: "08:40", mood: "good", body: "Coffee on the step before the day started. Birds, mostly.", tags: "walks"},
	{daysAgo: 2, at: "12:10", mood: "steady", body: "Lunch break by the water. Wrote two lines, read ten pages."},
	{daysAgo: 1, at: "19:15", mood: "good", body: "Quiet evening. Tea, a chapter, an early night.", tags: "reading"},
}

// demoImages generates the demo photos in memory, so no binary files are
// committed: a soft sky-and-sea gradient and a warm paper-and-shadow one.
var demoImages = []func() image.Image{skyAndSea, paperAndShadow}

func lerp(a, b uint8, t float64) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t) }

func mix(a, b color.RGBA, t float64) color.RGBA {
	return color.RGBA{lerp(a.R, b.R, t), lerp(a.G, b.G, t), lerp(a.B, b.B, t), 255}
}

// skyAndSea is a vertical gradient from pale sky to sea, with a darker band
// near the bottom for the shoreline.
func skyAndSea() image.Image {
	const w, h = 1600, 1100
	sky, horizon := color.RGBA{0xbf, 0xdd, 0xee, 255}, color.RGBA{0xf2, 0xe8, 0xd8, 255}
	sea, band := color.RGBA{0x5f, 0x9e, 0xb0, 255}, color.RGBA{0x2f, 0x5f, 0x72, 255}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		var c color.RGBA
		switch t := float64(y) / h; {
		case t < 0.5:
			c = mix(sky, horizon, t/0.5)
		case t < 0.8:
			c = mix(sea, band, (t-0.5)/0.3*0.5)
		default:
			c = mix(band, sea, (t-0.8)/0.2)
		}
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// paperAndShadow is a warm paper-coloured diagonal gradient with a soft
// shadow along the left edge.
func paperAndShadow() image.Image {
	const w, h = 1400, 1000
	light, dark := color.RGBA{0xfb, 0xf4, 0xe6, 255}, color.RGBA{0xd9, 0xc3, 0xa0, 255}
	shadow := color.RGBA{0x8a, 0x6e, 0x4b, 255}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := mix(light, dark, (float64(x)/w+float64(y)/h)/2)
			if x < 260 {
				c = mix(shadow, c, float64(x)/260)
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}
