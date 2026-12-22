package library

import (
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// #2574: one reader decides what stands in for a value a bag does not have.
func TestReadBean_BagFallsBackToTheBean(t *testing.T) {
	b := ReadBean(Entity{
		"id": int64(1), "roastDate": "2026-01-01", "stock_g": "250", "price_eur": 10.0, "brewTempC": "93",
		"bags": []any{
			Entity{"id": int64(11), "roastDate": "2025-12-01", "price_eur": 20.0},
			Entity{"id": int64(12)},
		},
	})
	first, last := b.Bags[0], b.Bags[1]
	if first.RoastDate != "2025-12-01" || first.PriceEUR != 20 {
		t.Errorf("first bag = %+v, want its own roast date and price", first)
	}
	if first.StockG != nil {
		t.Errorf("first bag stock = %v, the bean's stock belongs to the last bag only", *first.StockG)
	}
	if last.RoastDate != "2026-01-01" || last.PriceEUR != 10 {
		t.Errorf("last bag = %+v, want the bean's roast date and price", last)
	}
	if last.StockG == nil || *last.StockG != 250 {
		t.Errorf("last bag stock = %v, want 250 read from text", last.StockG)
	}
	if b.BrewTempC != 0 {
		t.Errorf("BrewTempC = %v, a temperature stored as text is none", b.BrewTempC)
	}
}

func TestReadBean_NothingStored(t *testing.T) {
	b := ReadBean(nil)
	if b.ID != 0 || b.StockG != nil || b.TracksStock() || b.BagAt(1) != -1 {
		t.Errorf("ReadBean(nil) = %+v, want the zero value", b)
	}
}

func TestBeanBagAt(t *testing.T) {
	b := Bean{Bags: []Bag{{ID: 1, OpenedAt: 2000}, {ID: 2, OpenedAt: 5000}, {ID: 3, OpenedAt: 5000}}}
	for _, c := range []struct {
		name string
		atMs int64
		want int
	}{
		{"before every bag it is the first one", 1000, 0},
		{"the moment a bag is opened", 2000, 0},
		{"between two bags", 4999, 0},
		{"the first of two opened together", 5000, 1},
	} {
		if got := b.BagAt(c.atMs); got != c.want {
			t.Errorf("%s: BagAt(%d) = %d, want %d", c.name, c.atMs, got, c.want)
		}
	}
}

// A shot older than every bag counts to the first bag. That one has no stock
// here, so the dose takes nothing from the other bag's.
func TestComputeBeanRemaining_ShotBeforeEveryBag(t *testing.T) {
	bean := Entity{"id": int64(1), "name": "B", "bags": []any{
		Entity{"id": int64(11), "openedAt": int64(2_000_000)},
		Entity{"id": int64(12), "openedAt": int64(5_000_000), "stock_g": 250.0},
	}}
	id, dose := int64(1), 18.0
	remaining, ok := ComputeBeanRemaining(bean, []shots.AnnotatedDose{{BeanID: &id, Dose: &dose, Timestamp: 1000}}, []Entity{bean})
	if !ok || remaining != 250 {
		t.Errorf("remaining = %v, %v, want 250", remaining, ok)
	}
}
