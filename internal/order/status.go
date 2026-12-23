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
	Rejected
	Cancelled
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
	case Rejected:
		return "rejected"
	case Cancelled:
		return "cancelled"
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
	case "rejected":
		return Rejected, nil
	case "cancelled":
		return Cancelled, nil
	default:
		return Status(-1), fmt.Errorf("invalid status string: %s", str)
	}
}

// CanTransitionTo enforces strict unidirectional state progression.
// TEACHING NOTE: Enforcing order workflow rules prevents illegal state jumps
// (e.g., moving an order from "delivered" back to "cooking") [8].
func (s Status) CanTransitionTo(next Status) bool {
	switch s {
	case Placed:
		return next == Accepted || next == Rejected || next == Cancelled
	case Accepted:
		return next == Cooking
	case Cooking:
		return next == OnTheWay
	case OnTheWay:
		return next == Delivered
	default:
		return false
	}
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
