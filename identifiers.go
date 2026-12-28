package dsl2ast

// Identifiers walks expr in left-to-right depth-first order and returns every
// referenced field name, preserving duplicates and appearance order. Both
// pointer and value AST nodes (*Identifier/Identifier, *BinaryExpr/BinaryExpr)
// are handled; nil pointers, literals, and unknown node types are skipped.
func Identifiers(expr Expr) []string {
	var out []string

	collectIdentifiers(expr, &out)

	return out
}

// collectIdentifiers appends identifier names found in expr to *out in
// left-to-right depth-first order.
func collectIdentifiers(expr Expr, out *[]string) {
	switch node := expr.(type) {
	case *Identifier:
		if node != nil {
			*out = append(*out, node.Name)
		}
	case Identifier:
		*out = append(*out, node.Name)
	case *BinaryExpr:
		if node != nil {
			collectIdentifiers(node.Left, out)
			collectIdentifiers(node.Right, out)
		}
	case BinaryExpr:
		collectIdentifiers(node.Left, out)
		collectIdentifiers(node.Right, out)
	}
}
