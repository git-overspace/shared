package config

import (
	"fmt"
	"net/url"
	"reflect"

	"github.com/go-viper/mapstructure/v2"
)

// Encoder задаёт способ сериализации конфигурации.
type Encoder interface {
	// Encode сериализует значения и комментарии, заданные по путям полей через точку.
	Encode(values map[string]any, comments map[string]string) ([]byte, error)
}

// Decoder задаёт способ разбора конфигурации.
type Decoder interface {
	// Decode разбирает документ в карту значений с вложенными картами секций.
	Decode(data []byte) (map[string]any, error)
}

// Encode сериализует структуру конфигурации через переданный кодировщик.
func Encode(cfg any, encoder Encoder) ([]byte, error) {
	if err := validateFieldNames(reflect.TypeOf(cfg)); err != nil {
		return nil, err
	}
	var values map[string]any
	decoder, err := newDecoder(&values, structToMapHook, durationToStringHook, urlToStringHook)
	if err != nil {
		return nil, err
	}
	if err := decoder.Decode(cfg); err != nil {
		return nil, err
	}
	comments := make(map[string]string)
	err = walkConfig(reflect.Indirect(reflect.ValueOf(cfg)), "", func(key string, field reflect.StructField, value reflect.Value) error {
		if value.Kind() == reflect.Pointer && value.Type() != reflect.TypeFor[*url.URL]() && value.Type().Elem().Kind() == reflect.Struct {
			return fmt.Errorf("pointer section %q is not supported", key)
		}
		if comment := field.Tag.Get("comment"); comment != "" {
			comments[key] = comment
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return encoder.Encode(values, comments)
}

// Decode заполняет структуру по указателю cfg, сохраняя отсутствующие в документе поля.
func Decode(data []byte, cfg any, decoder Decoder) error {
	values, err := decoder.Decode(data)
	if err != nil {
		return err
	}
	return decodeValues(values, cfg)
}

func decodeValues(values map[string]any, cfg any) error {
	if err := validateFieldNames(reflect.TypeOf(cfg)); err != nil {
		return err
	}
	mapper, err := newDecoder(cfg,
		mapstructure.StringToTimeDurationHookFunc(),
		stringToURLHook,
	)
	if err != nil {
		return err
	}
	return mapper.Decode(values)
}
