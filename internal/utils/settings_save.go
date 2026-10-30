package utils

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"gopkg.in/yaml.v3"
)

var ErrSaveUnsupported = errors.New("formato de settings sem edição automática")

func SaveLib(dir string, lib entities.Lib) error {
	path, err := findSettingsFile(dir)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var out []byte
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json":
		out, err = saveLibJSON(data, lib)
	case ".yaml", ".yml":
		out, err = saveLibYAML(data, lib)
	default:
		return ErrSaveUnsupported
	}
	if err != nil {
		return fmt.Errorf("editando %s: %w", path, err)
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func saveLibJSON(data []byte, lib entities.Lib) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("o settings não é um objeto JSON")
	}
	var keys []string
	vals := map[string]json.RawMessage{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := kt.(string)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		if _, dup := vals[key]; !dup {
			keys = append(keys, key)
		}
		vals[key] = raw
	}
	libJSON, err := json.Marshal(lib)
	if err != nil {
		return nil, err
	}
	if _, ok := vals["lib"]; !ok {
		keys = append(keys, "lib")
	}
	vals["lib"] = libJSON

	var b bytes.Buffer
	b.WriteString("{\n")
	for i, k := range keys {
		kb, _ := json.Marshal(k)
		b.WriteString("    ")
		b.Write(kb)
		b.WriteString(": ")
		if err := json.Indent(&b, vals[k], "    ", "    "); err != nil {
			return nil, err
		}
		if i < len(keys)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("}\n")
	return b.Bytes(), nil
}

func saveLibYAML(data []byte, lib entities.Lib) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, errors.New("o settings não é um mapa YAML")
	}
	seq := &yaml.Node{}
	if err := seq.Encode(lib); err != nil {
		return nil, err
	}
	found := false
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "lib" {
			seq.HeadComment, seq.LineComment = root.Content[i+1].HeadComment, root.Content[i+1].LineComment
			root.Content[i+1] = seq
			found = true
		}
	}
	if !found {
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "lib"}, seq)
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	enc.Close()
	return b.Bytes(), nil
}
