package models

import (
	"context"
	"time"

	"localai/internal/engines"
	"localai/internal/fit"
	"localai/internal/hardware"
)

// A window that did not fit may fit another day, when less else is open.
const failureCounts = 24 * time.Hour

// device names the graphics card and its driver, because figures from another one do not hold.
func device(p hardware.Profile) string {
	for _, g := range p.GPUs {
		if g.ID == p.GPU {
			return g.ID + "|" + g.Driver
		}
	}
	return p.CPU.Name
}

// runs returns what was measured on this machine as it is now.
func (h *Hub) runs(ctx context.Context, p hardware.Profile) ([]fit.Measured, error) {
	rows, err := h.o.DB.QueryContext(ctx, `SELECT model_id, place, window, read_tps, output_tps, failed_at FROM model_run WHERE device = ? AND engine = ? ORDER BY measured_at DESC`, device(p), h.o.Version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []fit.Measured
	for rows.Next() {
		var r fit.Measured
		var failed int64
		if err := rows.Scan(&r.Model, &r.On, &r.Context, &r.ReadTPS, &r.OutputTPS, &failed); err != nil {
			return nil, err
		}
		if r.ReadTPS > 0 || r.OutputTPS > 0 {
			out = append(out, r)
		}
		if time.Since(time.UnixMilli(failed)) < failureCounts {
			out = append(out, fit.Measured{Model: r.Model, On: r.On, Context: r.Context, Failed: true})
		}
	}
	return out, rows.Err()
}

// Speed keeps a measured speed. It is meant for engines.Config.OnSpeed. A lost figure only means an estimate stays in use.
func (h *Hub) Speed(s engines.Speed) {
	h.mu.Lock()
	dev := h.device
	h.mu.Unlock()
	// Half of the old figure stays, so that one answer given while the machine was busy does not decide alone.
	_, _ = h.o.DB.Exec(`INSERT INTO model_run (model_id, place, device, engine, window, read_tps, output_tps, measured_at) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)
		ON CONFLICT DO UPDATE SET measured_at = ?8, failed_at = 0,
			read_tps = CASE WHEN ?6 = 0 THEN read_tps WHEN read_tps = 0 THEN ?6 ELSE (read_tps + ?6) / 2 END,
			output_tps = CASE WHEN ?7 = 0 THEN output_tps WHEN output_tps = 0 THEN ?7 ELSE (output_tps + ?7) / 2 END`,
		s.Model, place(s.CPUOnly), dev, h.o.Version, s.Window, s.Read, s.Write, time.Now().UnixMilli())
}

// noteFailure remembers a window that did not fit, so that the next start does not try it again. h.mu is held.
func (h *Hub) noteFailure(model string, window int, cpu bool) {
	now := time.Now().UnixMilli()
	_, _ = h.o.DB.Exec(`INSERT INTO model_run (model_id, place, device, engine, window, failed_at, measured_at) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?6)
		ON CONFLICT DO UPDATE SET failed_at = ?6`, model, place(cpu), h.device, h.o.Version, window, now)
}

func place(cpu bool) fit.Place {
	if cpu {
		return fit.OnCPU
	}
	return fit.OnGPU
}
