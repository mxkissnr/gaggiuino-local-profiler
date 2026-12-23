package ha

import "fmt"

// notifyTextCatalog holds the localized text of the automatic HA pushes GLP
// sends: preheat ready and low stock (#1671), maintenance due (#2587), order
// status and the coffee bar opening or closing. The language is the HA
// instance language (Client.GetHaLanguage), so a German HA user gets German
// text. A body that takes values carries fmt verbs filled by NotifyText.
var notifyTextCatalog = map[string]map[string]string{
	"de": {
		"preheat_title":         "☕ Maschine bereit",
		"preheat_body":          "Aufheizen abgeschlossen — bereit zum Brühen",
		"low_stock_title":       "🫘 Bohne fast leer",
		"low_stock_body":        "%s: nur noch ca. %d g übrig — nachbestellen?",
		"order_accepted_title":  "☕ %s wird zubereitet",
		"order_accepted_body":   "Fertig in ~%d Min!",
		"order_ready_title":     "✓ %s ist fertig!",
		"order_ready_body":      "Hol dir deinen %s ab — guten Genuss!",
		"order_declined_title":  "✕ %s abgelehnt",
		"order_declined_body":   "Deine Bestellung wurde leider abgelehnt.",
		"order_declined_reason": "Grund: %s",
		"shop_soon_title":       "⏳ Kaffee öffnet bald!",
		"shop_soon_body":        "Die Maschine heizt noch auf. Kaffee öffnet in ca. %d Min. — Bestellungen über das Menü Kaffeebar.",
		"shop_open_title":       "☕ Kaffee ist jetzt geöffnet!",
		"shop_open_body":        "Die Maschine ist bereit — Bestellungen über das Menü Kaffeebar aufgeben.",
		"shop_closed_title":     "🚫 Kaffeebar geschlossen",
		"shop_closed_body":      "Die Bestellannahme wurde beendet.",

		"maintenance_due_title":   "Wartung fällig",
		"maintenance_descaling":   "Entkalken",
		"maintenance_backflush":   "Backflush",
		"maintenance_grouphead":   "Gruppenkopf Service",
		"maintenance_gaskets":     "Dichtungen & Siebe",
		"maintenance_waterfilter": "Wasserfilter",
		"maintenance_grinder":     "Mühle %s",
	},
	"en": {
		"preheat_title":         "☕ Machine ready",
		"preheat_body":          "Warm-up complete — ready to brew",
		"low_stock_title":       "🫘 Bean running low",
		"low_stock_body":        "%s: only about %d g left — time to reorder?",
		"order_accepted_title":  "☕ %s is being made",
		"order_accepted_body":   "Ready in ~%d min!",
		"order_ready_title":     "✓ %s is ready!",
		"order_ready_body":      "Pick up your %s — enjoy!",
		"order_declined_title":  "✕ %s declined",
		"order_declined_body":   "Sorry, your order was declined.",
		"order_declined_reason": "Reason: %s",
		"shop_soon_title":       "⏳ Coffee opens soon!",
		"shop_soon_body":        "The machine is still warming up. Coffee opens in about %d min — order from the coffee bar menu.",
		"shop_open_title":       "☕ Coffee is open now!",
		"shop_open_body":        "The machine is ready — order from the coffee bar menu.",
		"shop_closed_title":     "🚫 Coffee bar closed",
		"shop_closed_body":      "Orders are closed.",

		"maintenance_due_title":   "Maintenance due",
		"maintenance_descaling":   "Descaling",
		"maintenance_backflush":   "Backflush",
		"maintenance_grouphead":   "Group Head Service",
		"maintenance_gaskets":     "Gaskets & Screens",
		"maintenance_waterfilter": "Water Filter",
		"maintenance_grinder":     "Grinder %s",
	},
	"it": {
		"preheat_title":         "☕ Macchina pronta",
		"preheat_body":          "Riscaldamento completato — pronta per l’estrazione",
		"low_stock_title":       "🫘 Caffè quasi finito",
		"low_stock_body":        "%s: restano circa %d g — riordinare?",
		"order_accepted_title":  "☕ %s in preparazione",
		"order_accepted_body":   "Pronto tra ~%d min!",
		"order_ready_title":     "✓ %s è pronto!",
		"order_ready_body":      "Ritira il tuo %s — buon caffè!",
		"order_declined_title":  "✕ %s rifiutato",
		"order_declined_body":   "Purtroppo il tuo ordine è stato rifiutato.",
		"order_declined_reason": "Motivo: %s",
		"shop_soon_title":       "⏳ Il caffè apre presto!",
		"shop_soon_body":        "La macchina si sta ancora riscaldando. Il caffè apre tra circa %d min — ordina dal menu del bar.",
		"shop_open_title":       "☕ Il caffè è aperto!",
		"shop_open_body":        "La macchina è pronta — ordina dal menu del bar.",
		"shop_closed_title":     "🚫 Bar chiuso",
		"shop_closed_body":      "Gli ordini sono chiusi.",

		"maintenance_due_title":   "Manutenzione in scadenza",
		"maintenance_descaling":   "Decalcificazione",
		"maintenance_backflush":   "Backflush",
		"maintenance_grouphead":   "Servizio Gruppo",
		"maintenance_gaskets":     "Guarnizioni & Filtri",
		"maintenance_waterfilter": "Filtro acqua",
		"maintenance_grinder":     "Macinacaffè %s",
	},
	"fr": {
		"preheat_title":         "☕ Machine prête",
		"preheat_body":          "Préchauffage terminé — prête à extraire",
		"low_stock_title":       "🫘 Grain presque épuisé",
		"low_stock_body":        "%s : il ne reste qu’environ %d g — recommander ?",
		"order_accepted_title":  "☕ %s en préparation",
		"order_accepted_body":   "Prêt dans ~%d min !",
		"order_ready_title":     "✓ %s est prêt !",
		"order_ready_body":      "Viens chercher ton %s — bonne dégustation !",
		"order_declined_title":  "✕ %s refusé",
		"order_declined_body":   "Désolé, ta commande a été refusée.",
		"order_declined_reason": "Raison : %s",
		"shop_soon_title":       "⏳ Le café ouvre bientôt !",
		"shop_soon_body":        "La machine chauffe encore. Le café ouvre dans environ %d min — commande depuis le menu du bar à café.",
		"shop_open_title":       "☕ Le café est ouvert !",
		"shop_open_body":        "La machine est prête — commande depuis le menu du bar à café.",
		"shop_closed_title":     "🚫 Bar à café fermé",
		"shop_closed_body":      "Les commandes sont fermées.",

		"maintenance_due_title":   "Entretien à faire",
		"maintenance_descaling":   "Détartrage",
		"maintenance_backflush":   "Backflush",
		"maintenance_grouphead":   "Service groupe",
		"maintenance_gaskets":     "Joints & Filtres",
		"maintenance_waterfilter": "Filtre eau",
		"maintenance_grinder":     "Moulin %s",
	},
	"es": {
		"preheat_title":         "☕ Máquina lista",
		"preheat_body":          "Calentamiento completado — lista para extraer",
		"low_stock_title":       "🫘 Grano casi agotado",
		"low_stock_body":        "%s: quedan unos %d g — ¿pedir más?",
		"order_accepted_title":  "☕ %s en preparación",
		"order_accepted_body":   "¡Listo en ~%d min!",
		"order_ready_title":     "✓ ¡%s está listo!",
		"order_ready_body":      "Recoge tu %s — ¡que lo disfrutes!",
		"order_declined_title":  "✕ %s rechazado",
		"order_declined_body":   "Lo sentimos, tu pedido ha sido rechazado.",
		"order_declined_reason": "Motivo: %s",
		"shop_soon_title":       "⏳ ¡El café abre pronto!",
		"shop_soon_body":        "La máquina aún se está calentando. El café abre en unos %d min — pide desde el menú de la cafetería.",
		"shop_open_title":       "☕ ¡El café ya está abierto!",
		"shop_open_body":        "La máquina está lista — pide desde el menú de la cafetería.",
		"shop_closed_title":     "🚫 Cafetería cerrada",
		"shop_closed_body":      "Ya no se aceptan pedidos.",

		"maintenance_due_title":   "Mantenimiento pendiente",
		"maintenance_descaling":   "Descalcificación",
		"maintenance_backflush":   "Backflush",
		"maintenance_grouphead":   "Servicio grupo",
		"maintenance_gaskets":     "Juntas & Filtros",
		"maintenance_waterfilter": "Filtro agua",
		"maintenance_grinder":     "Molinillo %s",
	},
	"nl": {
		"preheat_title":         "☕ Machine gereed",
		"preheat_body":          "Opwarmen voltooid — klaar om te zetten",
		"low_stock_title":       "🫘 Boon bijna op",
		"low_stock_body":        "%s: nog ongeveer %d g over — bijbestellen?",
		"order_accepted_title":  "☕ %s wordt gemaakt",
		"order_accepted_body":   "Klaar over ~%d min!",
		"order_ready_title":     "✓ %s is klaar!",
		"order_ready_body":      "Haal je %s op — geniet ervan!",
		"order_declined_title":  "✕ %s geweigerd",
		"order_declined_body":   "Je bestelling is helaas geweigerd.",
		"order_declined_reason": "Reden: %s",
		"shop_soon_title":       "⏳ Koffie gaat bijna open!",
		"shop_soon_body":        "De machine warmt nog op. Koffie gaat over ongeveer %d min open — bestel via het koffiebarmenu.",
		"shop_open_title":       "☕ Koffie is nu open!",
		"shop_open_body":        "De machine is klaar — bestel via het koffiebarmenu.",
		"shop_closed_title":     "🚫 Koffiebar gesloten",
		"shop_closed_body":      "Bestellen is niet meer mogelijk.",

		"maintenance_due_title":   "Onderhoud nodig",
		"maintenance_descaling":   "Ontkalken",
		"maintenance_backflush":   "Terugspoelen",
		"maintenance_grouphead":   "Groepskop Service",
		"maintenance_gaskets":     "Pakkingen & Zeven",
		"maintenance_waterfilter": "Waterfilter",
		"maintenance_grinder":     "Molen %s",
	},
	"pt": {
		"preheat_title":         "☕ Máquina pronta",
		"preheat_body":          "Aquecimento concluído — pronta para extrair",
		"low_stock_title":       "🫘 Café acabando",
		"low_stock_body":        "%s: restam só cerca de %d g — hora de comprar mais?",
		"order_accepted_title":  "☕ %s em preparação",
		"order_accepted_body":   "Pronto em ~%d min!",
		"order_ready_title":     "✓ %s está pronto!",
		"order_ready_body":      "Busque seu %s — bom café!",
		"order_declined_title":  "✕ %s recusado",
		"order_declined_body":   "Infelizmente seu pedido foi recusado.",
		"order_declined_reason": "Motivo: %s",
		"shop_soon_title":       "⏳ O café abre em breve!",
		"shop_soon_body":        "A máquina ainda está aquecendo. O café abre em cerca de %d min — peça pelo menu da cafeteria.",
		"shop_open_title":       "☕ O café está aberto!",
		"shop_open_body":        "A máquina está pronta — peça pelo menu da cafeteria.",
		"shop_closed_title":     "🚫 Cafeteria fechada",
		"shop_closed_body":      "Os pedidos foram encerrados.",

		"maintenance_due_title":   "Manutenção pendente",
		"maintenance_descaling":   "Descalcificação",
		"maintenance_backflush":   "Backflush",
		"maintenance_grouphead":   "Revisão do grupo",
		"maintenance_gaskets":     "Borrachas e chuveiros",
		"maintenance_waterfilter": "Filtro de água",
		"maintenance_grinder":     "Moinho %s",
	},
}

// NotifyText returns the localized notification text for key in lang, with
// args formatted into it. An unknown language — or a key missing from that
// language — falls back to English; a key absent everywhere yields "".
func NotifyText(lang, key string, args ...any) string {
	table, ok := notifyTextCatalog[lang]
	if !ok {
		table = notifyTextCatalog["en"]
	}
	text, ok := table[key]
	if !ok {
		text = notifyTextCatalog["en"][key]
	}
	if text == "" || len(args) == 0 {
		return text
	}
	return fmt.Sprintf(text, args...)
}
