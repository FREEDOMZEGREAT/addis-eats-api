package order

import (
	"encoding/json"
	"fmt"
)

type Status int

const (
	Placed Status = iota
	Accepted
	Cooking
	OnTheWay
	Delivered
)

func (s Status) String() string {
	switch s {
	case Placed:
		return "placed"
	case Accepted:
		return "accepted"
	case Cooking:
		return "cooking"
	case OnTheWay:
		return "on_the_way"
	case Delivered:
		return "delivered"
	default:
		return "unknown"
	}
}

func ParseStatus(str string) (Status, error) {
	switch str {
	case "placed":
		return Placed, nil
	case "accepted":
		return Accepted, nil
	case "cooking":
		return Cooking, nil
	case "on_the_way":
		return OnTheWay, nil
	case "delivered":
		return Delivered, nil
	default:
		return Status(-1), fmt.Errorf("invalid status string: %s", str)
	}
}

// CanTransitionTo enforces strict unidirectional state progression.
// TEACHING NOTE: Enforcing order workflow rules prevents illegal state jumps
// (e.g., moving an order from "delivered" back to "cooking") [8].
func (s Status) CanTransitionTo(next Status) bool {
	return next == s+1
}

func (s Status) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.String())
}
func (s *Status) UnmarshalJSON(b []byte) error {
	var str string
	if err := json.Unmarshal(b, &str); err != nil {
		return err
	}
	st, err := ParseStatus(str)
	if err != nil {
		return err
	}
	*s = st
	return nil
}
