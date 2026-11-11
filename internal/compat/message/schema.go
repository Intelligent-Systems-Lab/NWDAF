package message

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"
)

// specFiles are the Release 18 OpenAPI files, copied byte for byte from
// nwdaf-docs/specs/Rel-18/openapi, that the checked messages reach through
// their references. The schemas they reference in other specifications
// (TS 29.512, 29.514, 29.515, 29.517, 29.522, 29.531, 29.536, 29.572, 29.573,
// 29.591) are not in that corpus and accept any value.
//
//go:embed rel18/*.yaml
var specFiles embed.FS

const (
	specDir = "rel18"
	// specBase is the base URL that the schema references resolve against.
	specBase = "https://nwdaf.invalid/" + specDir + "/"
)

// compiler compiles the schemas of the messages; a jsonschema.Compiler is not
// safe for concurrent use.
var compiler = struct {
	sync.Mutex
	*jsonschema.Compiler
}{Compiler: newCompiler()}

// newCompiler compiles OpenAPI 3.0.0 schemas with JSON Schema draft 4, whose
// $ref and exclusiveMinimum semantics are the ones OpenAPI 3.0.0 uses.
func newCompiler() *jsonschema.Compiler {
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft4)
	c.AssertFormat()
	c.UseLoader(specLoader{})
	return c
}

// compile compiles the schema at location, a URL relative to specBase.
func compile(location string) *jsonschema.Schema {
	compiler.Lock()
	defer compiler.Unlock()
	schema, err := compiler.Compile(specBase + location)
	if err != nil {
		// The schemas are fixed at build time; the message tests compile all.
		panic(fmt.Sprintf("compile %s: %v", location, err))
	}
	return schema
}

// addArraySchema makes a schema of a non-empty array of the schema at ref,
// a URL relative to specBase, available at location.
func addArraySchema(location, ref string) {
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(
		`{"type": "array", "minItems": 1, "items": {"$ref": "` + ref + `"}}`))
	if err == nil {
		compiler.Lock()
		defer compiler.Unlock()
		err = compiler.AddResource(specBase+location, doc)
	}
	if err != nil {
		panic(fmt.Sprintf("add %s: %v", location, err))
	}
}

// specLoader loads an embedded OpenAPI file as a document that holds only its
// components/schemas, rewritten to JSON Schema draft 4.
type specLoader struct{}

func (specLoader) Load(url string) (any, error) {
	name, ok := strings.CutPrefix(url, specBase)
	if !ok {
		return nil, fmt.Errorf("%s is not an embedded specification", url)
	}
	data, err := specFiles.ReadFile(specDir + "/" + name)
	if err != nil {
		return nil, err
	}
	var document struct {
		Components struct {
			Schemas yaml.Node `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err = yaml.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	var schemas map[string]any
	if err = draft4(&document.Components.Schemas).Decode(&schemas); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return map[string]any{"components": map[string]any{"schemas": schemas}}, nil
}

// draft4 rewrites the OpenAPI 3.0.0 schemas under node: "nullable: true" also
// admits null, and a $ref to a specification outside specFiles admits any
// value.
func draft4(node *yaml.Node) *yaml.Node {
	for _, child := range node.Content {
		draft4(child)
	}
	if node.Kind != yaml.MappingNode {
		return node
	}
	nullable := false
	content := make([]*yaml.Node, 0, len(node.Content))
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		switch {
		case key.Value == "$ref" && !embedded(value.Value):
			*node = yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			return node
		case key.Value == "nullable" && value.Value == "true":
			nullable = true
		default:
			content = append(content, key, value)
		}
	}
	node.Content = content
	if nullable {
		schema := *node
		*node = yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
			scalar("anyOf"), {Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{
				{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{scalar("type"), scalar("null")}},
				&schema,
			}},
		}}
	}
	return node
}

func scalar(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}

// embedded reports whether ref points into this file or an embedded file.
func embedded(ref string) bool {
	file, _, _ := strings.Cut(ref, "#")
	if file == "" {
		return true
	}
	_, err := fs.Stat(specFiles, specDir+"/"+file)
	return err == nil
}
