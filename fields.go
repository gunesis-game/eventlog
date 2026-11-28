// docs/code/eventlog.md#fieldsgo

package eventlog

import "github.com/gunesis-game/eventlog/internal/fieldschema"

type Fields []Field

type Field struct {
	selection fieldschema.Selection
}

type primitive interface {
	~string | ~bool |
		~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 |
		~float32 | ~float64
}

func FieldOf[T any, V primitive](selector func(*T) *V) Field {
	return Field{selection: fieldschema.Select[T, *V](fieldschema.RoleValue, selector)}
}

func FieldOfNullable[T any, V primitive](selector func(*T) **V) Field {
	return Field{selection: fieldschema.Select[T, **V](fieldschema.RoleNullable, selector)}
}

func IdentityOf[T any, U ~[16]byte](selector func(*T) *U) Field {
	return Field{selection: fieldschema.Select[T, *U](fieldschema.RoleIdentity, selector)}
}
