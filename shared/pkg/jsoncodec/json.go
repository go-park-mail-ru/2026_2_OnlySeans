package jsoncodec

import (
	"encoding/json"
	"reflect"

	"github.com/mailru/easyjson"
	"github.com/mailru/easyjson/jwriter"
)

func Marshal(value any) ([]byte, error) {
	if marshaler, ok := value.(easyjson.Marshaler); ok {
		reflected := reflect.ValueOf(marshaler)
		if reflected.Kind() == reflect.Pointer && reflected.IsNil() {
			return []byte("null"), nil
		}

		writer := jwriter.Writer{}
		marshaler.MarshalEasyJSON(&writer)

		return writer.BuildBytes()
	}

	return json.Marshal(value)
}

func Unmarshal(data []byte, destination any) error {
	if unmarshaler, ok := destination.(easyjson.Unmarshaler); ok {
		return easyjson.Unmarshal(data, unmarshaler)
	}

	return json.Unmarshal(data, destination)
}
