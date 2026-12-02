package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

const homeOfficeKey = "home-office-days-v1"

// HomeOfficeDays returns the days the user worked at home, by year. A year
// without a count has no entry.
func (s *Store) HomeOfficeDays() (map[string]int, error) {
	days := map[string]int{}
	err := s.readSetting(homeOfficeKey, &days)
	return days, err
}

// SaveHomeOfficeDays stores how many days the user worked at home in a year;
// zero removes the year. The limit of the flat rate is applied where the
// amount is computed, so a higher number the user typed stays visible.
func (s *Store) SaveHomeOfficeDays(year, days int) error {
	if year < 2000 || year > 2100 {
		return errors.New("Wähle ein gültiges Jahr.")
	}
	if days < 0 || days > 366 {
		return errors.New("Gib die Zahl der Tage zwischen 0 und 366 ein.")
	}
	all, err := s.HomeOfficeDays()
	if err != nil {
		return err
	}
	if days == 0 {
		delete(all, strconv.Itoa(year))
	} else {
		all[strconv.Itoa(year)] = days
	}
	raw, err := json.Marshal(all)
	if err != nil {
		return fmt.Errorf("home office days: %w", err)
	}
	return s.writeTracked(s.db, homeOfficeKey, raw)
}
