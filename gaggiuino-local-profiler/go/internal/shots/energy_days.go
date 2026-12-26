package shots

import "fmt"

// EnergyDay is the energy one machine's own meter counted on one local
// calendar day (#2511), heating up and idling included.
type EnergyDay struct {
	Day     string // YYYY-MM-DD in time.Local
	Wh      float64
	CostEUR *float64 // nil without a price
}

// AddEnergyDay adds wh to machineID's total of day. price is the machine's
// own price per kWh; nil keeps the one already stored.
func (r *Repository) AddEnergyDay(machineID int64, day string, wh float64, price *float64) error {
	_, err := r.db.Exec(`INSERT INTO energy_days (machine_id, day, wh, price_kwh) VALUES (?, ?, ?, ?)
		ON CONFLICT (machine_id, day) DO UPDATE SET
			wh = wh + excluded.wh, price_kwh = COALESCE(excluded.price_kwh, price_kwh)`,
		machineID, day, wh, price)
	if err != nil {
		return fmt.Errorf("shots: adding energy of machine #%d on %s: %w", machineID, day, err)
	}
	return nil
}

// EnergyDays returns the recorded days of machineID (0 = every machine, one
// row per machine and day) from since (YYYY-MM-DD, "" = all), oldest first.
func (r *Repository) EnergyDays(machineID int64, since string) ([]EnergyDay, error) {
	userPrice := userEnergyPrice() // before the rows are open
	rows, err := r.db.Query(`SELECT day, wh, price_kwh FROM energy_days
		WHERE (? = 0 OR machine_id = ?) AND day >= ? ORDER BY day, machine_id`, machineID, machineID, since)
	if err != nil {
		return nil, fmt.Errorf("shots: reading energy days: %w", err)
	}
	defer rows.Close()
	var out []EnergyDay
	for rows.Next() {
		var d EnergyDay
		var price *float64
		if err := rows.Scan(&d.Day, &d.Wh, &price); err != nil {
			return nil, fmt.Errorf("shots: reading energy days: %w", err)
		}
		d.CostEUR = energyCost(d.Wh, userPrice, price)
		out = append(out, d)
	}
	return out, rows.Err()
}
