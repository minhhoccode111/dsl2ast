// TypeScript of the JSON return
export type Operator = "==" | "!=" | ">" | "<" | ">=" | "<=" | "&&" | "||";

export interface BinaryExpr {
  kind: "binary";
  left: Expr;
  op: Operator;
  right: Expr;
}

export interface Identifier {
  kind: "identifier";
  name: string;
}

export interface Literal {
  kind: "literal";
  value: string | number | boolean;
}

export type Expr = BinaryExpr | Identifier | Literal;
