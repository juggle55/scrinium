package accounts

import "slices"

// Icon is what the round button of an account shows in place of its letter. The database knows the
// same names, and the browser has the drawings.
type Icon string

const (
	NoIcon     Icon = "" // the letter
	IconHome   Icon = "home"
	IconWork   Icon = "work"
	IconPeople Icon = "people"
	IconFamily Icon = "family"
	IconSchool Icon = "school"
	IconShop   Icon = "shop"
	IconTravel Icon = "travel"
	IconMoney  Icon = "money"
	IconHealth Icon = "health"
	IconSport  Icon = "sport"
	IconMusic  Icon = "music"
	IconStar   Icon = "star"
	IconGlobe  Icon = "globe"
	IconLetter Icon = "letter"
	IconTool   Icon = "tool"
	IconLeaf   Icon = "leaf"
)

// Icons are all of them.
var Icons = []Icon{NoIcon, IconHome, IconWork, IconPeople, IconFamily, IconSchool, IconShop, IconTravel, IconMoney, IconHealth,
	IconSport, IconMusic, IconStar, IconGlobe, IconLetter, IconTool, IconLeaf}

func (i Icon) valid() bool { return slices.Contains(Icons, i) }
