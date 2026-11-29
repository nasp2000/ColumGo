// SPDX-License-Identifier: MIT

package store

// Catalogue keys for validation failures. The store stays language-neutral:
// the interface renders Key with the selected i18n catalogue.
const (
	KeyLoftNameRequired     = "store.loft.name.required"
	KeyLoftNotEmpty         = "store.loft.not.empty"
	KeyLoftMissing          = "store.loft.missing"
	KeyContactNameRequired  = "store.contact.name.required"
	KeyContactEntityMissing = "store.contact.entity.missing"
	KeyRingRequired         = "store.ring.required"
	KeyRingInvalid          = "store.ring.invalid"
	KeyRingDuplicate        = "store.ring.duplicate"
	KeySexInvalid           = "store.sex.invalid"
	KeyPrecisionInvalid     = "store.precision.invalid"
	KeyPigeonMissing        = "store.pigeon.missing"
	KeyStatusInvalid        = "store.status.invalid"
)

// Error is a rejected write. Callers use errors.As to read the key and show a
// translated message; Value carries the rejected input when there is one.
type Error struct {
	Key   string
	Value string
	Cause error
}

func (e *Error) Error() string {
	msg := "store: " + e.Key
	if e.Value != "" {
		msg += ": " + e.Value
	}
	if e.Cause != nil {
		msg += ": " + e.Cause.Error()
	}
	return msg
}

// Unwrap keeps the original error available to errors.Is and errors.As.
func (e *Error) Unwrap() error { return e.Cause }

func invalid(key, value string) error {
	return &Error{Key: key, Value: value}
}
