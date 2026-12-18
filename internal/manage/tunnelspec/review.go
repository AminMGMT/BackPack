package tunnelspec

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// ErrEditCancelled is an edit the operator looked at and did not want.
var ErrEditCancelled = errors.New("edit cancelled; settings unchanged")

// Review, when set, is shown every settings change before it is written, and
// returning false leaves the tunnel as it is. The terminal's Edit menu sets
// it; the panel, the bot and the monitor run in processes where it is nil.
var Review func(changes []Change) bool

// Change is one setting, before and after. Credentials are never in it.
type Change struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// Reviewed asks Review about replacing before with after.
func Reviewed(before, after []byte) error {
	if Review == nil {
		return nil
	}
	changes, err := Changes(before, after)
	if err != nil {
		return err
	}
	if len(changes) > 0 && !Review(changes) {
		return ErrEditCancelled
	}
	return nil
}

// Changes lists the settings that differ between two config files. Comments
// and layout are not settings.
func Changes(before, after []byte) ([]Change, error) {
	flat := func(body []byte) (map[string]any, error) {
		var doc map[string]any
		if _, err := toml.Decode(string(body), &doc); err != nil {
			return nil, fmt.Errorf("config does not parse: %w", err)
		}
		out := map[string]any{}
		var walk func(string, map[string]any)
		walk = func(prefix string, table map[string]any) {
			for key, value := range table {
				if nested, ok := value.(map[string]any); ok {
					walk(prefix+key+".", nested)
				} else {
					out[prefix+key] = value
				}
			}
		}
		walk("", doc)
		return out, nil
	}
	old, err := flat(before)
	if err != nil {
		return nil, err
	}
	next, err := flat(after)
	if err != nil {
		return nil, err
	}
	var fields []string
	for field := range old {
		fields = append(fields, field)
	}
	for field := range next {
		if _, ok := old[field]; !ok {
			fields = append(fields, field)
		}
	}
	slices.Sort(fields)
	var changes []Change
	for _, field := range fields {
		a, had := old[field]
		b, has := next[field]
		if had && has && reflect.DeepEqual(a, b) {
			continue
		}
		changes = append(changes, Change{Field: field, Before: shown(field, a, had), After: shown(field, b, has)})
	}
	return changes, nil
}

// secretWords mark settings whose value is a credential.
var secretWords = []string{"token", "password", "secret", "key", "uuid", "psk", "proxy", "short_id"}

func shown(field string, value any, present bool) string {
	if !present {
		return "(not set)"
	}
	name := strings.ToLower(field)
	for _, word := range secretWords {
		if strings.Contains(name, word) {
			return "(hidden)"
		}
	}
	return fmt.Sprint(value)
}
