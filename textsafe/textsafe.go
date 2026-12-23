// Package textsafe strips from text of others, song names, notes and lyrics,
// the control characters a terminal would act on.
package textsafe

import (
	"reflect"
	"strings"
)

func clean(r rune) rune {
	switch {
	case r == '\n':
		return r
	case r == '\t':
		return ' '
	case r < 0x20 || (r >= 0x7f && r <= 0x9f):
		return -1
	}
	return r
}

// String is s without control characters; line breaks stay.
func String(s string) string { return strings.Map(clean, s) }

// Line is s as part of one row: line breaks become spaces.
func Line(s string) string { return strings.ReplaceAll(String(s), "\n", " ") }

// All cleans, in place, every exported string under the pointer v.
func All(v any) { walk(reflect.ValueOf(v)) }

func walk(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			walk(v.Elem())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			// an embedded type may be unexported and still have exported fields
			if f := v.Type().Field(i); f.IsExported() || f.Anonymous {
				walk(v.Field(i))
			}
		}
	case reflect.Slice, reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return
		}
		for i := range v.Len() {
			walk(v.Index(i))
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			item := reflect.New(v.Type().Elem()).Elem()
			item.Set(v.MapIndex(k))
			walk(item)
			v.SetMapIndex(k, item)
		}
	case reflect.String:
		if v.CanSet() {
			v.SetString(String(v.String()))
		}
	}
}
