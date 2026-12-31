package postgres

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"reflect"
)

// jsonColumn reads and writes a value as JSON.
type jsonColumn struct{ target any }

func asJSON(target any) jsonColumn { return jsonColumn{target} }

func (c jsonColumn) Value() (driver.Value, error) {
	value := reflect.ValueOf(c.target).Elem()
	if value.Kind() == reflect.Slice && value.IsNil() {
		return "[]", nil
	}
	encoded, err := json.Marshal(c.target)
	return string(encoded), err
}

func (c jsonColumn) Scan(source any) error {
	switch data := source.(type) {
	case []byte:
		return json.Unmarshal(data, c.target)
	case string:
		return json.Unmarshal([]byte(data), c.target)
	default:
		return fmt.Errorf("can't read JSON from %T", source)
	}
}
