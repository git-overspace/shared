package config

import (
	"bytes"

	toml "github.com/pelletier/go-toml"
)

type tomlFormat struct{}

// Decode разбирает TOML-документ в карту настроек.
func (tomlFormat) Decode(data []byte) (map[string]any, error) {
	tree, err := toml.LoadBytes(data)
	if err != nil {
		return nil, err
	}
	return tree.ToMap(), nil
}

// Encode сериализует настройки и комментарии к ним в TOML.
func (tomlFormat) Encode(values map[string]any, comments map[string]string) ([]byte, error) {
	tree, err := toml.TreeFromMap(values)
	if err != nil {
		return nil, err
	}
	for key, comment := range comments {
		if tree.Has(key) {
			tree.SetWithComment(key, comment, false, tree.Get(key))
		}
	}
	var buffer bytes.Buffer
	if err := toml.NewEncoder(&buffer).Indentation("").CompactComments(true).Encode(tree); err != nil {
		return nil, err
	}
	return bytes.TrimPrefix(buffer.Bytes(), []byte("\n")), nil
}
