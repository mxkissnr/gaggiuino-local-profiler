package orders

import (
	"context"
	"fmt"
	"log"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/ha"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/jsnum"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// randomToken returns 4 random lowercase base-36 characters, disambiguating
// two orders placed in the same millisecond.
func randomToken(n int) string {
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[rand.Intn(len(alphabet))]
	}
	return string(b)
}

// defaultPrepTime is the fallback minutes per order, used when there's no
// historical completed-order data yet.
const defaultPrepTime = 4.0

// Service composes Repository with the shots/library/machines repositories
// the lifecycle methods cross-call, plus the HA client the
// customer status-change notification (notifyOrderStatus below) needs.
type Service struct {
	repo      *Repository
	shotsRepo *shots.Repository
	libRepo   *library.Repository
	registry  *machines.Registry
	ha        *ha.Client

	// linkMu serialises finding a completed order's shot and claiming it, so
	// two orders completed at the same moment cannot take the same shot.
	linkMu sync.Mutex
}

// NewService wires repo against the cross-domain repositories every
// lifecycle method needs: shotsRepo (fulfillment shot matching + bean-stock
// math), libRepo (bean/milk resolution + stock deduction), registry
// (machine name -> id resolution), haClient (the customer accept/complete/
// decline notification every consumer of AcceptOrder/CompleteOrder/
// DeclineOrder gets for free — #901 code review: this used to be a private
// method on internal/orders' own REST *Handlers, which meant
// any other caller had no way to call it and silently shipped without
// customer notifications).
func NewService(repo *Repository, shotsRepo *shots.Repository, libRepo *library.Repository, registry *machines.Registry, haClient *ha.Client) *Service {
	return &Service{repo: repo, shotsRepo: shotsRepo, libRepo: libRepo, registry: registry, ha: haClient}
}

// notifyOrderStatus is shared by AcceptOrder/CompleteOrder/DeclineOrder
// below, gated by the single notify_order_status toggle (#603). Best-effort
// — fired in a goroutine (fire-and-forget; no caller awaits it). Lives on
// Service (not the REST-only *Handlers it used to be a method of) so every
// caller of these three lifecycle methods — the REST API and any other
// caller alike — gets the same customer notification without having to
// remember to trigger it separately.
//
// text returns the title and body in the given Home Assistant language.
func (s *Service) notifyOrderStatus(order Order, text func(lang string) (title, body string)) {
	if s.ha == nil {
		return
	}
	settings, err := s.repo.GetSettings()
	if err != nil {
		return
	}
	if v, ok := settings["notify_order_status"].(bool); ok && !v {
		return
	}
	svc, _ := order["notifyService"].(string)
	if svc == "" {
		mapping, err := s.repo.GetNotifyMapping()
		if err != nil {
			return
		}
		haUserID, _ := order["haUserId"].(string)
		svc = mapping[haUserID]
	}
	id, _ := order["id"].(string)
	if svc == "" {
		return
	}
	go func() {
		ctx := context.Background()
		title, body := text(s.ha.GetHaLanguage(ctx))
		_ = s.ha.SendNotify(ctx, svc, title, body, id)
	}()
}

// OrderError carries an HTTP status the way ShotService's ErrShotNotFound
// does — handlers.go type-asserts this to pick the response code.
type OrderError struct {
	Status  int
	Message string
}

func (e *OrderError) Error() string { return e.Message }

func newOrderError(status int, message string) *OrderError {
	return &OrderError{Status: status, Message: message}
}

// resolveMachineID (#326) resolves an order's `machine` display name/slug
// into the
// registry's actual numeric id, case-insensitively, falling back to the
// default machine (never 0) when unmatched/empty.
func (s *Service) resolveMachineID(machineName string) (int64, error) {
	fallback := int64(1)
	if def, err := s.registry.GetDefaultMachine(); err == nil && def != nil {
		fallback = def.ID
	} else if err != nil {
		return 0, err
	}
	needle := strings.ToLower(strings.TrimSpace(machineName))
	if needle == "" {
		return fallback, nil
	}
	all, err := s.registry.ListMachines()
	if err != nil {
		return 0, err
	}
	for _, m := range all {
		if strings.ToLower(m.Name) == needle {
			return m.ID, nil
		}
	}
	// The Order Card's machine option also takes the id.
	if id, err := strconv.ParseInt(needle, 10, 64); err == nil {
		for _, m := range all {
			if m.ID == id {
				return m.ID, nil
			}
		}
	}
	return fallback, nil
}

// resolveBeanID (#563) makes a stale/fabricated bean id silently become
// (0, false) rather than failing
// order placement.
func (s *Service) resolveBeanID(raw any) (int64, bool, error) {
	id, ok := jsParseIntAny(raw)
	if !ok {
		return 0, false, nil
	}
	lib, err := s.libRepo.GetLibrary()
	if err != nil {
		return 0, false, err
	}
	for _, b := range lib.Beans {
		if bid, ok := beanIDOf(b); ok && bid == id {
			return id, true, nil
		}
	}
	return 0, false, nil
}

func beanIDOf(b library.Entity) (int64, bool) {
	switch v := b["id"].(type) {
	case int64:
		return v, true
	case float64:
		return int64(v), true
	}
	return 0, false
}

// jsParseIntAny mirrors JS's parseInt over a body/query value; see jsnum.ParseIntAny.
var jsParseIntAny = jsnum.ParseIntAny

// QueueEta is the shape ComputeQueueEta returns.
type QueueEta struct {
	AcceptedRemaining float64                  `json:"acceptedRemaining"`
	PendingCount      int                      `json:"pendingCount"`
	PrepTime          float64                  `json:"prepTime"`
	Positions         map[string]QueuePosition `json:"positions"`
}

// QueuePosition is one entry of ComputeQueueEta's `positions` map.
type QueuePosition struct {
	Position     int `json:"position"`
	SuggestedEta int `json:"suggestedEta"`
}

// ComputeQueueEta(orders, now) is pure over its inputs, no I/O — queue
// position + suggested ETA for every
// pending order, plus a rolling prep-time estimate from the last 10
// completed orders.
func ComputeQueueEta(orders []Order, now time.Time) QueueEta {
	nowMs := float64(now.UnixMilli())

	var accepted, pending []Order
	for _, o := range orders {
		status, _ := o["status"].(string)
		switch status {
		case "accepted":
			accepted = append(accepted, o)
		case "pending":
			pending = append(pending, o)
		}
	}
	sortByCreatedAt(pending)

	var acceptedRemaining float64
	for _, o := range accepted {
		acceptedAt, _ := jsNumber(o["acceptedAt"])
		eta, _ := jsNumber(o["eta"])
		remaining := (acceptedAt + eta*60000 - nowMs) / 60000
		if remaining > 0 {
			acceptedRemaining += remaining
		}
	}

	var recentDone []Order
	for _, o := range orders {
		status, _ := o["status"].(string)
		if status != "done" {
			continue
		}
		if eta, ok := jsNumber(o["eta"]); !ok || eta == 0 {
			continue
		}
		recentDone = append(recentDone, o)
	}
	if len(recentDone) > 10 {
		recentDone = recentDone[len(recentDone)-10:]
	}
	prepTime := defaultPrepTime
	if len(recentDone) > 0 {
		var sum float64
		for _, o := range recentDone {
			eta, _ := jsNumber(o["eta"])
			sum += eta
		}
		prepTime = sum / float64(len(recentDone))
	}

	positions := make(map[string]QueuePosition, len(pending))
	for i, o := range pending {
		id, _ := o["id"].(string)
		suggested := acceptedRemaining + float64(i)*prepTime + prepTime
		suggested = math.Ceil(suggested)
		if suggested < 1 {
			suggested = 1
		}
		if suggested > 60 {
			suggested = 60
		}
		positions[id] = QueuePosition{Position: i + 1, SuggestedEta: int(suggested)}
	}

	return QueueEta{
		AcceptedRemaining: roundTo1(acceptedRemaining),
		PendingCount:      len(pending),
		PrepTime:          roundTo1(prepTime),
		Positions:         positions,
	}
}

func roundTo1(f float64) float64 {
	return math.Round(f*10) / 10
}

func sortByCreatedAt(orders []Order) {
	for i := 1; i < len(orders); i++ {
		for j := i; j > 0; j-- {
			a, _ := jsNumber(orders[j-1]["createdAt"])
			b, _ := jsNumber(orders[j]["createdAt"])
			if a <= b {
				break
			}
			orders[j-1], orders[j] = orders[j], orders[j-1]
		}
	}
}

// PlaceOrderInput mirrors POST /api/orders's request body fields, already
// picked apart by the handler (item/customer presence + menu-item lookup
// are request-shape checks the handler owns — the handler splits route
// validation from PlaceOrder's domain logic).
type PlaceOrderInput struct {
	Item          string
	Note          string
	Customer      string
	NotifyService string
	Variant       string
	Machine       string
	HAUserID      string
	BeanID        any
}

// PlaceOrder builds and persists a new pending order.
func (s *Service) PlaceOrder(in PlaceOrderInput) (Order, error) {
	machineID, err := s.resolveMachineID(in.Machine)
	if err != nil {
		return nil, err
	}
	beanID, hasBeanID, err := s.resolveBeanID(in.BeanID)
	if err != nil {
		return nil, err
	}

	order := Order{
		"id":            fmt.Sprintf("ord_%d_%s", time.Now().UnixMilli(), randomToken(4)),
		"createdAt":     time.Now().UnixMilli(),
		"customer":      truncate(strings.TrimSpace(in.Customer), 50),
		"haUserId":      in.HAUserID,
		"item":          in.Item,
		"variant":       nilIfEmpty(truncate(strings.TrimSpace(in.Variant), 50)),
		"note":          truncate(in.Note, 200),
		"notifyService": nilIfEmpty(notifyServiceOrEmpty(in.NotifyService)),
		"machine":       nilIfEmpty(truncate(strings.TrimSpace(in.Machine), 100)),
		"machineId":     machineID,
		"status":        "pending",
		"eta":           nil, "acceptedAt": nil, "completedAt": nil, "declineReason": nil,
	}
	if hasBeanID {
		order["beanId"] = beanID
	} else {
		order["beanId"] = nil
	}

	if err := s.repo.Insert(order); err != nil {
		return nil, err
	}
	return order, nil
}

func notifyServiceOrEmpty(svc string) string {
	if strings.HasPrefix(svc, "notify.") {
		return truncate(svc, 100)
	}
	return ""
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) > max {
		return string(r[:max])
	}
	return s
}

// AcceptOrder reads and writes only this one order row (#901 code review)
// rather than
// the old whole-queue read-modify-write, which scaled
// every accept/complete/decline with the total size of the active queue.
func (s *Service) AcceptOrder(id string, rawEta any) (Order, error) {
	order, err := s.repo.FindActiveByID(id)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, newOrderError(404, "not found")
	}
	// An explicit `eta: 0` must default to 5, not merely an
	// unparseable/absent value (#901 code review): 0 means "no ETA
	// given" here.
	eta, ok := jsParseIntAny(rawEta)
	if !ok || eta == 0 {
		eta = 5
	}
	if eta < 1 {
		eta = 1
	}
	if eta > 60 {
		eta = 60
	}
	// #1199: claim pending -> accepted atomically; the losing side of a
	// race (or an already-accepted order) gets the same 400 it always did.
	acceptedAt := time.Now().UnixMilli()
	claimed, err := s.repo.ClaimTransition(id, []string{"pending"}, "accepted", acceptedAt, "acceptedAt")
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, newOrderError(400, "not pending")
	}
	order["status"] = "accepted"
	order["eta"] = eta
	order["acceptedAt"] = acceptedAt
	// Write back only the eta: a full-row Save would replay the pre-claim
	// snapshot and could undo a status another transition just claimed (see
	// Repository.UpdateFields).
	if err := s.repo.UpdateFields(id, map[string]any{"eta": eta}); err != nil {
		return nil, err
	}
	item, _ := order["item"].(string)
	s.notifyOrderStatus(order, func(lang string) (string, string) {
		return ha.NotifyText(lang, "order_accepted_title", item), ha.NotifyText(lang, "order_accepted_body", eta)
	})
	return order, nil
}

// orderShotToleranceSec is how far a shot may predate an order's reference
// time and still count as "its" shot: the barista may pull the shot just
// before tapping accept, so the shot's Unix-seconds timestamp can sit
// slightly before acceptedAt. #1197 — without a floor here, completing an
// order with no shot of its own attached an unrelated older shot instead.
const orderShotToleranceSec = 120

// CompleteOrder completes an order: status, milk stock deduction, matching
// the latest shot on the order's own target machine (#326), and writing an
// orderedBy annotation back onto that shot. Each side effect is
// independently best-effort — a failure in one must not stop the order from
// completing.
func (s *Service) CompleteOrder(id string) (Order, error) {
	order, err := s.repo.FindActiveByID(id)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, newOrderError(404, "not found")
	}
	// #1199: claim the transition atomically before any side effect. A second
	// complete of the same order — a double tap, or an automation and the
	// dashboard at the same moment — loses the claim and must not deduct the
	// milk again.
	completedAt := time.Now().UnixMilli()
	claimed, err := s.repo.ClaimTransition(id, []string{"pending", "accepted"}, "done", completedAt, "completedAt")
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, newOrderError(400, "cannot complete")
	}
	// Re-read after the claim: a concurrent AcceptOrder may have won the
	// pending->accepted claim and written acceptedAt between our lookup and
	// our claim. The shot-tolerance window below must use the acceptedAt
	// that actually landed in the row, not the pre-claim snapshot.
	if fresh, ferr := s.repo.FindByID(id); ferr == nil && fresh != nil {
		order = fresh
	}
	order["status"] = "done"
	order["completedAt"] = completedAt

	drink := s.orderedDrink(order)

	// #1197: only a shot at/after (acceptedAt − tolerance) counts as this
	// order's; completing straight from pending has no acceptedAt, so fall
	// back to createdAt. Integers are Unix milliseconds on the order but
	// Unix seconds on the shot, hence the /1000.
	var sinceSec int64
	if refMs, ok := jsNumber(order["acceptedAt"]); ok {
		sinceSec = int64(refMs)/1000 - orderShotToleranceSec
	} else if refMs, ok := jsNumber(order["createdAt"]); ok {
		sinceSec = int64(refMs)/1000 - orderShotToleranceSec
	}
	order["shotId"] = nil
	if shotID, ok := s.linkShot(order, drink, sinceSec); ok {
		order["shotId"] = shotID
	} else if drink.milkMl > 0 {
		if _, _, err := library.DeductMilkByName(s.libRepo, drink.milkName, drink.milkMl); err != nil {
			log.Printf("orders: deducting milk for order %s: %v", id, err)
		}
	}

	// Write back only the shotId: status/completedAt were set atomically by
	// the claim, and a full-row Save would replay the pre-claim snapshot,
	// erasing an accept that won the race (see Repository.UpdateFields).
	if err := s.repo.UpdateFields(id, map[string]any{"shotId": order["shotId"]}); err != nil {
		return nil, err
	}
	item, _ := order["item"].(string)
	s.notifyOrderStatus(order, func(lang string) (string, string) {
		return ha.NotifyText(lang, "order_ready_title", item), ha.NotifyText(lang, "order_ready_body", item)
	})
	return order, nil
}

// orderedDrink is the milk side of an order: its menu item, the milk the
// customer chose and how much of it the drink takes. milkMl is 0 for a drink
// without milk.
type orderedDrink struct {
	menuID   string
	milkName string
	milkID   int64
	milkMl   float64
}

func (s *Service) orderedDrink(order Order) orderedDrink {
	var d orderedDrink
	d.milkName, _ = order["variant"].(string)
	if d.milkName == "" {
		return d
	}
	item, _ := order["item"].(string)
	menu, err := s.repo.GetMenu()
	if err != nil {
		return d
	}
	for _, m := range menu {
		if name, _ := m["name"].(string); name == item {
			d.menuID, _ = m["id"].(string)
			d.milkMl, _ = jsNumber(m["milkMl"])
			break
		}
	}
	if d.milkMl > 0 {
		d.milkID = library.MilkIDByName(s.libRepo, d.milkName)
	}
	return d
}

// linkShot claims the order's shot, the newest one since sinceSec that no other
// order has, and writes orderedBy to it. The drink and its milk go onto the
// shot too, and that books the milk: the shot then knows what was taken, so
// setting or changing the drink there later never takes it twice. A shot whose
// milk is already set has booked it and keeps it. ok is false when no shot was
// claimed.
func (s *Service) linkShot(order Order, drink orderedDrink, sinceSec int64) (shotID int64, ok bool) {
	s.linkMu.Lock()
	defer s.linkMu.Unlock()
	shotID, ok, err := s.shotsRepo.GetLatestUnorderedID(orderMachineID(order), sinceSec)
	if err != nil {
		log.Printf("orders: finding the shot of order %v: %v", order["id"], err)
		return 0, false
	}
	if !ok {
		return 0, false
	}
	if _, err := s.shotsRepo.UpdateAnnotationWithStock(shotID, func(ann map[string]any) error {
		ann["orderedBy"] = map[string]any{
			"customer": order["customer"], "haUserId": order["haUserId"], "orderId": order["id"],
			"item": order["item"], "variant": order["variant"], "note": order["note"],
		}
		if ann["milkType"] == nil && drink.milkID != 0 && drink.menuID != "" {
			ann["drinkType"] = drink.menuID
			ann["milkType"] = float64(drink.milkID)
		}
		return nil
	}); err != nil {
		log.Printf("orders: writing orderedBy for shot %d: %v", shotID, err)
		return 0, false
	}
	return shotID, true
}

// DeclineOrder declines an order with the given reason.
func (s *Service) DeclineOrder(id string, rawReason string) (Order, error) {
	order, err := s.repo.FindActiveByID(id)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, newOrderError(404, "not found")
	}
	// #1199: claim pending|accepted -> declined atomically; only the winner
	// writes the decline reason.
	completedAt := time.Now().UnixMilli()
	claimed, err := s.repo.ClaimTransition(id, []string{"pending", "accepted"}, "declined", completedAt, "completedAt")
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, newOrderError(400, "cannot decline")
	}
	reason := truncate(rawReason, 200)
	order["status"] = "declined"
	order["declineReason"] = reason
	order["completedAt"] = completedAt
	// Only the reason is written back — see AcceptOrder's note above.
	if err := s.repo.UpdateFields(id, map[string]any{"declineReason": reason}); err != nil {
		return nil, err
	}
	item, _ := order["item"].(string)
	s.notifyOrderStatus(order, func(lang string) (string, string) {
		body := ha.NotifyText(lang, "order_declined_body")
		if reason != "" {
			body = ha.NotifyText(lang, "order_declined_reason", reason)
		}
		return ha.NotifyText(lang, "order_declined_title", item), body
	})
	return order, nil
}

// matchesMachine keeps an order when machineIdParam == 0, meaning "no
// filter" (query param omitted).
func matchesMachine(order Order, machineIDParam int64) bool {
	if machineIDParam == 0 {
		return true
	}
	return orderMachineID(order) == machineIDParam
}
