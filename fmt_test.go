package httpfield_test

import (
	"fmt"
	"reflect"
)

// fmtAll prints a value as a log would, in each of the verbs that show its fields.
func fmtAll(v any) string { return fmt.Sprintf("%v|%+v|%#v|%s", v, v, v, v) }

// sizeOf is the size of a type in bytes, which an int of 32 bits makes smaller.
func sizeOf[T any]() uintptr { return reflect.TypeFor[T]().Size() }
