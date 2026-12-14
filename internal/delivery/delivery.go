package delivery

import "errors"

// ErrUnservedArea is returned when Addis Eats does not deliver to the area.
var ErrUnservedArea = errors.New("delivery area not served")

var feeTable = map[string]int{
	"Bole":      3000,
	"Megenagna": 4500,
	"Piassa":    2500,
	"Kazanchis": 2500,
	"Gerji":     3500,
}

func FeeSantim(area string) (int, error) {
	fee, ok := feeTable[area]
	if !ok {
		return 0, ErrUnservedArea
	}
	return fee, nil
}
