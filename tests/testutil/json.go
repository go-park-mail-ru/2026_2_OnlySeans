package testutil

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/jsoncodec"
)

// CheckJSON verifies the generated codecs against the JSON field tags and
// checks that decoding a second response replaces, rather than appends, lists.
func CheckJSON(t *testing.T, strict bool, models ...any) {
	t.Helper()

	for _, model := range models {
		typ := reflect.TypeOf(model)
		t.Run(typ.Name(), func(t *testing.T) {
			target := reflect.New(typ).Interface()

			err := jsoncodec.Unmarshal([]byte(`{"unexpected":{"items":[1,2]}}`), target)
			if strict {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			require.Error(t, jsoncodec.Unmarshal([]byte(`{"broken":`), target))
			require.NoError(t, jsoncodec.Unmarshal([]byte("null"), target))

			// An unnamed struct retains the field tags but has no generated JSON methods.
			fields := make([]reflect.StructField, typ.NumField())
			for i := range fields {
				fields[i] = typ.Field(i)
				require.True(t, fields[i].IsExported(), "test private embedded fields with explicit JSON fixtures")
			}

			plain := reflect.StructOf(fields)

			for _, size := range []int{-1, 0, 2} {
				value := reflect.New(typ).Elem()
				if size >= 0 {
					fillJSON(t, value, size, 1)
				}

				want, err := json.Marshal(value.Convert(plain).Interface())
				require.NoError(t, err)
				got, err := jsoncodec.Marshal(value.Interface())
				require.NoError(t, err)
				require.JSONEq(t, string(want), string(got))

				decoded := reflect.New(typ).Interface()
				require.NoError(t, jsoncodec.Unmarshal(want, decoded))
				first, err := json.Marshal(decoded)
				require.NoError(t, err)
				require.JSONEq(t, string(want), string(first))
				require.NoError(t, json.Unmarshal(want, decoded))
				encoded, err := json.Marshal(decoded)
				require.NoError(t, err)
				require.JSONEq(t, string(want), string(encoded))

				if size == 2 {
					require.Equal(t, value.Interface(), reflect.ValueOf(decoded).Elem().Interface())
				}
			}
		})
	}
}

// Fill optional fields and nested collections with reproducible values.
func fillJSON(t *testing.T, v reflect.Value, size, seed int) {
	switch v.Interface().(type) {
	case time.Time:
		v.Set(reflect.ValueOf(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)))
		return
	case json.RawMessage:
		v.SetBytes([]byte(`{"id":42}`))
		return
	}

	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fillJSON(t, v.Elem(), size, seed)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Field(i).CanSet() && v.Type().Field(i).Tag.Get("json") != "-" {
				fillJSON(t, v.Field(i), size, seed+i)
			}
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), size, size))

		for i := 0; i < size; i++ {
			fillJSON(t, v.Index(i), size, seed+i)
		}
	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			fillJSON(t, v.Index(i), size, seed+i)
		}
	case reflect.String:
		v.SetString(fmt.Sprintf("Кино %d \"A&B\"\n🎥", seed))
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(int64(seed))
	case reflect.Uint8, reflect.Uint, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(uint64(seed))
	case reflect.Float32, reflect.Float64:
		v.SetFloat(float64(seed) + 0.5)
	default:
		t.Fatalf("unsupported JSON field %s", v.Type())
	}
}
