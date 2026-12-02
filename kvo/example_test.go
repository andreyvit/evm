package kvo_test

import (
	"fmt"
	"reflect"

	"github.com/andreyvit/evm/kvo"
)

func ExampleBind() {
	type Customer struct {
		Name string `kvo:"name"`
	}
	schema := kvo.NewSchema()
	typ := kvo.NewEntityType(schema, "customer", reflect.TypeFor[Customer]())
	name := kvo.NewStringProp[string](schema, 1, "customer:name", kvo.TMachineString)
	model := kvo.NewModel(schema, typ, func(b *kvo.ModelBuilder) { b.Prop(name) })
	binding := kvo.Bind(reflect.TypeFor[Customer](), model)

	customer := Customer{Name: "Ada"}
	record := binding.Record(reflect.ValueOf(&customer))
	fmt.Println(record.Get(name))
	record.Edit().Set(name, "Grace")
	fmt.Println(customer.Name)
	// Output:
	// Ada
	// Grace
}
