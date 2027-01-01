package analytics

import (
	"math"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
)

// The bean comparison's bean facts and better marks (#2388), read from the
// library beans as GET /api/library serves them, so the comparison and the
// bean sheet show the same roast age, band and grams.

// BeansFunc returns the library's beans decorated like GET /api/library
// serves them (library.DecorateBeans: stock, bag status, freshness).
type BeansFunc func(lib library.Library) ([]library.Entity, error)

// CompareBetter names the side with the better value per row: "a", "b", or
// null on a tie or a missing value. The browser marks it with a dot.
type CompareBetter struct {
	AvgScore     *string `json:"avgScore"`
	Best         *string `json:"best"`
	Rating       *string `json:"rating"`
	FirstGood    *string `json:"firstGood"`
	Freshness    *string `json:"freshness"`
	PricePerShot *string `json:"pricePerShot"`
}

// withBeanFacts fills both sides' bean facts and the better marks.
func withBeanFacts(c *BeanComparison, beanA, beanB library.Entity) {
	beanFacts(&c.A, beanA)
	beanFacts(&c.B, beanB)
	c.Better = betterOf(c.A, c.B)
}

// beanByID finds a decorated bean by its library id, else nil.
func beanByID(beans []library.Entity, id int64) library.Entity {
	for _, bean := range beans {
		if int64Of(bean["id"]) == id {
			return bean
		}
	}
	return nil
}

// beanFacts reads one side's bean facts: the price of a shot at the side's
// mean dose, the grams left, the roast age and its freshness band.
func beanFacts(side *CompareSide, bean library.Entity) {
	if bean == nil {
		return
	}
	side.PricePerShot = pricePerShot(bean, side.Dose)
	if g, ok := numberOf(bean["remainingG"]); ok {
		v := max(0, roundInt(g))
		side.GramsLeft = &v
	}
	if f, ok := bean["freshness"].(*library.Freshness); ok && f != nil {
		days, state := f.AgeDays, f.State
		side.RoastAgeDays = &days
		side.Freshness = &state
	}
}

// pricePerShot is the bag's price per gram times dose, rounded to cents. The
// bag is the current one, else the next full one in queue order (the bag the
// shelf's stock line describes). Nil without a price, a bag weight or a dose.
func pricePerShot(bean library.Entity, dose *float64) *float64 {
	bag := priceBag(library.ReadBean(bean))
	if bag == nil || bag.PricePerGram() == 0 || dose == nil || *dose <= 0 {
		return nil
	}
	v := math.Floor(bag.PricePerGram()*(*dose)*100+0.5) / 100
	return &v
}

// priceBag is the decorated bean's current bag, else its first upcoming bag
// (a tracked bag with grams left, or an untracked only bag) in queue order;
// nil when there is none.
func priceBag(bean library.Bean) *library.Bag {
	var next *library.Bag
	for i := range bean.Bags {
		bag := &bean.Bags[i]
		if bag.Current {
			return bag
		}
		if bag.RemainingG == nil && len(bean.Bags) != 1 || bag.RemainingG != nil && *bag.RemainingG <= 0 {
			continue
		}
		if next == nil || bag.SortOrder < next.SortOrder {
			next = bag
		}
	}
	return next
}

// numberOf reads a decorated number: float64 from JSON, int64 or int from a
// handler that built it.
func numberOf(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	}
	return 0, false
}

// betterOf marks the better side per row: the higher mean score, best score
// and rating, fewer tries to a good shot, the fresher roast and the cheaper
// shot.
func betterOf(a, b CompareSide) CompareBetter {
	return CompareBetter{
		AvgScore:     betterSide(floatOfInt(a.AvgScore), floatOfInt(b.AvgScore), true),
		Best:         betterSide(floatOfInt(a.Best), floatOfInt(b.Best), true),
		Rating:       betterSide(a.Rating, b.Rating, true),
		FirstGood:    betterSide(floatOfInt(a.FirstGood), floatOfInt(b.FirstGood), false),
		Freshness:    betterSide(freshnessRank(a.Freshness), freshnessRank(b.Freshness), false),
		PricePerShot: betterSide(a.PricePerShot, b.PricePerShot, false),
	}
}

// betterSide is "a" or "b" for the better of two values (higher or lower
// wins), nil when either is missing or both are equal.
func betterSide(a, b *float64, higherWins bool) *string {
	if a == nil || b == nil || *a == *b {
		return nil
	}
	side := "b"
	if (*a > *b) == higherWins {
		side = "a"
	}
	return &side
}

// freshnessRank orders the bands for the better mark: the peak beats almost
// ready or fading, which beat degassing or old. Lower is better.
func freshnessRank(state *string) *float64 {
	if state == nil {
		return nil
	}
	rank := 2.0
	switch *state {
	case "peak":
		rank = 0
	case "almost", "fading":
		rank = 1
	}
	return &rank
}
