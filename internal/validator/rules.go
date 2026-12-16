package validator

import "regexp"

var PhoneRx = regexp.MustCompile(`^0[79][0-9]{8}$`)

// MaxOrderSantim is ETB 5,000 expressed in santim.
const MaxOrderSantim = 5_000_00
