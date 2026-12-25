// Package climate keeps readings and judges them.
package climate

import (
	"errors"
	"time"
)

// Reading is what one sensor measured.
type Reading struct {
	Sensor      string    `json:"sensor"`
	At          time.Time `json:"at"`
	Temperature float64   `json:"temperature"` // °C
	Humidity    float64   `json:"humidity"`    // %
}

// Check refuses what a working sensor cannot measure.
func (r Reading) Check() error {
	switch {
	case r.Sensor == "" || len(r.Sensor) > 40:
		return errors.New("sensor must have a name of up to 40 characters")
	case r.Temperature < -40 || r.Temperature > 85:
		return errors.New("temperature must be between -40 and 85")
	case r.Humidity < 0 || r.Humidity > 100:
		return errors.New("humidity must be between 0 and 100")
	}
	return nil
}

// Level says how a sensor is doing.
type Level string

const (
	Fine   Level = "fine"
	Warn   Level = "warn"
	Alarm  Level = "alarm"
	Silent Level = "silent"
)

// silentAfter is how long a sensor may say nothing; it sends every minute.
const silentAfter = 10 * time.Minute

// Judge gives the level of the last reading of a sensor.
func Judge(r Reading, now time.Time) Level {
	switch {
	case now.Sub(r.At) > silentAfter:
		return Silent
	case r.Temperature < 5 || r.Temperature > 38:
		return Alarm
	case r.Temperature < 12 || r.Temperature > 32 || r.Humidity < 35 || r.Humidity > 90:
		return Warn
	}
	return Fine
}
