package ui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

type ageUnit int

const (
	unitSecond ageUnit = iota
	unitMinute
	unitHour
	unitDay
)

const day = 24 * time.Hour

var (
	shortAgeUnits = []string{"s", "m", "h", "d"}
	longAgeUnits  = []string{" s", " min", " h"}
	ageUnitNames  = [][2]string{{"second", "seconds"}, {"minute", "minutes"}, {"hour", "hours"}, {"day", "days"}}
)

func splitAge(d time.Duration) (int, ageUnit) {
	d = max(d, 0)

	switch {
	case d < time.Minute:
		return int(d / time.Second), unitSecond
	case d < time.Hour:
		return int(d / time.Minute), unitMinute
	case d < day:
		return int(d / time.Hour), unitHour
	}

	return int(d / day), unitDay
}

func shortAge(d time.Duration) string {
	count, unit := splitAge(d)

	return strconv.Itoa(count) + shortAgeUnits[unit]
}

func longAge(d time.Duration) string {
	count, unit := splitAge(d)

	if unit == unitDay {
		return unitPhrase(count, unit)
	}

	return strconv.Itoa(count) + longAgeUnits[unit]
}

func relativeAge(d time.Duration) string {
	count, unit := splitAge(d)

	if unit == unitSecond {
		return "just now"
	}

	return unitPhrase(count, unit) + " ago"
}

func unitPhrase(count int, unit ageUnit) string {
	names := ageUnitNames[unit]

	return forge.CountPhrase(count, names[0], names[1])
}

func formatDuration(d time.Duration) string {
	d = d.Round(time.Second)

	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d/time.Second))
	case d < time.Hour:
		return fmt.Sprintf("%dm %02ds", int(d/time.Minute), int(d%time.Minute/time.Second))
	}

	return fmt.Sprintf("%dh %02dm", int(d/time.Hour), int(d%time.Hour/time.Minute))
}
