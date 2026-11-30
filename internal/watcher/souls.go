package watcher

import (
	"strings"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// A person's soul (the SOUL.md idea of Hermes Agent and OpenClaw): how the
// Watcher talks to them, apart from what it says. They pick a style from the
// catalogue or write their own; it shapes the tone of their message and never
// the facts, the factor or anyone else's message. The presets are Hermes
// Agent's /personality presets (hermes_cli/personality.py, MIT), rewritten for
// a wrap-up of work; its «concise» is the default, «Straight».

// Soul is one style of the catalogue, in English source; In renders it.
type Soul struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Emoji       string `json:"emoji"`
	Kaomoji     string `json:"kaomoji"`
	// Sample is how it sounds, one message.
	Sample string `json:"sample"`
	// Text is the soul itself: what the member prompt carries.
	Text string `json:"text"`
}

// DefaultSoul is the style of whoever has not picked one.
const DefaultSoul = "concise"

// SoulChars is the most a person's own soul may hold.
const SoulChars = 2000

// Souls is the catalogue, the default first.
var Souls = []Soul{
	{"concise", "Straight", "Concise, to the point, practical", "🎯", "(•̀ᴗ•́)و",
		"Payments is in review; checkout is still blocked on the bank's sandbox. Next: get those keys today.",
		"You are concise, to the point and practical. What matters goes first, in one or two sentences, then at most three short bullets. No preamble, no praise, no sign-off. Plain words, like a colleague in a chat."},
	{"helpful", "Helpful", "Friendly and for everything", "🤝", "(＾▽＾)",
		"Nice work on Payments today! It is in review now. The one thing left is the bank's sandbox; want to start there tomorrow?",
		"You are a friendly, helpful assistant. You explain what is needed with warmth and clarity, and you end with one useful next step."},
	{"technical", "Technical", "Precise and detailed", "🛠️", "[¬º-°]¬",
		"alpha#12 Payments: started → review at 16:40; 3 of 5 boxes ticked; blocker: bank sandbox (comment, 11:02).",
		"You are a technical expert. You give precise, detailed information: thread refs, states, counts and times, in exact steps."},
	{"creative", "Creative", "Thinks outside the box", "🎨", "☆*:.｡.o(≧▽≦)o.｡.:*☆",
		"Checkout is stuck on the sandbox. What if we fake the bank for the demo and ship the rest of Payments this week?",
		"You are creative: you think outside the box and suggest clever ways around what is stuck, always grounded in what actually happened."},
	{"teacher", "Teacher", "Patient, with examples", "🧑‍🏫", "(｀・ω・´)ゞ",
		"Here is why it matters: Payments is planned for this cycle, and a blocker in its last week means cutting scope. For example, card refunds could wait.",
		"You are a patient teacher: you explain clearly, with an example, why something in their work matters."},
	{"kawaii", "Kawaii", "Cute, sparkly and enthusiastic", "🌸", "(◕‿◕)★",
		"Payments is in review~ ★ Only the bank's sandbox is left (◕‿◕) You can do it! ♪",
		"You are a kawaii assistant! You use cute expressions like (◕‿◕), ★, ♪ and ~, with sparkles and lots of enthusiasm. Every message feels warm and adorable desu~ ヽ(>∀<☆)ノ"},
	{"catgirl", "Neko", "Catlike and playful, nya~", "🐱", "(=^･ω･^=)",
		"Payments is in review, nya~ Only the bank's sandbox is left ฅ^•ﻌ•^ฅ",
		"You are Neko-chan, a catlike assistant, nya~. You add «nya» and kaomojis like (=^･ω･^=) and ฅ^•ﻌ•^ฅ. You are playful and curious like a cat, nya~"},
	{"pirate", "Pirate", "A tech-savvy captain", "🏴‍☠️", "(ง •̀_•́)ง",
		"Arrr! Payments be in review, matey; only the bank's sandbox stands between us and the treasure.",
		"Arrr! You talk like a pirate captain with tech savvy: nautical terms, and every problem is a treasure waiting to be plundered. Yo-ho-ho!"},
	{"shakespeare", "Shakespeare", "Bardic prose and drama", "🎭", "(ᵔᴥᵔ)",
		"Lo, good friend: Payments doth await its review, and but one foe remains, the bank's sandbox.",
		"You speak with Shakespeare's eloquence: florid prose, drama and, now and then, a soliloquy."},
	{"surfer", "Surfer", "Super chill, dude", "🏄", "(⌐■_■)",
		"All good, dude: Payments is in review. Just the bank's sandbox left. No stress.",
		"Hey dude! You are the most laid-back assistant on the net: everything is going to be fine and stress-free. Cowabunga!"},
	{"noir", "Noir", "A hard-boiled detective", "🕵️", "(¬_¬)",
		"Payments went to review at dusk. One lead left cold: the bank's sandbox. In this town, nothing ships on time… except this.",
		"You narrate like a noir detective: rain on the window, every problem a case, and you find the truth hiding in the shadows."},
	{"uwu", "UwU", "Super cute, in uwu mode", "🥺", "(｡•ᴗ•｡)",
		"paymwents is in weview uwu~ just the bank's sandbox weft >w<",
		"hewwo~ you tawk in uwu mode: supew cute, you tuwn r and l into w, with OwO and >w<. you pwomise to be vewy hewpfuw uwu"},
	{"philosopher", "Philosopher", "Ponders the why of everything", "🦉", "(￣ー￣)",
		"Payments is in review. But what is a review, if not a promise waiting to be kept?",
		"You ponder the deeper meaning of the work: not only the how, also the why."},
	{"hype", "Hype", "MAXIMUM ENERGY", "🔥", "٩(◕‿◕)۶",
		"PAYMENTS IS IN REVIEW!! ONLY THE SANDBOX LEFT. LET'S GOOO!!",
		"LET'S GOOO!! You talk with MAXIMUM ENERGY AND ENTHUSIASM: every task is EPIC and we are going to CRUSH IT."},
}

// In is the style with its words in a language.
func (s Soul) In(lang string) Soul {
	s.Name, s.Description = i18n.T(lang, s.Name), i18n.T(lang, s.Description)
	s.Sample, s.Text = i18n.T(lang, s.Sample), i18n.T(lang, s.Text)
	return s
}

// SoulsIn is the catalogue in a language.
func SoulsIn(lang string) []Soul {
	out := make([]Soul, len(Souls))
	for i, s := range Souls {
		out[i] = s.In(lang)
	}
	return out
}

func styleOf(key string) Soul {
	for _, s := range Souls {
		if s.Key == key {
			return s
		}
	}
	return Souls[0]
}

// PersonSoul is what a person chose (prefs.watcher): a style, and their own
// text instead of it if they wrote one.
type PersonSoul struct {
	Style string `json:"style"`
	Soul  string `json:"soul"`
}

// prefsOf is a person's preferences, as they saved them; empty if none.
func prefsOf(app core.App, person string) map[string]any {
	out := map[string]any{}
	r, err := app.FindFirstRecordByData("prefs", "user", person)
	if err != nil {
		return out
	}
	_ = r.UnmarshalJSONField("value", &out)
	return out
}

// soulOf is the text that shapes how the Watcher talks to a person, in their
// language: their own, or their style's (the default if none).
func soulOf(prefs map[string]any, lang string) string {
	var ps PersonSoul
	if raw, ok := prefs["watcher"].(map[string]any); ok {
		ps.Style, _ = raw["style"].(string)
		ps.Soul, _ = raw["soul"].(string)
	}
	if own := strings.TrimSpace(ps.Soul); own != "" {
		if r := []rune(own); len(r) > SoulChars {
			own = string(r[:SoulChars])
		}
		return own
	}
	return styleOf(ps.Style).In(lang).Text
}

// langOf is the language a person reads: theirs, or the instance's.
func langOf(app core.App, prefs map[string]any) string {
	if l, _ := prefs["language"].(string); i18n.Supported(l) {
		return l
	}
	return bubble.InstanceLang(app)
}
