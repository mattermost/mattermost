// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package entities

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	CoreTimeTypeID         = CoreOwner + refSeparator + "time"
	coreTimeRFC3339Pattern = `[0-9]{4}-[0-9]{2}-[0-9]{2}[Tt][0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,9})?(?:[Zz]|[+-][0-9]{2}:[0-9]{2})`

	// Timezone abbreviations match in capitals only, so lowercase words such as et, eat, cat, wit and est are not zones.
	coreTimeZonePattern = `(?-i:(?:UTC|GMT)(?:[+-](?:1[0-4]|0?\d)(?::?[0-5]\d)?)?|Z|CEST|CET|EEST|EET|WEST|WET|BST|EDT|EST|ET|CDT|CST|CT|MDT|MST|MT|PDT|PST|PT|AKDT|AKST|AKT|HST|HT|ADT|AST|NDT|NST|IST|JST|KST|SGT|HKT|PHT|AEDT|AEST|AET|ACDT|ACST|AWST|NZDT|NZST|NZT|BRT|MSK|PKT|ICT|WITA|WIB|WIT|SAST|CAT|WAT|EAT)`

	// Clock + required zone keeps bare times and issue ids from matching.
	// Accepts 16:30 CET, 16.30 CET, 4:30pm CET, 4.30 p.m. CET, 4pm CET, 9:00 am ET.
	coreTimeClockZonePattern = `(?i)(?:(?:[01]?\d|2[0-3])[:.][0-5]\d(?::[0-5]\d)?(?:\s*[ap]\.?m\.?)?|(?:0?[1-9]|1[0-2])(?:[:.][0-5]\d)?\s*[ap]\.?m\.?)\s*` + coreTimeZonePattern

	coreTimeClockEndpointPattern = `(?:[01]?\d|2[0-3])(?:[:.][0-5]\d(?::[0-5]\d)?)?(?:\s*[ap]\.?m\.?)?`

	// Time range + required zone. Accepts 8:00-8:30 pm IST, 8:00-8:30pm IST,
	// 8-9pm ET, 14:00-15:30 CET, 9:00 am ET - 10:00 am ET, 8:00 to 8:30 pm IST.
	coreTimeRangePattern = `(?i)` + coreTimeClockEndpointPattern + `(?:\s*` + coreTimeZonePattern + `)?(?:\s*[-–—]\s*|\s+to\s+)` + coreTimeClockEndpointPattern + `\s*` + coreTimeZonePattern
)

// Fixed offsets for abbreviations that encode standard or daylight-saving time directly.
var coreTimeZoneOffsets = map[string]int{
	"UTC": 0, "GMT": 0, "Z": 0,
	"CET": 3600, "CEST": 7200,
	"EET": 7200, "EEST": 10800,
	"WET": 0, "WEST": 3600, "BST": 3600,
	"EST": -5 * 3600, "EDT": -4 * 3600,
	"CST": -6 * 3600, "CDT": -5 * 3600,
	"MST": -7 * 3600, "MDT": -6 * 3600,
	"PST": -8 * 3600, "PDT": -7 * 3600,
	"AKST": -9 * 3600, "AKDT": -8 * 3600,
	"HST": -10 * 3600,
	"AST": -4 * 3600, "ADT": -3 * 3600,
	"NST": -(3*3600 + 30*60), "NDT": -(2*3600 + 30*60),
	"IST": 5*3600 + 30*60,
	"JST": 9 * 3600, "KST": 9 * 3600,
	"SGT": 8 * 3600, "HKT": 8 * 3600, "PHT": 8 * 3600,
	"AEST": 10 * 3600, "AEDT": 11 * 3600,
	"ACST": 9*3600 + 30*60, "ACDT": 10*3600 + 30*60,
	"AWST": 8 * 3600,
	"NZST": 12 * 3600, "NZDT": 13 * 3600,
	"BRT": -3 * 3600,
	"MSK": 3 * 3600,
	"PKT": 5 * 3600,
	"ICT": 7 * 3600,
	"WIB": 7 * 3600, "WITA": 8 * 3600, "WIT": 9 * 3600,
	"SAST": 2 * 3600, "CAT": 2 * 3600, "WAT": 1 * 3600, "EAT": 3 * 3600,
}

type coreTimeZoneSpec struct {
	iana           string
	fallbackOffset int
}

// Generic regional abbreviations that follow daylight-saving rules on the post's date.
var coreTimeZoneLocations = map[string]coreTimeZoneSpec{
	"ET":  {iana: "America/New_York", fallbackOffset: -5 * 3600},
	"CT":  {iana: "America/Chicago", fallbackOffset: -6 * 3600},
	"MT":  {iana: "America/Denver", fallbackOffset: -7 * 3600},
	"PT":  {iana: "America/Los_Angeles", fallbackOffset: -8 * 3600},
	"AKT": {iana: "America/Anchorage", fallbackOffset: -9 * 3600},
	"HT":  {iana: "Pacific/Honolulu", fallbackOffset: -10 * 3600},
	"AET": {iana: "Australia/Sydney", fallbackOffset: 10 * 3600},
	"NZT": {iana: "Pacific/Auckland", fallbackOffset: 12 * 3600},
}

var coreTimeLocationCache sync.Map

var (
	coreTimeClockZoneRE = regexp.MustCompile(`(?i)^(\d{1,2})(?:[:.](\d{2}))?(?::(\d{2}))?\s*([ap]\.?m\.?)?\s*([A-Za-z]{1,5}(?:[+-]\d{1,2}(?::?\d{2})?)?)$`)
	coreTimeHourPMRE    = regexp.MustCompile(`(?i)^(\d{1,2})\s*([ap]\.?m\.?)\s*([A-Za-z]{1,5}(?:[+-]\d{1,2}(?::?\d{2})?)?)$`)
	coreTimeRangeRE     = regexp.MustCompile(`(?i)^(\d{1,2})(?:[:.](\d{2}))?(?::(\d{2}))?\s*([ap]\.?m\.?)?(?:\s*([A-Za-z]{1,5}(?:[+-]\d{1,2}(?::?\d{2})?)?))?(?:\s*[-–—]\s*|\s+to\s+)(\d{1,2})(?:[:.](\d{2}))?(?::(\d{2}))?\s*([ap]\.?m\.?)?\s*([A-Za-z]{1,5}(?:[+-]\d{1,2}(?::?\d{2})?)?)$`)
	coreTimeUTCOffsetRE = regexp.MustCompile(`^(?:UTC|GMT)([+-])(\d{1,2})(?::?(\d{2}))?$`)
)

func init() {
	ensureCore()
}

func ensureCore() {
	must(AddType(CoreOwner, &model.EntityType{Name: "time", DisplayName: "Time"}))
	must(AddMatcher(CoreOwner, &model.EntityMatcher{Name: "time.rfc3339", Type: "time", Pattern: coreTimeRFC3339Pattern, Boundary: "token"}))
	must(AddMatcher(CoreOwner, &model.EntityMatcher{Name: "time.clock_zone", Type: "time", Pattern: coreTimeClockZonePattern, Boundary: "token"}))
	must(AddMatcher(CoreOwner, &model.EntityMatcher{Name: "time.range", Type: "time", Pattern: coreTimeRangePattern, Boundary: "token"}))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// CoreLookup describes a value using a built-in type. createAt is the post's
// creation time in Unix milliseconds. It dates a clock that names no day.
// Zero means the current time.
func CoreLookup(_ context.Context, typeID, value string, createAt int64) (*model.EntityCard, error) {
	switch typeID {
	case CoreTimeTypeID:
		return coreTimeCard(value, createAt)
	default:
		return nil, fmt.Errorf("unsupported entity")
	}
}

// FormatCoreTimeUTC formats a single instant or range in UTC for entity card display.
func FormatCoreTimeUTC(instant, instantEnd int64) string {
	start := time.UnixMilli(instant).UTC()
	if instantEnd == 0 {
		return start.Format("15:04 MST")
	}
	end := time.UnixMilli(instantEnd).UTC()
	return fmt.Sprintf("%s–%s", start.Format("15:04"), end.Format("15:04 MST"))
}

func coreTimeCard(value string, createAt int64) (*model.EntityCard, error) {
	start, end, isRange, err := parseCoreTimeValue(value, createAt)
	if err != nil {
		return nil, err
	}
	startMillis := start.UTC().UnixMilli()
	var endMillis int64
	if isRange {
		endMillis = end.UTC().UnixMilli()
	}
	blocks, err := json.Marshal([]map[string]any{
		{
			"type": "text",
			"text": fmt.Sprintf("**UTC:** %s", FormatCoreTimeUTC(startMillis, endMillis)),
		},
		{
			"type":      "text",
			"text":      fmt.Sprintf("As written: %s", value),
			"is_subtle": true,
		},
	})
	if err != nil {
		return nil, err
	}
	return &model.EntityCard{
		TypeID:     CoreTimeTypeID,
		Value:      value,
		Title:      "Timestamp",
		Instant:    startMillis,
		InstantEnd: endMillis,
		Blocks:     blocks,
	}, nil
}

func parseCoreTimeValue(value string, createAt int64) (start, end time.Time, isRange bool, err error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, time.Time{}, false, fmt.Errorf("unsupported entity")
	}
	if start, end, err = parseCoreTimeRange(value, createAt); err == nil {
		return start, end, true, nil
	}
	parsed, err := parseCoreTime(value, createAt)
	if err != nil {
		return time.Time{}, time.Time{}, false, err
	}
	return parsed, time.Time{}, false, nil
}

func parseCoreTime(value string, createAt int64) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, fmt.Errorf("unsupported entity")
	}
	normalized := strings.ToUpper(value)
	if parsed, err := time.Parse(time.RFC3339Nano, normalized); err == nil {
		return parsed, nil
	}
	if parsed, err := time.Parse(time.RFC3339, normalized); err == nil {
		return parsed, nil
	}
	if parsed, err := parseCoreTimeClockZone(value, createAt); err == nil {
		return parsed, nil
	}
	return time.Time{}, fmt.Errorf("unsupported entity")
}

type parsedClockEndpoint struct {
	rawHour  int
	minute   int
	second   int
	hasMin   bool
	meridiem string
	zone     string
}

func parseClockEndpoint(hourStr, minStr, secStr, meridiem, zone string) (parsedClockEndpoint, error) {
	hour, err := strconv.Atoi(hourStr)
	if err != nil {
		return parsedClockEndpoint{}, fmt.Errorf("unsupported entity")
	}
	minute := 0
	hasMin := minStr != ""
	if hasMin {
		minute, err = strconv.Atoi(minStr)
		if err != nil || minute < 0 || minute > 59 {
			return parsedClockEndpoint{}, fmt.Errorf("unsupported entity")
		}
	}
	second := 0
	if secStr != "" {
		second, err = strconv.Atoi(secStr)
		if err != nil || second < 0 || second > 59 {
			return parsedClockEndpoint{}, fmt.Errorf("unsupported entity")
		}
	}
	return parsedClockEndpoint{
		rawHour:  hour,
		minute:   minute,
		second:   second,
		hasMin:   hasMin,
		meridiem: normalizeMeridiem(meridiem),
		zone:     strings.ToUpper(zone),
	}, nil
}

func parseCoreTimeRange(value string, createAt int64) (time.Time, time.Time, error) {
	compact := collapseSpaces(value)
	m := coreTimeRangeRE.FindStringSubmatch(compact)
	if m == nil {
		return time.Time{}, time.Time{}, fmt.Errorf("unsupported entity")
	}
	startEp, err := parseClockEndpoint(m[1], m[2], m[3], m[4], m[5])
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	endEp, err := parseClockEndpoint(m[6], m[7], m[8], m[9], m[10])
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	// Require minutes or meridiem on at least one endpoint so bare number ranges like "1-2 ET" do not match.
	if !startEp.hasMin && startEp.meridiem == "" && !endEp.hasMin && endEp.meridiem == "" {
		return time.Time{}, time.Time{}, fmt.Errorf("unsupported entity")
	}
	if startEp.zone == "" {
		startEp.zone = endEp.zone
	}
	startLoc, ok := resolveCoreTimeZone(startEp.zone)
	if !ok {
		return time.Time{}, time.Time{}, fmt.Errorf("unsupported entity")
	}
	endLoc, ok := resolveCoreTimeZone(endEp.zone)
	if !ok {
		return time.Time{}, time.Time{}, fmt.Errorf("unsupported entity")
	}
	ref := time.Now()
	if createAt > 0 {
		ref = time.UnixMilli(createAt)
	}
	startRef := ref.In(startLoc)

	buildPair := func(startHour, endHour int) (time.Time, time.Time) {
		s := time.Date(startRef.Year(), startRef.Month(), startRef.Day(), startHour, startEp.minute, startEp.second, 0, startLoc)
		endRef := s.In(endLoc)
		e := time.Date(endRef.Year(), endRef.Month(), endRef.Day(), endHour, endEp.minute, endEp.second, 0, endLoc)
		return s, e
	}

	switch {
	case startEp.meridiem == "" && endEp.meridiem != "":
		endHour, err := applyMeridiem(endEp.rawHour, endEp.meridiem)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		if startEp.rawHour >= 1 && startEp.rawHour <= 12 {
			var sameHour int
			sameHour, err = applyMeridiem(startEp.rawHour, endEp.meridiem)
			if err != nil {
				return time.Time{}, time.Time{}, err
			}
			s, e := buildPair(sameHour, endHour)
			if e.Equal(s) {
				return time.Time{}, time.Time{}, fmt.Errorf("unsupported entity")
			}
			if e.After(s) {
				return s, e, nil
			}
			var altHour int
			altHour, err = applyMeridiem(startEp.rawHour, oppositeMeridiem(endEp.meridiem))
			if err != nil {
				return time.Time{}, time.Time{}, err
			}
			s, e = buildPair(altHour, endHour)
			if e.Before(s) {
				e = e.AddDate(0, 0, 1)
			}
			if e.Equal(s) {
				return time.Time{}, time.Time{}, fmt.Errorf("unsupported entity")
			}
			return s, e, nil
		}
		startHour, err := applyMeridiem(startEp.rawHour, "")
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		s, e := buildPair(startHour, endHour)
		if e.Equal(s) {
			return time.Time{}, time.Time{}, fmt.Errorf("unsupported entity")
		}
		if e.Before(s) {
			e = e.AddDate(0, 0, 1)
		}
		return s, e, nil

	case startEp.meridiem != "" && endEp.meridiem == "":
		startHour, err := applyMeridiem(startEp.rawHour, startEp.meridiem)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		if endEp.rawHour >= 1 && endEp.rawHour <= 12 {
			var sameHour int
			sameHour, err = applyMeridiem(endEp.rawHour, startEp.meridiem)
			if err != nil {
				return time.Time{}, time.Time{}, err
			}
			s, e := buildPair(startHour, sameHour)
			if e.Equal(s) {
				return time.Time{}, time.Time{}, fmt.Errorf("unsupported entity")
			}
			if e.After(s) {
				return s, e, nil
			}
			var altHour int
			altHour, err = applyMeridiem(endEp.rawHour, oppositeMeridiem(startEp.meridiem))
			if err != nil {
				return time.Time{}, time.Time{}, err
			}
			s, e = buildPair(startHour, altHour)
			if e.Before(s) {
				e = e.AddDate(0, 0, 1)
			}
			if e.Equal(s) {
				return time.Time{}, time.Time{}, fmt.Errorf("unsupported entity")
			}
			return s, e, nil
		}
		endHour, err := applyMeridiem(endEp.rawHour, "")
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		s, e := buildPair(startHour, endHour)
		if e.Equal(s) {
			return time.Time{}, time.Time{}, fmt.Errorf("unsupported entity")
		}
		if e.Before(s) {
			e = e.AddDate(0, 0, 1)
		}
		return s, e, nil

	default:
		startHour, err := applyMeridiem(startEp.rawHour, startEp.meridiem)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		endHour, err := applyMeridiem(endEp.rawHour, endEp.meridiem)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		s, e := buildPair(startHour, endHour)
		if e.Equal(s) {
			return time.Time{}, time.Time{}, fmt.Errorf("unsupported entity")
		}
		if e.Before(s) {
			e = e.AddDate(0, 0, 1)
		}
		return s, e, nil
	}
}

func parseCoreTimeClockZone(value string, createAt int64) (time.Time, error) {
	compact := collapseSpaces(value)
	if m := coreTimeClockZoneRE.FindStringSubmatch(compact); m != nil {
		hour, err := strconv.Atoi(m[1])
		if err != nil {
			return time.Time{}, fmt.Errorf("unsupported entity")
		}
		minute := 0
		if m[2] != "" {
			minute, err = strconv.Atoi(m[2])
			if err != nil {
				return time.Time{}, fmt.Errorf("unsupported entity")
			}
		}
		second := 0
		if m[3] != "" {
			second, err = strconv.Atoi(m[3])
			if err != nil {
				return time.Time{}, fmt.Errorf("unsupported entity")
			}
		}
		meridiem := m[4]
		zone := strings.ToUpper(m[5])
		if meridiem == "" && m[2] == "" {
			return time.Time{}, fmt.Errorf("unsupported entity")
		}
		hour, err = applyMeridiem(hour, meridiem)
		if err != nil {
			return time.Time{}, err
		}
		return clockInZone(hour, minute, second, zone, createAt)
	}
	if m := coreTimeHourPMRE.FindStringSubmatch(compact); m != nil {
		hour, err := strconv.Atoi(m[1])
		if err != nil {
			return time.Time{}, fmt.Errorf("unsupported entity")
		}
		hour, err = applyMeridiem(hour, m[2])
		if err != nil {
			return time.Time{}, err
		}
		return clockInZone(hour, 0, 0, strings.ToUpper(m[3]), createAt)
	}
	return time.Time{}, fmt.Errorf("unsupported entity")
}

func collapseSpaces(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	prevSpace := false
	for _, r := range value {
		if unicode.IsSpace(r) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		prevSpace = false
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func normalizeMeridiem(meridiem string) string {
	return strings.ToLower(strings.ReplaceAll(meridiem, ".", ""))
}

func oppositeMeridiem(meridiem string) string {
	if normalizeMeridiem(meridiem) == "am" {
		return "pm"
	}
	return "am"
}

func applyMeridiem(hour int, meridiem string) (int, error) {
	meridiem = normalizeMeridiem(meridiem)
	switch meridiem {
	case "":
		if hour < 0 || hour > 23 {
			return 0, fmt.Errorf("unsupported entity")
		}
		return hour, nil
	case "am":
		if hour < 1 || hour > 12 {
			return 0, fmt.Errorf("unsupported entity")
		}
		if hour == 12 {
			return 0, nil
		}
		return hour, nil
	case "pm":
		if hour < 1 || hour > 12 {
			return 0, fmt.Errorf("unsupported entity")
		}
		if hour == 12 {
			return 12, nil
		}
		return hour + 12, nil
	default:
		return 0, fmt.Errorf("unsupported entity")
	}
}

func resolveCoreTimeZone(zone string) (*time.Location, bool) {
	zone = strings.ToUpper(strings.TrimSpace(zone))
	if spec, ok := coreTimeZoneLocations[zone]; ok {
		if cached, ok := coreTimeLocationCache.Load(zone); ok {
			return cached.(*time.Location), true
		}
		loc, err := time.LoadLocation(spec.iana)
		if err != nil {
			loc = time.FixedZone(zone, spec.fallbackOffset)
		}
		coreTimeLocationCache.Store(zone, loc)
		return loc, true
	}
	if offset, ok := coreTimeZoneOffsets[zone]; ok {
		return time.FixedZone(zone, offset), true
	}
	if m := coreTimeUTCOffsetRE.FindStringSubmatch(zone); m != nil {
		hours, err := strconv.Atoi(m[2])
		if err != nil || hours > 14 {
			return nil, false
		}
		minutes := 0
		if m[3] != "" {
			minutes, err = strconv.Atoi(m[3])
			if err != nil || minutes > 59 {
				return nil, false
			}
		}
		if hours == 14 && minutes > 0 {
			return nil, false
		}
		offset := hours*3600 + minutes*60
		if m[1] == "-" {
			offset = -offset
		}
		return time.FixedZone(zone, offset), true
	}
	return nil, false
}

func clockInZone(hour, minute, second int, zone string, createAt int64) (time.Time, error) {
	if minute < 0 || minute > 59 || second < 0 || second > 59 {
		return time.Time{}, fmt.Errorf("unsupported entity")
	}
	loc, ok := resolveCoreTimeZone(zone)
	if !ok {
		return time.Time{}, fmt.Errorf("unsupported entity")
	}
	ref := time.Now()
	if createAt > 0 {
		ref = time.UnixMilli(createAt)
	}
	ref = ref.In(loc)
	return time.Date(ref.Year(), ref.Month(), ref.Day(), hour, minute, second, 0, loc), nil
}
