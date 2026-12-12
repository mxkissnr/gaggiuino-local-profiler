package shots

import (
	"fmt"
	"strings"
	"time"
)

// cardTextCatalog holds the share card's and the comparative grind advice's
// localized strings, keyed by language and then by key (#1620). Same shape
// and fallback rules as internal/ha's notification catalog: an unknown
// language — or a key missing from a known language — falls back to English.
var cardTextCatalog = map[string]map[string]string{
	"de": {
		"shot_id":                "Shot #%d",
		"unknown":                "Unbekannt",
		"tier_top":               "Herausragender Shot",
		"tier_great":             "Richtig gut getroffen",
		"tier_solid":             "Solider Shot",
		"tier_dialin":            "Dial-in lohnt sich noch",
		"dose":                   "Dosis",
		"preinfusion":            "Preinfusion",
		"extraction":             "Extraktion",
		"pressure":               "Druck",
		"pump_flow":              "Pumpenfluss",
		"weight_flow":            "Gewichtsfluss",
		"weight":                 "Gewicht",
		"temperature":            "Temperatur",
		"target_pressure":        "Ziel Druck",
		"target_flow":            "Ziel Fluss",
		"target_temperature":     "Ziel Temperatur",
		"dose_yield":             "Dosis → Ausbeute",
		"yield":                  "Ausbeute",
		"ratio":                  "Ratio",
		"duration":               "Dauer",
		"pressure_avg":           "Druck Ø",
		"temperature_avg":        "Temperatur Ø",
		"compare_finer":          "%d Vergleichsshots: Mahlgrad %v → Score %d – feiner mahlen",
		"compare_coarser":        "%d Vergleichsshots: Mahlgrad %v → Score %d – gröber mahlen",
		"compare_ok":             "%d Vergleichsshots bestätigen deinen Mahlgrad (Ø Score %d)",
		"compare_taste_finer":    "%d Vergleichsshots: Mahlgrad %v → Score %d, aber dieser schmeckte sauer – feiner mahlen",
		"compare_taste_coarser":  "%d Vergleichsshots: Mahlgrad %v → Score %d, aber dieser schmeckte bitter – gröber mahlen",
		"compare_taste_hold":     "%d Vergleichsshots: Mahlgrad %v → Score %d, aber dieser schmeckte ausgewogen – Mahlgrad beibehalten",
		"compare_taste_conflict": "%d Vergleichsshots: Mahlgrad %v → Score %d, aber der Geschmack zeigt in die andere Richtung – Mahlgrad lassen und wiederholen",
		"grind_short":            "Bezug zu kurz (%s s) – feiner mahlen",
		"grind_short_slight":     "Bezug etwas kurz (%s s) – leicht feiner mahlen",
		"grind_long":             "Bezug zu lang (%s s) – gröber mahlen",
		"grind_long_slight":      "Bezug etwas lang (%s s) – leicht gröber mahlen",
		"grind_channeling":       "Channeling erkannt – Puck-Vorbereitung (Verteilung & Tamping) prüfen",
		"grind_ok":               "Mahlgrad passt",
		"ratio_high":             "Ratio 1:%s — über dem klassischen Espresso-Fenster (1:1.8–2.2)",
		"ratio_low":              "Ratio 1:%s — unter dem klassischen Espresso-Fenster (1:1.8–2.2)",
		"taste_finer":            "Zeit passt, aber der Shot schmeckte sauer – etwas feiner mahlen",
		"taste_coarser":          "Zeit passt, aber der Shot schmeckte bitter – etwas gröber mahlen",
		"taste_finer_only":       "Der Shot schmeckte sauer – etwas feiner mahlen",
		"taste_coarser_only":     "Der Shot schmeckte bitter – etwas gröber mahlen",
		"taste_conflict":         "%s s und Geschmack zeigen in entgegengesetzte Richtungen – Mahlgrad lassen und Puck-Vorbereitung prüfen",
		"taste_balanced":         "Bei %s s ausgewogen – Mahlgrad beibehalten",
		"taste_thin":             "Zeit passt, aber der Shot schmeckte dünn – erst eine kürzere Ratio oder mehr Dosis versuchen, dann den Mahlgrad ändern",
		"no_extraction":          "Keine Extraktion aufgezeichnet.",
		"aborted":                "Nach %s s abgebrochen – kein Score",
		"grind_phase_time":       "Bezug endete nach Phasenzeit (%s s) – die Zeit sagt nichts über den Mahlgrad",
		"vs_bean":                "ggü. Shot %d, dem letzten mit diesem Profil und dieser Bohne",
		"vs_profile":             "ggü. Shot %d, dem letzten mit diesem Profil",
	},
	"en": {
		"shot_id":                "Shot #%d",
		"unknown":                "Unknown",
		"tier_top":               "Outstanding shot",
		"tier_great":             "Really dialed in",
		"tier_solid":             "Solid shot",
		"tier_dialin":            "Dial-in still worth it",
		"dose":                   "Dose",
		"preinfusion":            "Pre-infusion",
		"extraction":             "Extraction",
		"pressure":               "Pressure",
		"pump_flow":              "Pump flow",
		"weight_flow":            "Weight flow",
		"weight":                 "Weight",
		"temperature":            "Temperature",
		"target_pressure":        "Target pressure",
		"target_flow":            "Target flow",
		"target_temperature":     "Target temperature",
		"dose_yield":             "Dose → Yield",
		"yield":                  "Yield",
		"ratio":                  "Ratio",
		"duration":               "Duration",
		"pressure_avg":           "Pressure Ø",
		"temperature_avg":        "Temperature Ø",
		"compare_finer":          "%d comparable shots: grind %v → score %d — grind finer",
		"compare_coarser":        "%d comparable shots: grind %v → score %d — grind coarser",
		"compare_ok":             "%d comparable shots confirm your grind setting (avg score %d)",
		"compare_taste_finer":    "%d comparable shots: grind %v → score %d, but this one tasted sour — grind finer",
		"compare_taste_coarser":  "%d comparable shots: grind %v → score %d, but this one tasted bitter — grind coarser",
		"compare_taste_hold":     "%d comparable shots: grind %v → score %d, but this one tasted balanced — keep your grind",
		"compare_taste_conflict": "%d comparable shots: grind %v → score %d, but the taste points the other way — keep your grind and repeat",
		"grind_short":            "Shot too short (%s s) — grind finer",
		"grind_short_slight":     "Shot slightly short (%s s) — grind slightly finer",
		"grind_long":             "Shot too long (%s s) — grind coarser",
		"grind_long_slight":      "Shot slightly long (%s s) — grind slightly coarser",
		"grind_channeling":       "Channeling detected — check puck prep (distribution & tamping)",
		"grind_ok":               "Grind setting is good",
		"ratio_high":             "Ratio 1:%s — above the classic espresso window (1:1.8–2.2)",
		"ratio_low":              "Ratio 1:%s — below the classic espresso window (1:1.8–2.2)",
		"taste_finer":            "Time is fine, but it tasted sour — grind slightly finer",
		"taste_coarser":          "Time is fine, but it tasted bitter — grind slightly coarser",
		"taste_finer_only":       "Tasted sour — grind slightly finer",
		"taste_coarser_only":     "Tasted bitter — grind slightly coarser",
		"taste_conflict":         "%s s and the taste point in opposite directions — keep the grind and check your puck prep",
		"taste_balanced":         "Tasted balanced at %s s — keep this grind",
		"taste_thin":             "Time is fine, but it tasted thin — try a lower ratio or more dose before changing the grind",
		"no_extraction":          "No extraction recorded.",
		"aborted":                "Aborted after %s s — not scored",
		"grind_phase_time":       "Shot ended on phase time (%s s) — the time says nothing about the grind",
		"vs_bean":                "vs. Shot %d, the last one with this profile and bean",
		"vs_profile":             "vs. Shot %d, the last one with this profile",
	},
	"es": {
		"shot_id":                "Shot #%d",
		"unknown":                "Desconocido",
		"tier_top":               "Shot excepcional",
		"tier_great":             "Muy bien ajustado",
		"tier_solid":             "Shot sólido",
		"tier_dialin":            "Aún merece la pena ajustar",
		"dose":                   "Dosis",
		"preinfusion":            "Preinfusión",
		"extraction":             "Extracción",
		"pressure":               "Presión",
		"pump_flow":              "Flujo de bomba",
		"weight_flow":            "Flujo de peso",
		"weight":                 "Peso",
		"temperature":            "Temperatura",
		"target_pressure":        "Presión objetivo",
		"target_flow":            "Flujo objetivo",
		"target_temperature":     "Temperatura objetivo",
		"dose_yield":             "Dosis → Rendimiento",
		"yield":                  "Rendimiento",
		"ratio":                  "Ratio",
		"duration":               "Duración",
		"pressure_avg":           "Presión Ø",
		"temperature_avg":        "Temperatura Ø",
		"compare_finer":          "%d shots comparables: molturación %v → score %d — moler más fino",
		"compare_coarser":        "%d shots comparables: molturación %v → score %d — moler más grueso",
		"compare_ok":             "%d shots comparables confirman tu molturación (score medio %d)",
		"compare_taste_finer":    "%d shots comparables: molturación %v → score %d, pero este sabía ácido — moler más fino",
		"compare_taste_coarser":  "%d shots comparables: molturación %v → score %d, pero este sabía amargo — moler más grueso",
		"compare_taste_hold":     "%d shots comparables: molturación %v → score %d, pero este estaba equilibrado — mantén tu molturación",
		"compare_taste_conflict": "%d shots comparables: molturación %v → score %d, pero el sabor apunta al lado contrario — mantén tu molturación y repite",
		"grind_short":            "Shot demasiado corto (%s s) — moler más fino",
		"grind_short_slight":     "Shot ligeramente corto (%s s) — moler ligeramente más fino",
		"grind_long":             "Shot demasiado largo (%s s) — moler más grueso",
		"grind_long_slight":      "Shot ligeramente largo (%s s) — moler ligeramente más grueso",
		"grind_channeling":       "Channeling detectado — revisar preparación del puck",
		"grind_ok":               "La molturación es correcta",
		"ratio_high":             "Ratio 1:%s — por encima de la ventana clásica de espresso (1:1.8–2.2)",
		"ratio_low":              "Ratio 1:%s — por debajo de la ventana clásica de espresso (1:1.8–2.2)",
		"taste_finer":            "El tiempo es correcto, pero sabía ácido — moler un poco más fino",
		"taste_coarser":          "El tiempo es correcto, pero sabía amargo — moler un poco más grueso",
		"taste_finer_only":       "Sabía ácido — moler un poco más fino",
		"taste_coarser_only":     "Sabía amargo — moler un poco más grueso",
		"taste_conflict":         "%s s y el sabor apuntan en direcciones opuestas — mantén la molturación y revisa la preparación del puck",
		"taste_balanced":         "Equilibrado a %s s — mantén esta molturación",
		"taste_thin":             "El tiempo es correcto, pero con poco cuerpo — prueba un ratio menor o más dosis antes de cambiar la molturación",
		"no_extraction":          "No se registró ninguna extracción.",
		"aborted":                "Interrumpido a los %s s — sin puntuación",
		"grind_phase_time":       "El shot terminó por tiempo de fase (%s s) — el tiempo no dice nada de la molienda",
		"vs_bean":                "frente al Shot %d, el último con este perfil y este grano",
		"vs_profile":             "frente al Shot %d, el último con este perfil",
	},
	"fr": {
		"shot_id":                "Shot #%d",
		"unknown":                "Inconnu",
		"tier_top":               "Shot exceptionnel",
		"tier_great":             "Vraiment bien réglé",
		"tier_solid":             "Shot solide",
		"tier_dialin":            "Le réglage vaut encore le coup",
		"dose":                   "Dose",
		"preinfusion":            "Pré-infusion",
		"extraction":             "Extraction",
		"pressure":               "Pression",
		"pump_flow":              "Débit de pompe",
		"weight_flow":            "Débit de poids",
		"weight":                 "Poids",
		"temperature":            "Température",
		"target_pressure":        "Pression cible",
		"target_flow":            "Débit cible",
		"target_temperature":     "Température cible",
		"dose_yield":             "Dose → Rendement",
		"yield":                  "Rendement",
		"ratio":                  "Ratio",
		"duration":               "Durée",
		"pressure_avg":           "Pression Ø",
		"temperature_avg":        "Température Ø",
		"compare_finer":          "%d shots comparables: mouture %v → score %d — moudre plus fin",
		"compare_coarser":        "%d shots comparables: mouture %v → score %d — moudre plus grossier",
		"compare_ok":             "%d shots comparables confirment votre mouture (score moy. %d)",
		"compare_taste_finer":    "%d shots comparables: mouture %v → score %d, mais celui-ci était acide — moudre plus fin",
		"compare_taste_coarser":  "%d shots comparables: mouture %v → score %d, mais celui-ci était amer — moudre plus grossier",
		"compare_taste_hold":     "%d shots comparables: mouture %v → score %d, mais celui-ci était équilibré — gardez votre mouture",
		"compare_taste_conflict": "%d shots comparables: mouture %v → score %d, mais le goût indique le contraire — gardez votre mouture et recommencez",
		"grind_short":            "Shot trop court (%s s) — moudre plus fin",
		"grind_short_slight":     "Shot légèrement court (%s s) — moudre légèrement plus fin",
		"grind_long":             "Shot trop long (%s s) — moudre plus grossier",
		"grind_long_slight":      "Shot légèrement long (%s s) — moudre légèrement plus grossier",
		"grind_channeling":       "Channeling détecté — vérifier la préparation du puck",
		"grind_ok":               "La mouture est bonne",
		"ratio_high":             "Ratio 1:%s — au-dessus de la fenêtre espresso classique (1:1.8–2.2)",
		"ratio_low":              "Ratio 1:%s — en dessous de la fenêtre espresso classique (1:1.8–2.2)",
		"taste_finer":            "Temps correct, mais goût acide — moudre légèrement plus fin",
		"taste_coarser":          "Temps correct, mais goût amer — moudre légèrement plus grossier",
		"taste_finer_only":       "Goût acide — moudre légèrement plus fin",
		"taste_coarser_only":     "Goût amer — moudre légèrement plus grossier",
		"taste_conflict":         "%s s et le goût indiquent des directions opposées — gardez la mouture et vérifiez la préparation du palet",
		"taste_balanced":         "Équilibré à %s s — gardez cette mouture",
		"taste_thin":             "Temps correct, mais peu de corps — essayez un ratio plus court ou plus de dose avant de changer la mouture",
		"no_extraction":          "Aucune extraction enregistrée.",
		"aborted":                "Interrompu après %s s — non noté",
		"grind_phase_time":       "Shot terminé sur le temps de phase (%s s) — la durée ne dit rien de la mouture",
		"vs_bean":                "par rapport au Shot %d, le dernier avec ce profil et ce grain",
		"vs_profile":             "par rapport au Shot %d, le dernier avec ce profil",
	},
	"it": {
		"shot_id":                "Shot #%d",
		"unknown":                "Sconosciuto",
		"tier_top":               "Shot eccezionale",
		"tier_great":             "Davvero centrato",
		"tier_solid":             "Shot solido",
		"tier_dialin":            "Vale ancora la pena tarare",
		"dose":                   "Dose",
		"preinfusion":            "Preinfusione",
		"extraction":             "Estrazione",
		"pressure":               "Pressione",
		"pump_flow":              "Flusso pompa",
		"weight_flow":            "Flusso peso",
		"weight":                 "Peso",
		"temperature":            "Temperatura",
		"target_pressure":        "Pressione target",
		"target_flow":            "Flusso target",
		"target_temperature":     "Temperatura target",
		"dose_yield":             "Dose → Resa",
		"yield":                  "Resa",
		"ratio":                  "Ratio",
		"duration":               "Durata",
		"pressure_avg":           "Pressione Ø",
		"temperature_avg":        "Temperatura Ø",
		"compare_finer":          "%d shot comparabili: macinatura %v → score %d – macinare più fine",
		"compare_coarser":        "%d shot comparabili: macinatura %v → score %d – macinare più grosso",
		"compare_ok":             "%d shot comparabili confermano la macinatura (score medio %d)",
		"compare_taste_finer":    "%d shot comparabili: macinatura %v → score %d, ma questo sapeva di acido – macinare più fine",
		"compare_taste_coarser":  "%d shot comparabili: macinatura %v → score %d, ma questo sapeva di amaro – macinare più grosso",
		"compare_taste_hold":     "%d shot comparabili: macinatura %v → score %d, ma questo era equilibrato – mantieni la macinatura",
		"compare_taste_conflict": "%d shot comparabili: macinatura %v → score %d, ma il gusto indica il contrario – mantieni la macinatura e ripeti",
		"grind_short":            "Shot troppo corto (%s s) — macinare più fine",
		"grind_short_slight":     "Shot leggermente corto (%s s) — macinare leggermente più fine",
		"grind_long":             "Shot troppo lungo (%s s) — macinare più grosso",
		"grind_long_slight":      "Shot leggermente lungo (%s s) — macinare leggermente più grosso",
		"grind_channeling":       "Channeling rilevato — controllare preparazione puck",
		"grind_ok":               "Macinatura corretta",
		"ratio_high":             "Ratio 1:%s — sopra la finestra classica dell'espresso (1:1.8–2.2)",
		"ratio_low":              "Ratio 1:%s — sotto la finestra classica dell'espresso (1:1.8–2.2)",
		"taste_finer":            "Tempo giusto, ma sapeva di acido – macinare leggermente più fine",
		"taste_coarser":          "Tempo giusto, ma sapeva di amaro – macinare leggermente più grosso",
		"taste_finer_only":       "Sapeva di acido – macinare leggermente più fine",
		"taste_coarser_only":     "Sapeva di amaro – macinare leggermente più grosso",
		"taste_conflict":         "%s s e gusto indicano direzioni opposte – mantieni la macinatura e controlla la preparazione del puck",
		"taste_balanced":         "Equilibrato a %s s – mantieni questa macinatura",
		"taste_thin":             "Tempo giusto, ma poco corpo – prova un rapporto più basso o più dose prima di cambiare la macinatura",
		"no_extraction":          "Nessuna estrazione registrata.",
		"aborted":                "Interrotto dopo %s s — nessun punteggio",
		"grind_phase_time":       "Shot terminato per tempo di fase (%s s) — il tempo non dice nulla sulla macinatura",
		"vs_bean":                "rispetto allo Shot %d, l'ultimo con questo profilo e questo grano",
		"vs_profile":             "rispetto allo Shot %d, l'ultimo con questo profilo",
	},
	"nl": {
		"shot_id":                "Shot #%d",
		"unknown":                "Onbekend",
		"tier_top":               "Uitzonderlijke shot",
		"tier_great":             "Echt goed geraakt",
		"tier_solid":             "Solide shot",
		"tier_dialin":            "Afstellen loont nog",
		"dose":                   "Dosis",
		"preinfusion":            "Pre-infusie",
		"extraction":             "Extractie",
		"pressure":               "Druk",
		"pump_flow":              "Pompdebiet",
		"weight_flow":            "Gewichtsdebiet",
		"weight":                 "Gewicht",
		"temperature":            "Temperatuur",
		"target_pressure":        "Doeldruk",
		"target_flow":            "Doeldebiet",
		"target_temperature":     "Doeltemperatuur",
		"dose_yield":             "Dosis → Opbrengst",
		"yield":                  "Opbrengst",
		"ratio":                  "Ratio",
		"duration":               "Duur",
		"pressure_avg":           "Druk Ø",
		"temperature_avg":        "Temperatuur Ø",
		"compare_finer":          "%d vergelijkbare shots: maalgraad %v → score %d — fijner malen",
		"compare_coarser":        "%d vergelijkbare shots: maalgraad %v → score %d — grover malen",
		"compare_ok":             "%d vergelijkbare shots bevestigen je maalgraad (gem. score %d)",
		"compare_taste_finer":    "%d vergelijkbare shots: maalgraad %v → score %d, maar deze smaakte zuur — fijner malen",
		"compare_taste_coarser":  "%d vergelijkbare shots: maalgraad %v → score %d, maar deze smaakte bitter — grover malen",
		"compare_taste_hold":     "%d vergelijkbare shots: maalgraad %v → score %d, maar deze smaakte gebalanceerd — behoud je maalgraad",
		"compare_taste_conflict": "%d vergelijkbare shots: maalgraad %v → score %d, maar de smaak wijst de andere kant op — behoud je maalgraad en herhaal",
		"grind_short":            "Shot te kort (%s s) — fijner malen",
		"grind_short_slight":     "Shot iets te kort (%s s) — iets fijner malen",
		"grind_long":             "Shot te lang (%s s) — grover malen",
		"grind_long_slight":      "Shot iets te lang (%s s) — iets grover malen",
		"grind_channeling":       "Channeling gedetecteerd — puck voorbereiding controleren",
		"grind_ok":               "Maalgraad is goed",
		"ratio_high":             "Ratio 1:%s — boven het klassieke espressovenster (1:1.8–2.2)",
		"ratio_low":              "Ratio 1:%s — onder het klassieke espressovenster (1:1.8–2.2)",
		"taste_finer":            "Tijd is goed, maar smaakte zuur — iets fijner malen",
		"taste_coarser":          "Tijd is goed, maar smaakte bitter — iets grover malen",
		"taste_finer_only":       "Smaakte zuur — iets fijner malen",
		"taste_coarser_only":     "Smaakte bitter — iets grover malen",
		"taste_conflict":         "%s s en smaak wijzen in tegengestelde richting — behoud de maalgraad en controleer de puck-voorbereiding",
		"taste_balanced":         "Gebalanceerd bij %s s — behoud deze maalgraad",
		"taste_thin":             "Tijd is goed, maar smaakte dun — probeer eerst een lagere ratio of meer dosis voordat je de maalgraad wijzigt",
		"no_extraction":          "Geen extractie vastgelegd.",
		"aborted":                "Afgebroken na %s s — geen score",
		"grind_phase_time":       "Shot eindigde op fasetijd (%s s) — de tijd zegt niets over de maalgraad",
		"vs_bean":                "t.o.v. Shot %d, de laatste met dit profiel en deze boon",
		"vs_profile":             "t.o.v. Shot %d, de laatste met dit profiel",
	},
}

// cardMonths holds the abbreviated month names the card's local date prints.
var cardMonths = map[string][]string{
	"de": {"Jan.", "Feb.", "März", "Apr.", "Mai", "Juni", "Juli", "Aug.", "Sept.", "Okt.", "Nov.", "Dez."},
	"en": {"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	"es": {"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"},
	"fr": {"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."},
	"it": {"gen", "feb", "mar", "apr", "mag", "giu", "lug", "ago", "set", "ott", "nov", "dic"},
	"nl": {"jan", "feb", "mrt", "apr", "mei", "jun", "jul", "aug", "sep", "okt", "nov", "dec"},
}

// normalizeCardLang maps a client UI language tag ("de", "de-DE", "DE_de")
// to one of the shipped card languages. Anything unknown becomes English,
// matching the frontend's own TRANSLATIONS fallback.
func normalizeCardLang(lang string) string {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if i := strings.IndexAny(lang, "-_"); i >= 0 {
		lang = lang[:i]
	}
	if _, ok := cardTextCatalog[lang]; ok {
		return lang
	}
	return "en"
}

// cardText returns key's text in lang, falling back to English for an
// unknown language or a missing key.
func cardText(lang, key string) string {
	table, ok := cardTextCatalog[normalizeCardLang(lang)]
	if !ok {
		table = cardTextCatalog["en"]
	}
	text, ok := table[key]
	if !ok {
		text = cardTextCatalog["en"][key]
	}
	return text
}

// cardTextf is cardText with args formatted into it.
func cardTextf(lang, key string, args ...any) string {
	text := cardText(lang, key)
	if text == "" || len(args) == 0 {
		return text
	}
	return fmt.Sprintf(text, args...)
}

// comparisonText is the line naming the compared shot (#2327), the
// shot page's verdict sub line in lang.
func comparisonText(lang string, c *Comparison) string {
	key := "vs_profile"
	if c.SameBean {
		key = "vs_bean"
	}
	return cardTextf(lang, key, c.ShotNumber)
}

// cardDate formats a Unix timestamp in the app's local time zone, with the
// month name in lang. The card uses the same local day as the shot list,
// not the UTC day the old German-only formatter used.
func cardDate(lang string, unixSec int64) string {
	t := time.Unix(unixSec, 0).In(time.Local)
	lang = normalizeCardLang(lang)
	month := cardMonths[lang][int(t.Month())-1]
	switch lang {
	case "de":
		return fmt.Sprintf("%02d. %s %d", t.Day(), month, t.Year())
	case "en":
		return fmt.Sprintf("%s %d, %d", month, t.Day(), t.Year())
	default:
		return fmt.Sprintf("%d %s %d", t.Day(), month, t.Year())
	}
}
