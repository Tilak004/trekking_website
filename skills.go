package main

import "net/http"

// The map reading & navigation page: what our leads teach on the trail. Its
// FAQs are shown on the page and published as FAQPage data for search and AI
// answer engines, so both always say the same thing.

const skillsPath = "/map-reading-navigation"

var skillsFAQs = [][2]string{
	{"Where can I learn map reading and navigation near Bangalore?",
		"On a Beyond Expeditions weekend trek from Bangalore. Our trek leads teach compass use, topographical maps, natural navigation, basic first aid and survival skills along the trail, as part of the trek."},
	{"Do I need any experience?",
		"No. We start from the parts of a compass and build up from there. First-time trekkers are welcome on our easy and easy–moderate treks."},
	{"Does it cost extra?",
		"No. It's part of the trek. You learn at rest stops and viewpoints along the way, and the trek price stays the same."},
	{"Do I need to bring a compass or a map?",
		"No, you don't need to. If you have a compass of your own, bring it and we'll show you how to use it."},
	{"Is this a certified course?",
		"No. It's practical, hands-on teaching on a real trail. Our leads learned these skills in the NCC (National Cadet Corps) and have kept learning and using them on treks since."},
	{"What should I do if I get lost on a trek?",
		"Stop where you are and stay calm. Think about where you last saw the group or the trail, look around for landmarks, and then make a plan. Usually that means staying put, keeping warm and dry, saving water and phone battery, and calling out or blowing a whistle so people can find you. We practise exactly this on our treks."},
}

// skillsTrek is a trek to practise on, listed on the page.
type skillsTrek struct{ Name, Slug, Difficulty, Region string }

func (a *App) skillsPage(w http.ResponseWriter, r *http.Request) {
	var list []skillsTrek
	if treks, err := a.listTreks(true); err == nil {
		public, _ := splitTeased(treks)
		for _, t := range public {
			list = append(list, skillsTrek{t.Name, t.Slug, t.Difficulty, t.Region})
		}
	}
	a.render(w, r, "skills.html", map[string]any{"FAQs": skillsFAQs, "Treks": list})
}
