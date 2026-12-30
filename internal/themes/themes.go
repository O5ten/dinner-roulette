// Package themes holds the starter list of theme ideas a fresh database is
// seeded with. They are only a starting point: once seeded, the list on the
// site is the one that counts.
package themes

type Idea struct {
	Title       string
	Description string
	Kind        string // "fun" or "stupid"
}

var Starter = []Idea{
	// --- fun --------------------------------------------------------------
	{"Tacokväll deluxe", "Bygg-själv-bord med tre salsor, picklad rödlök och majstortillas.", "fun"},
	{"Svensk husmanskost", "Kalops, pannbiff, rödbetor. Lingon på allt.", "fun"},
	{"Gatumat från en stad", "Lotta en stad — Bangkok, Mexico City, Istanbul — och laga det man äter stående där.", "fun"},
	{"Pizzafabriken", "Degen klar, alla gör sin egen. Barnen bestämmer toppingen på en.", "fun"},
	{"Soppa och bröd", "Två grytor soppa, nybakat bröd, inget mer. Lugn kväll.", "fun"},
	{"Mezebord", "Tjugo små skålar. Hummus, baba ganoush, falafel, tabbouleh.", "fun"},
	{"Dumplingsfabrik", "Alla viker. Ingen klagar på formen.", "fun"},
	{"Grillkväll", "Allt som går att lägga på en grill, inklusive ananas.", "fun"},
	{"Färgtema: grönt", "All mat ska vara grön. Gästerna också, gärna.", "fun"},
	{"Mammas recept", "Varje hushåll tar med ett recept de växte upp med och berättar om det.", "fun"},
	{"Picknick inomhus", "Filt på golvet, mat i korgar, ingen stol.", "fun"},
	{"Frukost till middag", "Pannkakor, ägg, bacon, våfflor. Klockan fem på eftermiddagen.", "fun"},
	{"Säsongens grönsak", "Vad som än är billigast i grönsaksdisken den veckan — i varje rätt.", "fun"},
	{"Curry-battle", "Två currygrytor, blindtest, röstning med kapsyler.", "fun"},
	{"Smörgåstårta och kaffe", "Femtiotalskalas. Finservisen fram.", "fun"},
	{"Långkok", "Något som stått i ugnen sedan lunch. Huset luktar fantastiskt.", "fun"},
	// --- stupid -----------------------------------------------------------
	{"Allt på en pinne", "Grillspett, korv på pinne, glass på pinne. Bestick förbjudna.", "stupid"},
	{"Fel ordning", "Efterrätt först, förrätt sist. Kaffet till huvudrätten.", "stupid"},
	{"Beige mat", "Pommes, pasta, potatismos, kyckling. Ingen färg får förekomma.", "stupid"},
	{"Flygplansmat", "Allt serveras i små aluminiumformar på bricka. Säkerhetsgenomgång innan.", "stupid"},
	{"Bara mat som börjar på P", "Pasta, pesto, potatis, paj, pannacotta, popcorn.", "stupid"},
	{"Barnen bestämmer menyn", "Utan veto. Lycka till.", "stupid"},
	{"Mat från en film", "Ratatouille, Spagetti med köttbullar à la Lady och Lufsen, Harry Potters treacle tart.", "stupid"},
	{"Blindsmak", "Ögonbindel på för huvudrätten. Gissa vad det är.", "stupid"},
	{"Tvåfärgskväll", "Bara svart och vit mat. Bläckfiskpasta och mozzarella.", "stupid"},
	{"Formell galamiddag — i pyjamas", "Tre rätter, tygservetter, levande ljus, mjukisbyxor.", "stupid"},
	{"Hemlig ingrediens", "Gästerna tar med en ingrediens i en papperspåse. Kocken måste använda allt.", "stupid"},
	{"Retro 70-tal", "Aladåb, skinkrulle med sparris, Toast Skagen och fondue.", "stupid"},
	{"Bara saker i burk", "Ingenting färskt. Kreativiteten får ta smällen.", "stupid"},
	{"Mat i fel form", "Köttfärslimpa som tårta, potatismos som glass, gelé som sallad.", "stupid"},
	{"Spinn igen", "Hjulet kunde inte bestämma sig. Laga det du ville från början.", "stupid"},
	{"Fondue-kväll", "Allt doppas i något. Även saker som inte borde.", "stupid"},
}
