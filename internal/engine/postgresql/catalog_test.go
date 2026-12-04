package postgresql

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/sqlc-dev/sqlc/internal/sql/ast"
	"github.com/sqlc-dev/sqlc/internal/sql/catalog"
	"github.com/sqlc-dev/sqlc/internal/sql/sqlerr"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func newTestCatalog() *catalog.Catalog {
	return catalog.New("main")
}

func TestUpdate(t *testing.T) {
	p := NewParser()

	for i, tc := range []struct {
		stmt string
		s    *catalog.Schema
	}{
		{
			`
			CREATE TABLE foo (bar text PRIMARY KEY);
			CREATE TABLE external1 (bar text REFERENCES foo);
			CREATE TABLE external2 (baz text REFERENCES foo (bar));
			CREATE TABLE external3 (
				qux text,
				FOREIGN KEY (qux) REFERENCES foo (bar)
			);
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name:      "bar",
								IsNotNull: true,
								Type:      ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 21,
								},
							},
						},
						Indexes: []*catalog.Index{
							{
								Elems: []*catalog.IndexElem{
									{Name: "bar", Ordering: 1, NullsOrdering: 1},
								},
								IsPrimary: true,
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
					{
						Rel: &ast.TableName{Name: "external1"},
						Columns: []*catalog.Column{
							{
								Name: "bar",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 2, StartColumn: 27,
								},
							},
						},
						Constraints: &catalog.TableConstraints{
							ForeignKeys: []*catalog.ForeginKeyConstraint{
								{
									Rel:        &ast.TableName{Name: "foo"},
									RelColumns: nil,
									Columns:    []string{"bar"},
								},
							},
						},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 2, StartColumn: 3,
						},
					},
					{
						Rel: &ast.TableName{Name: "external2"},
						Columns: []*catalog.Column{
							{
								Name: "baz",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 3, StartColumn: 27,
								},
							},
						},
						Constraints: &catalog.TableConstraints{
							ForeignKeys: []*catalog.ForeginKeyConstraint{
								{
									Rel:        &ast.TableName{Name: "foo"},
									RelColumns: []string{"bar"},
									Columns:    []string{"baz"},
								},
							},
						},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 3, StartColumn: 3,
						},
					},
					{
						Rel: &ast.TableName{Name: "external3"},
						Columns: []*catalog.Column{
							{
								Name: "qux",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 5, StartColumn: 4,
								},
							},
						},
						Constraints: &catalog.TableConstraints{
							ForeignKeys: []*catalog.ForeginKeyConstraint{
								{
									Rel:        &ast.TableName{Name: "foo"},
									RelColumns: []string{"bar"},
									Columns:    []string{"qux"},
								},
							},
						},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 4, StartColumn: 3,
						},
					},
				},
			},
		},
		{
			`
			-- public schema
			CREATE SCHEMA IF NOT EXISTS public;
			`,
			&catalog.Schema{
				Name: "public",
				SourceLocation: &catalog.SourceLocation{
					Filename: "test", StartLine: 2, StartColumn: 3,
					LeadingComments: " public schema",
				},
			},
		},
		{
			`
			CREATE TABLE foo (bar text);
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name: "bar",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 21,
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
				},
			},
		},
		{
			"CREATE TABLE foo (foo text);\nCREATE TABLE bar (bar text);",
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name: "foo",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 0, StartColumn: 18,
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 0, StartColumn: 0,
						},
					},
					{
						Rel: &ast.TableName{Name: "bar"},
						Columns: []*catalog.Column{
							{
								Name: "bar",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 18,
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 0,
						},
					},
				},
			},
		},
		{
			`
			CREATE TABLE foo (bar text); -- foo's comment
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name: "bar",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 21,
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
							TrailingComments: ` foo's comment`,
						},
					},
				},
			},
		},
		{
			`
			-- foo's leading comment
			CREATE TABLE foo (bar text); -- foo's trailing comment
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name: "bar",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 2, StartColumn: 21,
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 2, StartColumn: 3,
							LeadingComments:  ` foo's leading comment`,
							TrailingComments: ` foo's trailing comment`,
						},
					},
				},
			},
		},
		{
			`
			-- foo's leading detached comment
			-- comment2

			-- foo's leading comment
			-- comment2
			CREATE TABLE foo (bar text); -- foo's trailing comment
			 -- foo's definition ends
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name: "bar",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 6, StartColumn: 21,
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 6, StartColumn: 3,
							LeadingDetachedComments: []string{" foo's leading detached comment\n comment2"},
							LeadingComments:         " foo's leading comment\n comment2",
							TrailingComments:        " foo's trailing comment\n foo's definition ends",
						},
					},
				},
			},
		},
		{
			`
			CREATE TABLE foo (bar text);
			ALTER TABLE foo RENAME TO baz;
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "baz"},
						Columns: []*catalog.Column{
							{
								Name: "bar",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 21},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
				},
			},
		},
		{
			`
			CREATE TABLE foo (bar text);
			ALTER TABLE foo ADD COLUMN baz bool;
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name: "bar",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 21,
								},
							},
							{
								Name:           "baz",
								Type:           ast.TypeName{Name: "bool"},
								SourceLocation: nil,
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
				},
			},
		},
		{
			`
			CREATE TABLE foo (bar text);
			ALTER TABLE foo RENAME COLUMN bar TO baz;
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name: "baz",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 21,
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
				},
			},
		},
		{
			`
			CREATE TABLE foo (bar text);
			ALTER TABLE foo RENAME bar TO baz;
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name: "baz",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 21,
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
				},
			},
		},
		{
			`
			CREATE TABLE foo (bar text PRIMARY KEY);
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name:      "bar",
								Type:      ast.TypeName{Name: "text", Typmods: &ast.List{}},
								IsNotNull: true,
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 21,
								},
							},
						},
						Indexes: []*catalog.Index{
							{
								Elems: []*catalog.IndexElem{
									{
										Name:          "bar",
										Ordering:      catalog.SortByDirDefault,
										NullsOrdering: catalog.SortByNullsDefault,
									},
								},
								IsUnique:       false,
								IsPrimary:      true,
								SourceLocation: nil,
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
				},
			},
		},
		{
			`
			CREATE TABLE foo (
				name1 text NOT NULL, -- name1
				name2 text NOT NULL, -- name2
				PRIMARY KEY(name2, name1), -- primary key comment
				UNIQUE(name1) -- unique key comment
			);
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name:      "name1",
								Type:      ast.TypeName{Name: "text", Typmods: &ast.List{}},
								IsNotNull: true,
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 2, StartColumn: 4,
									TrailingComments: " name1",
								},
							},
							{
								Name:      "name2",
								Type:      ast.TypeName{Name: "text", Typmods: &ast.List{}},
								IsNotNull: true,
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 3, StartColumn: 4,
									TrailingComments: " name2",
								},
							},
						},
						Indexes: []*catalog.Index{
							{
								Elems: []*catalog.IndexElem{
									{
										Name:          "name2",
										Ordering:      catalog.SortByDirDefault,
										NullsOrdering: catalog.SortByNullsDefault,
									},
									{
										Name:          "name1",
										Ordering:      catalog.SortByDirDefault,
										NullsOrdering: catalog.SortByNullsDefault,
									},
								},
								IsUnique:  false,
								IsPrimary: true,
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 4, StartColumn: 4,
									TrailingComments: " primary key comment",
								},
							},
							{
								Elems: []*catalog.IndexElem{
									{
										Name:          "name1",
										Ordering:      catalog.SortByDirDefault,
										NullsOrdering: catalog.SortByNullsDefault,
									},
								},
								IsUnique:  true,
								IsPrimary: false,
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 5, StartColumn: 4,
									TrailingComments: " unique key comment",
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
				},
			},
		},
		{
			`
			CREATE TABLE foo ( -- foo's comment
				name1 text NOT NULL, -- name1's comment
				name2 text NOT NULL  -- name2's comment
			); -- ignored comment
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name:      "name1",
								Type:      ast.TypeName{Name: "text", Typmods: &ast.List{}},
								IsNotNull: true,
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 2, StartColumn: 4,
									TrailingComments: " name1's comment",
								},
							},
							{
								Name:      "name2",
								Type:      ast.TypeName{Name: "text", Typmods: &ast.List{}},
								IsNotNull: true,
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 3, StartColumn: 4,
									TrailingComments: " name2's comment",
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
							TrailingComments: " foo's comment",
						},
					},
				},
			},
		},
		{
			`
			CREATE TABLE foo (bar text);
			 -- foo's index leading comment
			CREATE INDEX ON foo (bar); -- foo's index trailing comment
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name: "bar",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 21,
								},
							},
						},
						Indexes: []*catalog.Index{
							{
								Elems: []*catalog.IndexElem{
									{
										Name:          "bar",
										Ordering:      catalog.SortByDirDefault,
										NullsOrdering: catalog.SortByNullsDefault,
									},
								},
								IsUnique:  false,
								IsPrimary: false,
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 3, StartColumn: 3,
									LeadingComments:  " foo's index leading comment",
									TrailingComments: " foo's index trailing comment",
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
				},
			},
		},
		{
			`
			CREATE TABLE foo (bar text, state text);
			CREATE INDEX ON foo (bar) WHERE bar IS NOT NULL;
			CREATE INDEX ON foo (bar) wHeRe state In ('active', 'inactive') AND bar IS NULL;
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name: "bar",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 21,
								},
							},
							{
								Name: "state",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 31,
								},
							},
						},
						Indexes: []*catalog.Index{
							{
								Elems: []*catalog.IndexElem{
									{
										Name:          "bar",
										Ordering:      catalog.SortByDirDefault,
										NullsOrdering: catalog.SortByNullsDefault,
									},
								},
								IsUnique:    false,
								IsPrimary:   false,
								IsPartial:   true,
								WhereClause: "bar IS NOT NULL",
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 2, StartColumn: 3,
								},
							},
							{
								Elems: []*catalog.IndexElem{
									{
										Name:          "bar",
										Ordering:      catalog.SortByDirDefault,
										NullsOrdering: catalog.SortByNullsDefault,
									},
								},
								IsUnique:    false,
								IsPrimary:   false,
								IsPartial:   true,
								WhereClause: "state IN ('active', 'inactive') AND bar IS NULL",
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 3, StartColumn: 3,
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
				},
			},
		},
		{
			`
			CREATE TABLE foo (bar text UNIQUE);
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name: "bar",
								Type: ast.TypeName{Name: "text", Typmods: &ast.List{}},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 21,
								},
							},
						},
						Indexes: []*catalog.Index{
							{
								Elems: []*catalog.IndexElem{
									{
										Name:          "bar",
										Ordering:      catalog.SortByDirDefault,
										NullsOrdering: catalog.SortByNullsDefault,
									},
								},
								IsUnique:       true,
								IsPrimary:      false,
								SourceLocation: nil,
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
				},
			},
		},
		{
			`
			CREATE TYPE foo AS ENUM ('xx', 'yy');
			`,
			&catalog.Schema{
				Name: "main",
				Types: []catalog.Type{
					&catalog.Enum{
						Name: "foo",
						Vals: []string{"xx", "yy"},
						EnumVals: []*catalog.EnumValue{
							{
								Val: "xx",
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 28,
								},
							},
							{
								Val: "yy",
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 1, StartColumn: 34,
								},
							},
						},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
				},
			},
		},
		{
			`
			CREATE TYPE foo AS ENUM ( -- foo's comment
				'xx', -- xx's comment
				'yy'  -- yy's comment
			);
			`,
			&catalog.Schema{
				Name: "main",
				Types: []catalog.Type{
					&catalog.Enum{
						Name: "foo",
						Vals: []string{"xx", "yy"},
						EnumVals: []*catalog.EnumValue{
							{
								Val: "xx",
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 2, StartColumn: 4,
									TrailingComments: " xx's comment",
								},
							},
							{
								Val: "yy",
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 3, StartColumn: 4,
									TrailingComments: " yy's comment",
								},
							},
						},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
							TrailingComments: " foo's comment",
						},
					},
				},
			},
		},
		{
			`
			-- foo's comment
			CREATE TYPE foo AS ENUM (
				-- xx's comment
				'xx',
				-- yy's comment
				'yy'
			);
			`,
			&catalog.Schema{
				Name: "main",
				Types: []catalog.Type{
					&catalog.Enum{
						Name: "foo",
						Vals: []string{"xx", "yy"},
						EnumVals: []*catalog.EnumValue{
							{
								Val: "xx",
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 4, StartColumn: 4,
									LeadingComments: " xx's comment",
								},
							},
							{
								Val: "yy",
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 6, StartColumn: 4,
									LeadingComments: " yy's comment",
								},
							},
						},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 2, StartColumn: 3,
							LeadingComments: " foo's comment",
						},
					},
				},
			},
		},
		{
			`
			CREATE TABLE foo (
				geo1 geometry(foo.bar.baz, bar),
				geo2 geometry('foo', 123, 1.234, true, b'10001')
			);
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name: "geo1",
								Type: ast.TypeName{
									Name: "geometry",
									Typmods: &ast.List{
										Items: []ast.Node{
											&ast.ColumnRef{
												Fields: &ast.List{
													Items: []ast.Node{
														&ast.String{Str: "foo"},
														&ast.String{Str: "bar"},
														&ast.String{Str: "baz"},
													},
												},
												Location: 41,
											},
											&ast.ColumnRef{
												Fields: &ast.List{
													Items: []ast.Node{&ast.String{Str: "bar"}},
												},
												Location: 54,
											},
										},
									},
								},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 2, StartColumn: 4,
								},
							},
							{
								Name: "geo2",
								Type: ast.TypeName{
									Name: "geometry",
									Typmods: &ast.List{
										Items: []ast.Node{
											&ast.A_Const{Val: &ast.String{Str: "foo"}, Location: 78},
											&ast.A_Const{Val: &ast.Integer{Ival: 123}, Location: 85},
											&ast.A_Const{Val: &ast.Float{Str: "1.234"}, Location: 90},
											&ast.A_Const{Val: &ast.Boolean{Boolval: true}, Location: 97},
											&ast.A_Const{Val: &ast.BitString{Str: "b10001"}, Location: 103},
										},
									},
								},
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 3, StartColumn: 4,
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
				},
			},
		},
		{
			`
			CREATE TABLE foo (
				status text NOT NULL,
				active boolean NOT NULL GENERATED ALWAYS AS (status = 'active') STORED
			);
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name:      "status",
								Type:      ast.TypeName{Name: "text", Typmods: &ast.List{}},
								IsNotNull: true,
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 2, StartColumn: 4,
								},
							},
							{
								Name:         "active",
								Type:         ast.TypeName{Schema: "pg_catalog", Name: "bool", Typmods: &ast.List{}},
								IsNotNull:    true,
								IsGenerated:  true,
								GenerateExpr: `status = 'active'`,
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 3, StartColumn: 4,
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
				},
			},
		},
		{
			`
			CREATE TABLE foo (
				status text NOT NULL,
				str text NOT NULL DEFAULT 'foo',
				num int4 NOT NULL DEFAULT 3
			);
			`,
			&catalog.Schema{
				Name: "main",
				Tables: []*catalog.Table{
					{
						Rel: &ast.TableName{Name: "foo"},
						Columns: []*catalog.Column{
							{
								Name:      "status",
								Type:      ast.TypeName{Name: "text", Typmods: &ast.List{}},
								IsNotNull: true,
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 2, StartColumn: 4,
								},
							},
							{
								Name:        "str",
								Type:        ast.TypeName{Schema: "", Name: "text", Typmods: &ast.List{}},
								IsNotNull:   true,
								HasDefault:  true,
								DefaultExpr: `'foo'`,
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 3, StartColumn: 4,
								},
							},
							{
								Name:        "num",
								Type:        ast.TypeName{Schema: "", Name: "int4", Typmods: &ast.List{}},
								IsNotNull:   true,
								HasDefault:  true,
								DefaultExpr: `3`,
								SourceLocation: &catalog.SourceLocation{
									Filename: "test", StartLine: 4, StartColumn: 4,
								},
							},
						},
						Constraints: &catalog.TableConstraints{},
						SourceLocation: &catalog.SourceLocation{
							Filename: "test", StartLine: 1, StartColumn: 3,
						},
					},
				},
			},
		},
	} {
		test := tc
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			stmts, err := p.Parse(strings.NewReader(test.stmt), "test")
			if err != nil {
				t.Log(test.stmt)
				t.Fatal(err)
			}

			c := newTestCatalog()
			if err := c.Build(stmts); err != nil {
				t.Log(test.stmt)
				t.Fatal(err)
			}

			e := newTestCatalog()
			if test.s != nil {
				var replaced bool
				for i := range e.Schemas {
					if e.Schemas[i].Name == test.s.Name {
						e.Schemas[i] = test.s
						replaced = true
						break
					}
				}
				if !replaced {
					e.Schemas = append(e.Schemas, test.s)
				}
			}

			if diff := cmp.Diff(e, c,
				cmpopts.EquateEmpty(),
				cmpopts.IgnoreUnexported(catalog.Column{}),
				cmpopts.IgnoreFields(ast.TypeName{}, "Names", "TypeOid", "Setof", "PctType", "Typemod", "ArrayBounds", "Location"),
			); diff != "" {
				t.Log(test.stmt)
				t.Errorf("catalog mismatch:\n%s", diff)
			}
		})
	}
}

func TestCommentAttachment(t *testing.T) {
	type loc struct {
		leading  string
		detached []string
		trailing string
	}
	for _, tc := range []struct {
		name string
		sql  string
		want map[string]loc
	}{
		{
			name: "trailing then leading of next column",
			sql:  "CREATE TABLE users (\n  id int, -- trailing id\n  -- leading name\n  name text\n);\n",
			want: map[string]loc{
				"users":      {},
				"users.id":   {trailing: " trailing id"},
				"users.name": {leading: " leading name"},
			},
		},
		{
			name: "trailing of previous table does not join next table leading",
			sql:  "CREATE TABLE t (\n  id int\n); -- t note\n-- users doc\nCREATE TABLE u (id int);\n",
			want: map[string]loc{
				"t":    {trailing: " t note"},
				"t.id": {},
				"u":    {leading: " users doc"},
				"u.id": {},
			},
		},
		{
			name: "block comment leading and line comment trailing",
			sql:  "CREATE TABLE users (\n  /* 主キー */ id int, -- 識別子\n  name text\n);\n",
			want: map[string]loc{
				"users":      {},
				"users.id":   {leading: " 主キー ", trailing: " 識別子"},
				"users.name": {},
			},
		},
		{
			name: "trailing after a column definition spanning two lines",
			sql:  "CREATE TABLE users (\n  id int\n    NOT NULL, -- x\n  name text\n);\n",
			want: map[string]loc{
				"users":      {},
				"users.id":   {trailing: " x"},
				"users.name": {},
			},
		},
		{
			name: "multi-line block comments are kept",
			sql:  "/*\n * Users table.\n * Holds accounts.\n */\nCREATE TABLE users (\n  /* the\n     id */\n  id int\n);\n",
			want: map[string]loc{
				"users":    {leading: "\n Users table.\n Holds accounts.\n"},
				"users.id": {leading: " the\nid "},
			},
		},
		{
			name: "comment before a skipped statement does not leak to the next table",
			sql:  "-- drop note\nDROP INDEX IF EXISTS idx;\nCREATE TABLE users (id int);\n",
			want: map[string]loc{
				"users":    {},
				"users.id": {},
			},
		},
		{
			name: "protobuf example: trailing, leading and detached comments",
			sql: "CREATE TABLE t (\n" +
				"  foo int, -- Comment attached to foo.\n" +
				"  -- Comment attached to bar.\n" +
				"  bar int,\n" +
				"\n" +
				"  baz text,\n" +
				"  -- Comment attached to baz.\n" +
				"  -- Another line attached to baz.\n" +
				"\n" +
				"  -- Comment attached to moo.\n" +
				"  --\n" +
				"  -- Another line attached to moo.\n" +
				"  moo float8,\n" +
				"\n" +
				"  -- Detached comment for corge. This is not leading or trailing comments\n" +
				"  -- to moo or corge because there are blank lines separating it from\n" +
				"  -- both.\n" +
				"\n" +
				"  -- Detached comment for corge paragraph 2.\n" +
				"\n" +
				"  corge text\n" +
				");\n",
			want: map[string]loc{
				"t":       {},
				"t.foo":   {trailing: " Comment attached to foo."},
				"t.bar":   {leading: " Comment attached to bar."},
				"t.baz":   {trailing: " Comment attached to baz.\n Another line attached to baz."},
				"t.moo":   {leading: " Comment attached to moo.\n\n Another line attached to moo."},
				"t.corge": {detached: []string{" Detached comment for corge. This is not leading or trailing comments\n to moo or corge because there are blank lines separating it from\n both.", " Detached comment for corge paragraph 2."}},
			},
		},
		{
			name: "comment lines after the last column are its trailing comment",
			sql:  "CREATE TABLE t (\n  id int,\n  name varchar(10)\n  -- name note\n  -- name note 2\n);\n",
			want: map[string]loc{
				"t":      {},
				"t.id":   {},
				"t.name": {trailing: " name note\n name note 2"},
			},
		},
		{
			name: "comment lines after the last column and a blank line stay detached from it",
			sql:  "CREATE TABLE t (\n  id int,\n  name text\n\n  -- orphan\n);\n",
			want: map[string]loc{
				"t":      {},
				"t.id":   {},
				"t.name": {},
			},
		},
		{
			name: "comment lines after a table followed by a blank line are its trailing comment",
			sql:  "CREATE TABLE t (id int);\n-- t note\n-- t note 2\n\n-- u doc\nCREATE TABLE u (id int);\n",
			want: map[string]loc{
				"t":    {trailing: " t note\n t note 2"},
				"t.id": {},
				"u":    {leading: " u doc"},
				"u.id": {},
			},
		},
		{
			name: "comment lines after a table followed directly by the next table lead it",
			sql:  "CREATE TABLE t (id int);\n-- u doc\nCREATE TABLE u (id int);\n",
			want: map[string]loc{
				"t":    {},
				"t.id": {},
				"u":    {leading: " u doc"},
				"u.id": {},
			},
		},
		{
			name: "comment lines after the last table up to the end of the file are its trailing comment",
			sql:  "CREATE TABLE t (id int);\n-- t note\n",
			want: map[string]loc{
				"t":    {trailing: " t note"},
				"t.id": {},
			},
		},
		{
			name: "comment separated by a blank line is detached",
			sql:  "-- header\n\nCREATE TABLE users (id int);\n",
			want: map[string]loc{
				"users":    {detached: []string{" header"}},
				"users.id": {},
			},
		},
	} {
		for _, eol := range []string{"\n", "\r\n"} {
			name := tc.name
			if eol != "\n" {
				name += " (CRLF)"
			}
			sql := strings.ReplaceAll(tc.sql, "\n", eol)
			t.Run(name, func(t *testing.T) {
				stmts, err := NewParser().Parse(strings.NewReader(sql), "test")
				if err != nil {
					t.Fatal(err)
				}
				c := newTestCatalog()
				if err := c.Build(stmts); err != nil {
					t.Fatal(err)
				}

				got := map[string]loc{}
				for _, schema := range c.Schemas {
					for _, table := range schema.Tables {
						add := func(key string, l *catalog.SourceLocation) {
							if l == nil {
								return
							}
							got[key] = loc{l.LeadingComments, l.LeadingDetachedComments, l.TrailingComments}
						}
						add(table.Rel.Name, table.SourceLocation)
						for _, col := range table.Columns {
							add(table.Rel.Name+"."+col.Name, col.SourceLocation)
						}
					}
				}
				if diff := cmp.Diff(tc.want, got, cmp.AllowUnexported(loc{}), cmpopts.EquateEmpty()); diff != "" {
					t.Errorf("comments mismatch (-want +got):\n%s", diff)
				}
			})
		}
	}
}

func TestUpdateErrors(t *testing.T) {
	p := NewParser()
	for i, tc := range []struct {
		stmt string
		err  *sqlerr.Error
	}{
		{
			`
			CREATE TABLE foo ();
			CREATE TABLE foo ();
			`,
			sqlerr.RelationExists("foo"),
		},
		{
			`
			CREATE TYPE foo AS ENUM ('bar');
			CREATE TYPE foo AS ENUM ('bar');
			`,
			sqlerr.TypeExists("foo"),
		},
		{
			`
			DROP TABLE foo;
			`,
			sqlerr.RelationNotFound("foo"),
		},
		{
			`
			DROP TYPE foo;
			`,
			sqlerr.TypeNotFound("foo"),
		},
		{
			`
			CREATE TABLE foo ();
			CREATE TABLE bar ();
			ALTER TABLE foo RENAME TO bar;
			`,
			sqlerr.RelationExists("bar"),
		},
		{
			`
			ALTER TABLE foo RENAME TO bar;
			`,
			sqlerr.RelationNotFound("foo"),
		},
		{
			`
			CREATE TABLE foo ();
			ALTER TABLE foo ADD COLUMN bar text;
			ALTER TABLE foo ADD COLUMN bar text;
			`,
			sqlerr.ColumnExists("foo", "bar"),
		},
		{
			`
			CREATE TABLE foo ();
			ALTER TABLE foo DROP COLUMN bar;
			`,
			sqlerr.ColumnNotFound("foo", "bar"),
		},
		{
			`
			CREATE TABLE foo ();
			ALTER TABLE foo ALTER COLUMN bar SET NOT NULL;
			`,
			sqlerr.ColumnNotFound("foo", "bar"),
		},
		{
			`
			CREATE TABLE foo ();
			ALTER TABLE foo ALTER COLUMN bar DROP NOT NULL;
			`,
			sqlerr.ColumnNotFound("foo", "bar"),
		},
		{
			`
			CREATE SCHEMA foo;
			CREATE SCHEMA foo;
			`,
			sqlerr.SchemaExists("foo"),
		},
		{
			`
			ALTER TABLE foo.baz SET SCHEMA bar;
			`,
			sqlerr.SchemaNotFound("foo"),
		},
		{
			`
			CREATE SCHEMA foo;
			ALTER TABLE foo.baz SET SCHEMA bar;
			`,
			sqlerr.RelationNotFound("baz"),
		},
		{
			`
			CREATE SCHEMA foo;
			CREATE TABLE foo.baz ();
			ALTER TABLE foo.baz SET SCHEMA bar;
			`,
			sqlerr.SchemaNotFound("bar"),
		},
		{
			`
			DROP SCHEMA bar;
			`,
			sqlerr.SchemaNotFound("bar"),
		},
		{
			`
			ALTER TABLE foo RENAME bar TO baz;
			`,
			sqlerr.RelationNotFound("foo"),
		},
		{
			`
			CREATE TABLE foo ();
			ALTER TABLE foo RENAME bar TO baz;
			`,
			sqlerr.ColumnNotFound("foo", "bar"),
		},
		{
			`
			CREATE TABLE foo (bar text, baz text);
			ALTER TABLE foo RENAME bar TO baz;
			`,
			sqlerr.ColumnExists("foo", "baz"),
		},
	} {
		test := tc
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			stmts, err := p.Parse(strings.NewReader(test.stmt), "test")
			if err != nil {
				t.Log(test.stmt)
				t.Fatal(err)
			}

			c := NewCatalog()
			err = c.Build(stmts)
			if err == nil {
				t.Log(test.stmt)
				t.Fatal("err was nil")
			}

			var actual *sqlerr.Error
			if !errors.As(err, &actual) {
				t.Fatalf("err is not *sqlerr.Error: %#v", err)
			}

			if diff := cmp.Diff(test.err.Error(), actual.Error()); diff != "" {
				t.Log(test.stmt)
				t.Errorf("error mismatch: \n%s", diff)
			}
		})
	}
}
