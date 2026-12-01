package api

import (
	"bytes"
	"fmt"

	"gopkg.in/yaml.v3"
)

// Document is the description of the whole interface: the core's, openapi.yaml, with each module's part put in. A part
// holds what is the module's of the description's lists: tags, paths and shared components.
func Document(parts ...[]byte) ([]byte, error) {
	var whole yaml.Node
	if err := yaml.Unmarshal(OpenAPI, &whole); err != nil {
		return nil, fmt.Errorf("openapi.yaml: %w", err)
	}
	added := false
	for _, part := range parts {
		if len(part) == 0 {
			continue
		}
		var own yaml.Node
		if err := yaml.Unmarshal(part, &own); err != nil {
			return nil, fmt.Errorf("a module's openapi.yaml: %w", err)
		}
		if err := merge(whole.Content[0], own.Content[0], ""); err != nil {
			return nil, err
		}
		added = true
	}
	if !added {
		return OpenAPI, nil
	}
	var out bytes.Buffer
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(2)
	if err := encoder.Encode(&whole); err != nil {
		return nil, err
	}
	return out.Bytes(), encoder.Close()
}

// merge puts what is in from into the same place in into: lists are joined, and so are maps, key by key. Nothing may
// be said twice.
func merge(into, from *yaml.Node, at string) error {
	switch {
	case into.Kind == yaml.SequenceNode && from.Kind == yaml.SequenceNode:
		into.Content = append(into.Content, from.Content...)
		return nil
	case into.Kind != yaml.MappingNode || from.Kind != yaml.MappingNode:
		return fmt.Errorf("a module's description says %s again", at)
	}
	for i := 0; i < len(from.Content); i += 2 {
		key, value := from.Content[i], from.Content[i+1]
		found := false
		for j := 0; j < len(into.Content); j += 2 {
			if into.Content[j].Value == key.Value {
				if err := merge(into.Content[j+1], value, at+"/"+key.Value); err != nil {
					return err
				}
				found = true
				break
			}
		}
		if !found {
			into.Content = append(into.Content, key, value)
		}
	}
	return nil
}
