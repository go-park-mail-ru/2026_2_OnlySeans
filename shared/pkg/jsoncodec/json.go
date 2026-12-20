package jsoncodec

import (
	"encoding/json"
	"reflect"

	"github.com/mailru/easyjson"
	"github.com/mailru/easyjson/jwriter"
)

func Marshal(value any) ([]byte, error) {
	marshaler, ok := value.(easyjson.Marshaler)
	if !ok {
		return json.Marshal(value)
	}

	reflected := reflect.ValueOf(marshaler)
	if reflected.Kind() == reflect.Pointer && reflected.IsNil() {
		return []byte("null"), nil
	}

	writer := jwriter.Writer{}
	marshaler.MarshalEasyJSON(&writer)

	return writer.BuildBytes()
}

func Unmarshal(data []byte, destination any) error {
	unmarshaler, ok := destination.(easyjson.Unmarshaler)
	if !ok {
		return json.Unmarshal(data, destination)
	}

	return easyjson.Unmarshal(data, unmarshaler)
}
