package config

import (
	"errors"
	"net/url"
	"reflect"
	"strings"
	"time"
	"unicode"
)

func structToMapHook(from, to reflect.Value) (any, error) {
	value := reflect.Indirect(from)
	if value.Kind() == reflect.Struct && to.Kind() == reflect.Map {
		// При прямом преобразовании структуры mapstructure пропускает хуки её скалярных полей.
		// Повторное декодирование полученной карты проводит значения через подключённые хуки.
		var values map[string]any
		decoder, err := newDecoder(&values)
		if err != nil {
			return nil, err
		}
		if err := decoder.Decode(value.Interface()); err != nil {
			return nil, err
		}
		return values, nil
	}
	if to.Kind() == reflect.Interface {
		// Задаём тип назначения, чтобы mapstructure преобразовала элементы,
		// а не передала исходную коллекцию или структуру кодировщику.
		switch from.Kind() {
		case reflect.Struct:
			to.Set(reflect.Zero(reflect.TypeFor[map[string]any]()))
		case reflect.Map:
			if !from.IsNil() {
				mapType := from.Type()
				if needsEncoding(mapType.Elem()) {
					mapType = reflect.MapOf(mapType.Key(), reflect.TypeFor[any]())
				}
				to.Set(reflect.MakeMap(mapType))
			}
		case reflect.Slice, reflect.Array:
			if (from.Kind() == reflect.Array || !from.IsNil()) && needsEncoding(from.Type().Elem()) {
				to.Set(reflect.Zero(reflect.TypeFor[[]any]()))
			}
		}
	}
	return from.Interface(), nil
}

func needsEncoding(typ reflect.Type) bool {
	switch typ.Kind() {
	case reflect.Struct, reflect.Interface, reflect.Map, reflect.Slice, reflect.Array:
		return true
	default:
		return typ == reflect.TypeFor[time.Duration]() || typ == reflect.TypeFor[*url.URL]()
	}
}

func durationToStringHook(from, to reflect.Value) (any, error) {
	if from.Type() == reflect.TypeFor[time.Duration]() && (to.Kind() == reflect.String || to.Kind() == reflect.Interface) {
		return from.Interface().(time.Duration).String(), nil
	}
	return from.Interface(), nil
}

func urlToStringHook(from, to reflect.Value) (any, error) {
	if from.Type() == reflect.TypeFor[*url.URL]() && (to.Kind() == reflect.String || to.Kind() == reflect.Interface) {
		if from.IsNil() {
			return "", nil
		}
		return from.Interface().(*url.URL).String(), nil
	}
	return from.Interface(), nil
}

func stringToURLHook(from, to reflect.Value) (any, error) {
	if from.Kind() == reflect.Map && to.Kind() == reflect.Struct {
		// mapstructure разыменовывает заполненные URL до вызова хука; очищаем только переданные поля.
		if err := walkConfig(to, "", func(key string, field reflect.StructField, value reflect.Value) error {
			if value.Type() != reflect.TypeFor[*url.URL]() {
				return nil
			}
			input := from.Interface()
			for _, name := range strings.Split(key, ".") {
				section, ok := input.(map[string]any)
				if !ok {
					return nil
				}
				input, ok = section[name]
				if !ok {
					return nil
				}
			}
			value.SetZero()
			return nil
		}); err != nil {
			return nil, err
		}
	}
	if from.Kind() != reflect.String || to.Type() != reflect.TypeFor[*url.URL]() {
		return from.Interface(), nil
	}
	if from.String() == "" {
		to.SetZero()
		return (*url.URL)(nil), nil
	}
	u, err := url.Parse(from.String())
	if err != nil {
		return nil, errors.New("invalid URL syntax")
	}
	return u, nil
}

func snakeCase(name string) string {
	runes := []rune(name)
	var result strings.Builder
	for i, r := range runes {
		if unicode.IsUpper(r) && i > 0 {
			previous := runes[i-1]
			if unicode.IsLower(previous) || unicode.IsDigit(previous) ||
				(unicode.IsUpper(previous) && i+1 < len(runes) && unicode.IsLower(runes[i+1])) {
				result.WriteByte('_')
			}
		}
		result.WriteRune(unicode.ToLower(r))
	}
	return result.String()
}
