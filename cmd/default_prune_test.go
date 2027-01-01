/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"go/ast"
	"go/parser"
	"go/token"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The reconcilers are built inside main, where no test can run them. So this
// reads the source: a parameter that reaches only one of them, or none, is
// accepted and does nothing.
var _ = Describe("the reconcilers main builds", func() {
	DescribeTable("get the value of --default-prune", func(reconciler string) {
		file, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
		Expect(err).NotTo(HaveOccurred())
		built, given := 0, 0
		ast.Inspect(file, func(n ast.Node) bool {
			literal, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			if name, ok := literal.Type.(*ast.SelectorExpr); !ok || name.Sel.Name != reconciler {
				return true
			}
			built++
			for _, element := range literal.Elts {
				field, ok := element.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, isKey := field.Key.(*ast.Ident)
				value, isValue := field.Value.(*ast.Ident)
				if isKey && isValue && key.Name == "DefaultPrune" && value.Name == "defaultPrune" {
					given++
				}
			}
			return true
		})
		Expect(built).To(Equal(1))
		Expect(given).To(Equal(1), "DefaultPrune: defaultPrune")
	},
		Entry("for instances", "ModuleInstanceReconciler"),
		Entry("for packages", "ModulePackageReconciler"),
	)
})
