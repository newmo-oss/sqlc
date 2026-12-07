package ast

type DropIndexStmt struct {
	IfExists bool
	Indexes  []*TableName
}

func (n *DropIndexStmt) Pos() int {
	return 0
}
