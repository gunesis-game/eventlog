// docs/code/causal.md#hlcgo

package causal

import (
	"math"
	"time"
)

type Timestamp struct {
	WallMS  int64  `json:"wall_ms"`
	Logical uint32 `json:"logical"`
}

func (t Timestamp) Compare(u Timestamp) int {
	switch {
	case t.WallMS < u.WallMS, t.WallMS == u.WallMS && t.Logical < u.Logical:
		return -1
	case t == u:
		return 0
	default:
		return 1
	}
}

type Clock struct {
	last Timestamp
	now  func() time.Time
}

func NewClock(last Timestamp, now func() time.Time) *Clock {
	if now == nil {
		now = time.Now
	}
	return &Clock{last: last, now: now}
}

func (c *Clock) Observe(t Timestamp) {
	if t.Compare(c.last) == 1 {
		c.last = t
	}
}

func (c *Clock) Tick() Timestamp {
	wall := c.now().UnixMilli()
	switch {
	case wall > c.last.WallMS:
		c.last = Timestamp{WallMS: wall}
	case c.last.Logical == math.MaxUint32:
		c.last = Timestamp{WallMS: c.last.WallMS + 1}
	default:
		c.last.Logical++
	}
	return c.last
}
