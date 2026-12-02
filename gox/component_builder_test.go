package gox_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/andreyvit/evm"
	"github.com/andreyvit/evm/evmbind"
	"github.com/andreyvit/evm/evmtest"
	"github.com/andreyvit/evm/gox"
	"github.com/andreyvit/evm/values"
)

type WidgetTestBuilder struct{ Output string }

func widgetPackage(t *testing.T) evm.Package {
	t.Helper()
	source := fstest.MapFS{"widgets.go": {Data: []byte(`package widgets
type WidgetTestBuilder struct{Output string}
func New()*WidgetTestBuilder
func Text(builder *WidgetTestBuilder, value string)
func Stack(builder *WidgetTestBuilder, header, body func())
`)}}
	schema, err := evmbind.New("app/widgets", source, evmbind.Options{
		Selective: true,
		Types:     []reflect.Type{reflect.TypeFor[WidgetTestBuilder]()},
		TypeNames: map[string]string{"WidgetTestBuilder": "Builder"},
		Functions: map[string]any{
			"New":  func() *WidgetTestBuilder { return &WidgetTestBuilder{} },
			"Text": func(b *WidgetTestBuilder, value string) { b.Output += value },
			"Stack": func(b *WidgetTestBuilder, header, body func()) {
				b.Output += "["
				header()
				body()
				b.Output += "]"
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return schema.Bind(nil)
}

func TestComponentBuilder(t *testing.T) {
	widgets := widgetPackage(t)
	options := gox.Options{ComponentBuilderTypes: []string{"*app/widgets.Builder"}}
	tmpl, err := options.CompileSources(map[string]string{
		"widgets.gox": `package plugin
import ui "app/widgets"
func Wishlist(out *ui.Builder, items []string) {
	<ui.Stack>
		<slot-header>
			<Title>
				<slot-body><ui.Text value={title} /></slot-body>
			</Title>
		</slot-header>
		for _, item := range items {
			if item != "" {
				<ui.Text value={item} />
			}
		}
	</ui.Stack>
}
func Title(out *ui.Builder, body func(title string)) { body("Lists:") }
func Run() string {
	out := ui.New()
	Wishlist(out, []string{"<item>", "", "B"})
	return out.Output
}
`,
		"html.gox": `package plugin
import "github.com/andreyvit/evm/gox"
func HTML(b *gox.Builder, label string) { <p>{label}</p> }
`,
	}, widgets)
	if err != nil {
		t.Fatal(err)
	}
	p, err := tmpl.Link(widgets)
	if err != nil {
		t.Fatal(err)
	}
	var result [1]values.Value
	if err := evmtest.New(p.EVM()).Run(context.Background(), "Run", nil, result[:]); err != nil {
		t.Fatal(err)
	}
	if got := result[0].AsString(); got != "[Lists:<item>B]" {
		t.Fatalf("widget output = %q", got)
	}
	got, err := p.RenderFuncNative(context.Background(), "HTML", []any{"<item>"}, gox.RenderOptions{})
	if err != nil || got != "<p>&lt;item&gt;</p>" {
		t.Fatalf("HTML = %q, err = %v", got, err)
	}
}

func TestComponentBuilderErrors(t *testing.T) {
	widgets := widgetPackage(t)
	for _, tt := range []struct {
		name, signature, body, want string
		registered                  bool
	}{
		{"unregistered", "out *widgets.Builder", `<widgets.Text value="Hi" />`, "explicit first", false},
		{"wrong parameter order", "n int, out *widgets.Builder", `<widgets.Text value="Hi" />`, "first parameter", true},
		{"raw element in slot", "out *widgets.Builder", `<widgets.Stack><slot-header /><p /></widgets.Stack>`, "requires a component tag", true},
		{"invalid first of two slots", "out *widgets.Builder", `<widgets.Stack><slot-header><p /></slot-header><widgets.Text value="ok" /></widgets.Stack>`, "requires a component tag", true},
		{"HTML component", "out *widgets.Builder", `<HTML />`, "HTML requires an HTML builder", true},
		{"misplaced literal builder", "out *widgets.Builder", `_ = func(n int, inner *widgets.Builder) { <widgets.Text value="hi" /> }`, "the builder must be the first parameter", true},
		{"wrong attribute type", "out *widgets.Builder", `<widgets.Text value={42} />`, "as string value", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var options gox.Options
			if tt.registered {
				options.ComponentBuilderTypes = []string{"*app/widgets.Builder"}
			}
			_, err := options.CompileSources(map[string]string{"view.gox": "package plugin\nimport (\"app/widgets\"; \"github.com/andreyvit/evm/gox\")\nfunc HTML(b *gox.Builder){}\nfunc Page(" + tt.signature + ") {\n" + tt.body + "\n}"}, widgets)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
