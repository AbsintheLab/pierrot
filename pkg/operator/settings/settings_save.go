package settings

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"gopkg.in/yaml.v3"
)

// SaveLib writes lib into the settings file found in dir and keeps the rest of
// the file as close as possible to what the author wrote. In JSON the keys stay
// in their original order and the file is re-indented with four spaces. YAML is
// edited through its node tree, so comments survive and the lib key keeps its
// own. XML is never edited and returns errors.ErrSaveUnsupported. The new
// content is written to a temporary file and renamed over the original, so an
// interrupted write cannot leave half a settings file behind.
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
		return errors.ErrSaveUnsupported
	}
	if err != nil {
		return errors.EditSettings(path, err)
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func saveLibJSON(data []byte, lib entities.Lib) ([]byte, error) {
	keys, vals, err := jsonObjectFields(data)
	if err != nil {
		return nil, err
	}
	libJSON, err := json.Marshal(lib)
	if err != nil {
		return nil, err
	}
	if _, ok := vals["lib"]; !ok {
		keys = append(keys, "lib")
	}
	vals["lib"] = libJSON
	return indentJSONObject(keys, vals)
}

func jsonObjectFields(data []byte) ([]string, map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, nil, errors.SettingsNotJSONObject()
	}
	var keys []string
	vals := map[string]json.RawMessage{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		key, _ := kt.(string)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, nil, err
		}
		if _, dup := vals[key]; !dup {
			keys = append(keys, key)
		}
		vals[key] = raw
	}
	return keys, vals, nil
}

func indentJSONObject(keys []string, vals map[string]json.RawMessage) ([]byte, error) {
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
		return nil, errors.SettingsNotYAMLMap()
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
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
