package config

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"github.com/go-viper/mapstructure/v2"
)

func newDecoder(output any, hooks ...mapstructure.DecodeHookFunc) (*mapstructure.Decoder, error) {
	return mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		Result:       output,
		Squash:       true,
		MapFieldName: snakeCase,
		MatchName:    func(key, name string) bool { return key == name },
		ErrorUnused:  true,
		DecodeHook:   mapstructure.ComposeDecodeHookFunc(hooks...),
		DecodeNil:    true,
	})
}

// walkConfig обходит секции и поля; встроенные структуры раскрывает на текущем уровне.
func walkConfig(value reflect.Value, prefix string, visit func(string, reflect.StructField, reflect.Value) error) error {
	for i := 0; i < value.NumField(); i++ {
		field := value.Type().Field(i)
		name, options, _ := strings.Cut(field.Tag.Get("mapstructure"), ",")
		if !field.IsExported() || name == "-" {
			continue
		}
		child := value.Field(i)
		squash := field.Anonymous || slices.Contains(strings.Split(options, ","), "squash")
		if child.Kind() == reflect.Struct && squash {
			if err := walkConfig(child, prefix, visit); err != nil {
				return err
			}
			continue
		}
		if name == "" {
			name = snakeCase(field.Name)
		}
		key := prefix + name
		if err := visit(key, field, child); err != nil {
			return err
		}
		if child.Kind() == reflect.Struct {
			if err := walkConfig(child, key+".", visit); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateFieldNames(root reflect.Type) error {
	seen := make(map[reflect.Type]bool)
	var validate func(reflect.Type) error
	var validateSection func(reflect.Type, string, map[string]string, []reflect.Type) error
	validateSection = func(typ reflect.Type, path string, names map[string]string, embedded []reflect.Type) error {
		if slices.Contains(embedded, typ) {
			return fmt.Errorf("recursive squashed configuration field %s", path)
		}
		embedded = append(embedded, typ)
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			name, options, _ := strings.Cut(field.Tag.Get("mapstructure"), ",")
			if !field.IsExported() || name == "-" {
				continue
			}
			if name == "" {
				name = snakeCase(field.Name)
			}
			fieldPath := path + "." + field.Name
			for _, r := range name {
				if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
					return fmt.Errorf("invalid configuration field name %q on %s: expected only letters, digits, or underscores", name, fieldPath)
				}
			}

			fieldType := field.Type
			if fieldType.Kind() == reflect.Pointer {
				fieldType = fieldType.Elem()
			}
			squash := field.Anonymous || slices.Contains(strings.Split(options, ","), "squash")
			if squash && fieldType.Kind() == reflect.Struct {
				if err := validateSection(fieldType, fieldPath, names, embedded); err != nil {
					return err
				}
				continue
			}

			if first, found := names[name]; found {
				return fmt.Errorf("duplicate configuration key %q for %s and %s", name, first, fieldPath)
			}
			names[name] = fieldPath
			if err := validate(field.Type); err != nil {
				return err
			}
		}
		return nil
	}
	validate = func(typ reflect.Type) error {
		if typ == nil || seen[typ] {
			return nil
		}
		seen[typ] = true
		switch typ.Kind() {
		case reflect.Pointer, reflect.Array, reflect.Slice, reflect.Map:
			return validate(typ.Elem())
		case reflect.Struct:
			return validateSection(typ, typ.String(), make(map[string]string), nil)
		}
		return nil
	}
	return validate(root)
}
