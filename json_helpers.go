package main

import "encoding/json"

func jsonUnmarshalImpl(b []byte, v any) error {
	return json.Unmarshal(b, v)
}

func jsonMarshalImpl(v any) ([]byte, error) {
	return json.Marshal(v)
}
