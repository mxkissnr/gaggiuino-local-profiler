package library

import (
	"math"
	"strings"
)

// Bean is the typed view of a library bean: the one place that decides how
// each value is read and what stands in for a missing one (#2574). A missing
// or unusable value reads as the zero value.
//
// It is read-only. The stored form stays a JSON object, because a bean may
// carry keys this version does not know, and a write must keep them.
type Bean struct {
	ID         int64
	Name       string
	Roaster    string
	Process    string
	RoastLevel string
	RoastDate  string
	BrewRatio  string
	Region     string
	Origins    []BeanOrigin // the legacy single origin when there is no list
	Flavors    []string
	Decaf      bool
	StockG     *float64 // nil when the stock is not tracked
	PriceEUR   float64
	BrewTempC  float64
	Bags       []Bag
}

// BeanOrigin is one country of a bean; Percent is nil without a share.
type BeanOrigin struct {
	Code    string
	Percent *float64
}

// Bag is one bag of a bean. Its roast date and price are the bean's when it
// has none of its own, and so is the stock of the last bag, for beans from
// before the stock was kept per bag.
type Bag struct {
	ID        int64
	OpenedAt  int64 // ms, 0 when unknown
	SortOrder int64 // place in the queue: its own, else OpenedAt
	RoastDate string
	StockG    *float64
	PriceEUR  float64
	Portions  []FrozenPortion

	// Set only on a bean DecorateBeans returned.
	Current    bool
	RemainingG *float64
}

// FrozenPortion is a set of equal frozen portions of one bag.
type FrozenPortion struct {
	ID       int64
	FrozenAt int64
	ThawedAt int64 // 0 while frozen
	Count    int64 // portions left
	WeightG  float64
}

// ReadBean reads a stored bean; nil gives the zero value.
func ReadBean(e Entity) Bean {
	b := Bean{
		Name:       strOf(e["name"]),
		Roaster:    strOf(e["roaster"]),
		Process:    strOf(e["process"]),
		RoastLevel: strOf(e["roastLevel"]),
		RoastDate:  strOf(e["roastDate"]),
		BrewRatio:  strOf(e["brewRatio"]),
		Region:     strOf(e["region"]),
		Origins:    readOrigins(e),
		Decaf:      boolOf(e["decaf"]),
		StockG:     readGrams(e["stock_g"]),
		PriceEUR:   readAmount(e["price_eur"]),
		BrewTempC:  readAmount(e["brewTempC"]),
	}
	b.ID, _ = idOf(e, "id")
	flavors, _ := e["flavors"].([]any)
	for _, raw := range flavors {
		if f := strings.TrimSpace(strOf(raw)); f != "" {
			b.Flavors = append(b.Flavors, f)
		}
	}
	bags := bagsOf(e)
	for i, raw := range bags {
		bag, ok := raw.(Entity)
		if !ok {
			continue
		}
		g := ReadBag(bag)
		if g.RoastDate == "" {
			g.RoastDate = b.RoastDate
		}
		if g.PriceEUR == 0 {
			g.PriceEUR = b.PriceEUR
		}
		if g.StockG == nil && i == len(bags)-1 {
			g.StockG = b.StockG
		}
		b.Bags = append(b.Bags, g)
	}
	return b
}

// ReadBag reads one stored bag on its own, without the bean's fallbacks.
func ReadBag(e Entity) Bag {
	g := Bag{
		OpenedAt:   msOr0(e, "openedAt"),
		SortOrder:  effectiveSortOrder(e),
		RoastDate:  strOf(e["roastDate"]),
		StockG:     readGrams(e["stock_g"]),
		PriceEUR:   readAmount(e["price_eur"]),
		Current:    e["current"] == true,
		RemainingG: readNumber(e["remainingG"]),
	}
	g.ID, _ = idOf(e, "id")
	portions, _ := e["frozenPortions"].([]any)
	for _, raw := range portions {
		if p, ok := raw.(Entity); ok {
			g.Portions = append(g.Portions, readPortion(p))
		}
	}
	return g
}

func readPortion(e Entity) FrozenPortion {
	p := FrozenPortion{
		FrozenAt: msOr0(e, "frozenAt"),
		ThawedAt: msOr0(e, "thawedAt"),
	}
	if w := readGrams(e["portionWeight_g"]); w != nil {
		p.WeightG = max(*w, 0)
	}
	p.ID, _ = idOf(e, "id")
	count, ok := msOf(e, "remainingCount")
	if !ok {
		count = msOr0(e, "portionCount")
	}
	p.Count = max(count, 0)
	return p
}

// readOrigins lists the bean's countries in the entered order.
func readOrigins(e Entity) []BeanOrigin {
	var out []BeanOrigin
	list, _ := e["origins"].([]any)
	for _, raw := range list {
		m, _ := raw.(Entity)
		if code := strings.TrimSpace(strOf(m["code"])); code != "" {
			out = append(out, BeanOrigin{Code: code, Percent: readNumber(m["percent"])})
		}
	}
	if code := strings.TrimSpace(strOf(e["origin"])); len(out) == 0 && code != "" {
		out = append(out, BeanOrigin{Code: code})
	}
	return out
}

// readGrams reads a weight; older clients could store it as text.
func readGrams(v any) *float64 {
	if f, ok := jsParseFloat(v); ok {
		v = f
	}
	return readNumber(v)
}

// readNumber reads a stored number, nil for none. Text is no number.
func readNumber(v any) *float64 {
	f, ok := scoreBeanFloat(v)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return &f
}

// readAmount reads a positive number, else 0.
func readAmount(v any) float64 {
	if f := readNumber(v); f != nil && *f > 0 {
		return *f
	}
	return 0
}

// BagAt is the index of the bag that was open at atMs: the last one opened by
// then, the first one winning a tie. Before every known bag it is the first
// one. -1 for a bean without bags.
func (b Bean) BagAt(atMs int64) int {
	best := -1
	for i, bag := range b.Bags {
		if bag.OpenedAt <= atMs && (best == -1 || bag.OpenedAt > b.Bags[best].OpenedAt) {
			best = i
		}
	}
	if best == -1 && len(b.Bags) > 0 {
		return 0
	}
	return best
}

// TracksStock reports whether the bean or one of its bags has a stock.
func (b Bean) TracksStock() bool {
	if b.StockG != nil && *b.StockG > 0 {
		return true
	}
	for _, bag := range b.Bags {
		if bag.tracked() {
			return true
		}
	}
	return false
}

func (g Bag) tracked() bool { return g.StockG != nil && *g.StockG > 0 }

// Frozen is the weight and the number of the portions still in the freezer.
func (g Bag) Frozen() (grams float64, count int64) {
	for _, p := range g.Portions {
		if p.ThawedAt == 0 && p.WeightG > 0 {
			grams += float64(p.Count) * p.WeightG
			count += p.Count
		}
	}
	return grams, count
}

// PricePerGram is the bag's price per gram, 0 without a price or a weight.
func (g Bag) PricePerGram() float64 {
	if g.PriceEUR == 0 || !g.tracked() {
		return 0
	}
	return g.PriceEUR / *g.StockG
}
