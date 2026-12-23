package postgres

import (
	"context"
	"database/sql"
	"dating-app/services/onlineconf/internal/model"
	"encoding/json"
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
	"testing"
	"time"
)

var errDBFailure = errors.New("database unavailable")
var testTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func newRepository(t *testing.T) (*ConfigRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, m, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return NewConfigRepository(db), m
}
func configRows(constraints string) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "scope", "name", "kind", "value_type", "value", "percent", "salt", "constraints", "visible", "description", "version", "created", "updated", "actor", "email", "overrides"}).AddRow(12, "matching", "test", "flag", "bool", []byte("true"), 10, "abcdefgh", []byte(constraints), true, "test flag", 3, testTime, testTime, 5, "admin@example.com", 0)
}
func historyRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "config", "key", "action", "before", "after", "actor", "email", "created", "reverted"}).AddRow(90, 12, "matching.test", "update", []byte(`{"value":false}`), []byte(`{"value":true}`), 5, "admin@example.com", testTime, 80)
}
func overrideRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"user", "email", "enabled", "created", "actor", "actor_email"}).AddRow(7, "user@example.com", true, testTime, 5, "admin@example.com")
}
func beginAdmin(m sqlmock.Sqlmock) {
	m.ExpectBegin()
	m.ExpectQuery(lockAdminQuery).WithArgs(int64(5)).WillReturnRows(sqlmock.NewRows([]string{"one"}).AddRow(1))
}
func historyWrite(m sqlmock.Sqlmock, revision bool) {
	m.ExpectExec(insertHistoryQuery).WillReturnResult(sqlmock.NewResult(1, 1))
	if revision {
		m.ExpectExec(bumpRevisionQuery).WillReturnResult(sqlmock.NewResult(0, 1))
	}
}
func TestAccountLookups(t *testing.T) {
	ctx := context.Background()
	for _, name := range []string{"success", "not found", "database error", "invalid row"} {
		t.Run(name, func(t *testing.T) {
			r, m := newRepository(t)
			q := m.ExpectQuery(getUserByIDQuery).WithArgs(int64(7))
			var want error
			switch name {
			case "success":
				q.WillReturnRows(sqlmock.NewRows([]string{"email"}).AddRow("user@example.com"))
			case "not found":
				q.WillReturnError(sql.ErrNoRows)
				want = model.ErrUserNotFound
			case "database error":
				q.WillReturnError(errDBFailure)
				want = errDBFailure
			default:
				q.WillReturnRows(sqlmock.NewRows([]string{"email"}).AddRow(nil))
			}
			got, err := r.UserByID(ctx, 7)
			if name == "invalid row" {
				if err == nil {
					t.Fatal("expected scan error")
				}
				return
			}
			if !errors.Is(err, want) {
				t.Fatal(err)
			}
			if err == nil && (got.UserID != 7 || got.Email != "user@example.com") {
				t.Fatal(got)
			}
		})
	}
	for _, name := range []string{"success", "not found", "database error"} {
		t.Run("email/"+name, func(t *testing.T) {
			r, m := newRepository(t)
			q := m.ExpectQuery(getUserByEmailQuery).WithArgs("USER@example.com")
			var want error
			switch name {
			case "success":
				q.WillReturnRows(sqlmock.NewRows([]string{"id", "email"}).AddRow(7, "user@example.com"))
			case "not found":
				q.WillReturnError(sql.ErrNoRows)
				want = model.ErrUserNotFound
			default:
				q.WillReturnError(errDBFailure)
				want = errDBFailure
			}
			got, err := r.UserByEmail(ctx, "USER@example.com")
			if !errors.Is(err, want) {
				t.Fatal(err)
			}
			if err == nil && got.UserID != 7 {
				t.Fatal(got)
			}
		})
	}
	for _, ok := range []bool{true, false} {
		r, m := newRepository(t)
		m.ExpectQuery(isAdminQuery).WithArgs(int64(5)).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(ok))
		got, err := r.IsAdmin(ctx, 5)
		if err != nil || got != ok {
			t.Fatalf("%v %v", got, err)
		}
	}
	r, m := newRepository(t)
	m.ExpectQuery(isAdminQuery).WithArgs(int64(5)).WillReturnError(errDBFailure)
	if _, err := r.IsAdmin(ctx, 5); !errors.Is(err, errDBFailure) {
		t.Fatal(err)
	}
}
func TestConfigReads(t *testing.T) {
	ctx := context.Background()
	for _, name := range []string{"success", "not found", "database error", "invalid constraints", "scan error"} {
		t.Run(name, func(t *testing.T) {
			r, m := newRepository(t)
			q := m.ExpectQuery(getConfigQuery).WithArgs(int64(12))
			var want error
			switch name {
			case "success":
				q.WillReturnRows(configRows(`{"min":1,"max":20,"integer":true}`))
			case "not found":
				q.WillReturnError(sql.ErrNoRows)
				want = model.ErrNotFound
			case "database error":
				q.WillReturnError(errDBFailure)
				want = errDBFailure
			case "invalid constraints":
				q.WillReturnRows(configRows(`{`))
			default:
				q.WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("bad"))
			}
			got, err := r.GetConfig(ctx, 12)
			if name == "invalid constraints" || name == "scan error" {
				if err == nil {
					t.Fatal("expected decode error")
				}
				return
			}
			if !errors.Is(err, want) {
				t.Fatal(err)
			}
			if err == nil && (got.ID != 12 || got.RolloutPercent == nil || *got.RolloutPercent != 10 || got.Constraints == nil || !got.Constraints.Integer || string(got.Value) != "true") {
				t.Fatal(got)
			}
		})
	}
	r, m := newRepository(t)
	query := selectConfigsQuery + ` WHERE c.deleted_at IS NULL AND c.scope = $1 AND c.kind = $2 AND lower(c.scope || '.' || c.name) LIKE $3 ESCAPE '\' ORDER BY c.scope, c.name`
	m.ExpectQuery(query).WithArgs("matching", "flag", `%a\_b\%%`).WillReturnRows(configRows("null"))
	got, err := r.ListConfigs(ctx, model.ListFilter{Scope: "matching", Kind: "flag", Query: " A_B% "})
	if err != nil || len(got) != 1 || got[0].Constraints != nil {
		t.Fatalf("%v %v", got, err)
	}
	for _, name := range []string{"query", "scan", "read"} {
		t.Run("list/"+name, func(t *testing.T) {
			r, m := newRepository(t)
			q := m.ExpectQuery(selectConfigsQuery + " WHERE c.deleted_at IS NULL ORDER BY c.scope, c.name")
			switch name {
			case "query":
				q.WillReturnError(errDBFailure)
			case "scan":
				q.WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("bad"))
			default:
				q.WillReturnRows(configRows("null").RowError(0, errDBFailure))
			}
			if _, err := r.ListConfigs(ctx, model.ListFilter{}); err == nil {
				t.Fatal("expected error")
			}
		})
	}
	for _, fail := range []bool{false, true} {
		r, m := newRepository(t)
		q := m.ExpectQuery(getRevisionQuery)
		if fail {
			q.WillReturnError(errDBFailure)
		} else {
			q.WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(9))
		}
		got, err := r.Revision(ctx)
		if fail {
			if !errors.Is(err, errDBFailure) {
				t.Fatal(err)
			}
		} else if err != nil || got != 9 {
			t.Fatalf("%d %v", got, err)
		}
	}
}
func TestHistoryReads(t *testing.T) {
	ctx := context.Background()
	r, m := newRepository(t)
	m.ExpectQuery(getHistoryQuery).WithArgs(int64(90)).WillReturnRows(historyRows())
	got, err := r.GetHistory(ctx, 90)
	if err != nil || got.ConfigID == nil || *got.ConfigID != 12 || got.RevertedFrom == nil || *got.RevertedFrom != 80 || got.Actor.UserID != 5 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, remote := range []error{sql.ErrNoRows, errDBFailure} {
		r, m := newRepository(t)
		m.ExpectQuery(getHistoryQuery).WithArgs(int64(90)).WillReturnError(remote)
		_, err := r.GetHistory(ctx, 90)
		want := remote
		if remote == sql.ErrNoRows {
			want = model.ErrNotFound
		}
		if !errors.Is(err, want) {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"success", "query", "scan", "read"} {
		t.Run("list/"+name, func(t *testing.T) {
			r, m := newRepository(t)
			q := m.ExpectQuery(listHistoryQuery).WithArgs(nil, nil, 2)
			switch name {
			case "success":
				q.WillReturnRows(historyRows())
			case "query":
				q.WillReturnError(errDBFailure)
			case "scan":
				q.WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("bad"))
			default:
				q.WillReturnRows(historyRows().RowError(0, errDBFailure))
			}
			items, err := r.ListHistory(ctx, nil, nil, 2)
			if name == "success" {
				if err != nil || len(items) != 1 || items[0].ID != 90 {
					t.Fatalf("%v %v", items, err)
				}
			} else if err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
func TestListAdminsAndOverrides(t *testing.T) {
	ctx := context.Background()
	for _, name := range []string{"success", "query", "scan", "read"} {
		t.Run(name, func(t *testing.T) {
			r, m := newRepository(t)
			q := m.ExpectQuery(listAdminsQuery)
			rows := sqlmock.NewRows([]string{"id", "email", "granted_by", "granter_email", "created"}).AddRow(5, "a@example.com", nil, "", testTime).AddRow(7, "u@example.com", 5, "a@example.com", testTime)
			switch name {
			case "query":
				q.WillReturnError(errDBFailure)
			case "scan":
				q.WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("bad"))
			case "read":
				q.WillReturnRows(rows.RowError(0, errDBFailure))
			default:
				q.WillReturnRows(rows)
			}
			admins, err := r.ListAdmins(ctx)
			if name == "success" {
				if err != nil || len(admins) != 2 || admins[0].GrantedBy != nil || admins[1].GrantedBy.UserID != 5 {
					t.Fatalf("%+v %v", admins, err)
				}
			} else if err == nil {
				t.Fatal("expected error")
			}
			r, m = newRepository(t)
			q = m.ExpectQuery(getOverridesQuery).WithArgs(int64(12))
			switch name {
			case "query":
				q.WillReturnError(errDBFailure)
			case "scan":
				q.WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("bad"))
			case "read":
				q.WillReturnRows(overrideRows().RowError(0, errDBFailure))
			default:
				q.WillReturnRows(overrideRows())
			}
			items, err := r.ListOverrides(ctx, 12)
			if name == "success" {
				if err != nil || len(items) != 1 || !items[0].Enabled || items[0].CreatedBy.UserID != 5 {
					t.Fatalf("%+v %v", items, err)
				}
			} else if err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
func TestCreateConfigTransaction(t *testing.T) {
	for _, name := range []string{"success", "begin", "not admin", "admin query", "insert", "duplicate", "history", "revision", "commit"} {
		t.Run(name, func(t *testing.T) {
			r, m := newRepository(t)
			var want error
			if name == "begin" {
				m.ExpectBegin().WillReturnError(errDBFailure)
				want = errDBFailure
			} else {
				m.ExpectBegin()
				q := m.ExpectQuery(lockAdminQuery).WithArgs(int64(5))
				switch name {
				case "not admin":
					q.WillReturnError(sql.ErrNoRows)
					want = model.ErrNotAdmin
				case "admin query":
					q.WillReturnError(errDBFailure)
					want = errDBFailure
				default:
					q.WillReturnRows(sqlmock.NewRows([]string{"one"}).AddRow(1))
					insert := m.ExpectQuery(insertConfigQuery).WithArgs("matching", "test", "flag", "bool", "true", 10, "abcdefgh", nil, false, "", int64(5))
					switch name {
					case "insert":
						insert.WillReturnError(errDBFailure)
						want = errDBFailure
					case "duplicate":
						insert.WillReturnError(&pgconn.PgError{Code: "23505"})
						want = model.ErrAlreadyExists
					default:
						insert.WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(12))
						h := m.ExpectExec(insertHistoryQuery).WithArgs(int64(12), "matching.test", model.ActionCreate, nil, sqlmock.AnyArg(), int64(5), nil)
						if name == "history" {
							h.WillReturnError(errDBFailure)
							want = errDBFailure
						} else {
							h.WillReturnResult(sqlmock.NewResult(1, 1))
							rev := m.ExpectExec(bumpRevisionQuery)
							if name == "revision" {
								rev.WillReturnError(errDBFailure)
								want = errDBFailure
							} else {
								rev.WillReturnResult(sqlmock.NewResult(0, 1))
							}
						}
					}
				}
				if want != nil {
					m.ExpectRollback()
				} else if name == "commit" {
					m.ExpectCommit().WillReturnError(errDBFailure)
					want = errDBFailure
				} else {
					m.ExpectCommit()
					m.ExpectQuery(getConfigQuery).WithArgs(int64(12)).WillReturnRows(configRows("null"))
				}
			}
			pct := 10
			got, err := r.CreateConfig(context.Background(), 5, model.NewConfig{Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: &pct}, "abcdefgh")
			if !errors.Is(err, want) {
				t.Fatalf("got %v want %v", err, want)
			}
			if err == nil && got.ID != 12 {
				t.Fatal(got)
			}
		})
	}
}
func TestUpdateAndDeleteConfig(t *testing.T) {
	for _, op := range []string{"update", "delete"} {
		for _, name := range []string{"success", "missing", "lock error", "version conflict", "write error", "no change"} {
			t.Run(op+"/"+name, func(t *testing.T) {
				r, m := newRepository(t)
				beginAdmin(m)
				q := m.ExpectQuery(lockConfigQuery).WithArgs(int64(12))
				var want error
				switch name {
				case "missing":
					q.WillReturnError(sql.ErrNoRows)
					want = model.ErrNotFound
				case "lock error":
					q.WillReturnError(errDBFailure)
					want = errDBFailure
				default:
					q.WillReturnRows(configRows("null"))
				}
				version := 3
				if name == "version conflict" {
					version = 2
					want = model.ErrVersionConflict
				}
				noChange := name == "no change" && op == "update"
				if want == nil && !noChange {
					var write *sqlmock.ExpectedExec
					if op == "update" {
						write = m.ExpectExec(updateConfigQuery).WithArgs(int64(12), "false", 10, nil, true, "test flag", int64(5))
					} else {
						write = m.ExpectExec(deleteConfigQuery).WithArgs(int64(12), int64(5))
					}
					if name == "write error" {
						write.WillReturnError(errDBFailure)
						want = errDBFailure
					} else {
						write.WillReturnResult(sqlmock.NewResult(0, 1))
						historyWrite(m, true)
					}
				}
				if want != nil {
					m.ExpectRollback()
				} else {
					m.ExpectCommit()
					if op == "update" {
						m.ExpectQuery(getConfigQuery).WithArgs(int64(12)).WillReturnRows(configRows("null"))
					}
				}
				var err error
				if op == "update" {
					value := json.RawMessage("false")
					if noChange {
						value = json.RawMessage("true")
					}
					pct := 10
					_, err = r.UpdateConfig(context.Background(), 5, 12, model.ConfigUpdate{ExpectedVersion: version, Value: value, RolloutPercent: &pct, ClientVisible: true, Description: "test flag"}, model.ActionUpdate, nil)
				} else {
					err = r.DeleteConfig(context.Background(), 5, 12, version)
				}
				if !errors.Is(err, want) {
					t.Fatalf("got %v want %v", err, want)
				}
			})
		}
	}
}
func TestAdminMutations(t *testing.T) {
	for _, op := range []string{"add", "remove"} {
		for _, name := range []string{"success", "lock error", "not admin", "write error", "zero rows", "last admin"} {
			t.Run(op+"/"+name, func(t *testing.T) {
				r, m := newRepository(t)
				m.ExpectBegin()
				lock := m.ExpectExec(lockAdminsQuery)
				var want error
				if name == "lock error" {
					lock.WillReturnError(errDBFailure)
					want = errDBFailure
				} else {
					lock.WillReturnResult(sqlmock.NewResult(0, 0))
					q := m.ExpectQuery(lockAdminQuery).WithArgs(int64(5))
					if name == "not admin" {
						q.WillReturnError(sql.ErrNoRows)
						want = model.ErrNotAdmin
					} else {
						q.WillReturnRows(sqlmock.NewRows([]string{"one"}).AddRow(1))
						var write *sqlmock.ExpectedExec
						if op == "add" {
							write = m.ExpectExec(insertAdminQuery).WithArgs(int64(7), int64(5))
						} else {
							count := 2
							if name == "last admin" {
								count = 1
							}
							m.ExpectQuery(countAdminsQuery).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
							m.ExpectQuery(getUserByIDQuery).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"email"}).AddRow("u@example.com"))
							write = m.ExpectExec(deleteAdminQuery).WithArgs(int64(7))
						}
						switch name {
						case "write error":
							write.WillReturnError(errDBFailure)
							want = errDBFailure
						case "zero rows":
							write.WillReturnResult(sqlmock.NewResult(0, 0))
							if op == "add" {
								want = model.ErrAlreadyExists
							} else {
								want = model.ErrNotFound
							}
						default:
							write.WillReturnResult(sqlmock.NewResult(0, 1))
							if name == "last admin" && op == "remove" {
								want = model.ErrLastAdmin
							} else {
								historyWrite(m, false)
							}
						}
					}
				}
				if want != nil {
					m.ExpectRollback()
				} else {
					m.ExpectCommit()
				}
				var err error
				if op == "add" {
					err = r.AddAdmin(context.Background(), 5, 7, "u@example.com")
				} else {
					err = r.RemoveAdmin(context.Background(), 5, 7)
				}
				if !errors.Is(err, want) {
					t.Fatalf("got %v want %v", err, want)
				}
			})
		}
	}
}
func TestSnapshotTransaction(t *testing.T) {
	for _, name := range []string{"success", "begin", "revision", "configs", "config scan", "config read", "overrides", "override scan", "override read"} {
		t.Run(name, func(t *testing.T) {
			r, m := newRepository(t)
			if name == "begin" {
				m.ExpectBegin().WillReturnError(errDBFailure)
			} else {
				m.ExpectBegin()
				q := m.ExpectQuery(getRevisionQuery)
				if name == "revision" {
					q.WillReturnError(errDBFailure)
				} else {
					q.WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(9))
					q = m.ExpectQuery(getAliveConfigsQuery)
					switch name {
					case "configs":
						q.WillReturnError(errDBFailure)
					case "config scan":
						q.WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("bad"))
					case "config read":
						q.WillReturnRows(configRows("null").RowError(0, errDBFailure))
					default:
						q.WillReturnRows(configRows("null"))
						q = m.ExpectQuery(getSnapshotOverridesQuery)
						rows := sqlmock.NewRows([]string{"config", "user", "enabled"}).AddRow(12, 7, true).AddRow(12, 8, false).AddRow(999, 9, true)
						switch name {
						case "overrides":
							q.WillReturnError(errDBFailure)
						case "override scan":
							q.WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("bad"))
						case "override read":
							q.WillReturnRows(rows.RowError(0, errDBFailure))
						default:
							q.WillReturnRows(rows)
						}
					}
				}
				m.ExpectRollback()
			}
			snap, err := r.Snapshot(context.Background())
			if name != "success" {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil || snap.Revision != 9 || len(snap.Entries) != 1 || snap.Entries[0].Include[0] != 7 || snap.Entries[0].Exclude[0] != 8 {
				t.Fatalf("%+v %v", snap, err)
			}
		})
	}
}

func TestSetOverrideTransaction(t *testing.T) {
	for _, name := range []string{"success", "replace", "unchanged", "not flag", "limit", "lookup error", "write error", "touch error", "details error"} {
		t.Run(name, func(t *testing.T) {
			r, m := newRepository(t)
			beginAdmin(m)
			rows := configRows("null")
			if name == "not flag" || name == "limit" {
				kind := "flag"
				count := 10000
				if name == "not flag" {
					kind = "config"
					count = 0
				}
				rows = sqlmock.NewRows([]string{"id", "scope", "name", "kind", "type", "value", "pct", "salt", "constraints", "visible", "desc", "version", "created", "updated", "actor", "email", "count"}).AddRow(12, "matching", "test", kind, "bool", []byte("true"), 10, "abcdefgh", nil, true, "test flag", 3, testTime, testTime, 5, "admin@example.com", count)
			}
			m.ExpectQuery(lockConfigQuery).WithArgs(int64(12)).WillReturnRows(rows)
			var want error
			if name == "not flag" {
				want = model.ErrNotAFlag
			} else {
				q := m.ExpectQuery(getOverrideQuery).WithArgs(int64(12), int64(7))
				switch name {
				case "lookup error":
					q.WillReturnError(errDBFailure)
					want = errDBFailure
				case "unchanged":
					q.WillReturnRows(sqlmock.NewRows([]string{"enabled"}).AddRow(true))
				case "replace":
					q.WillReturnRows(sqlmock.NewRows([]string{"enabled"}).AddRow(false))
				default:
					q.WillReturnError(sql.ErrNoRows)
				}
				if name == "limit" {
					want = model.ErrTooManyOverride
				}
				if want == nil && name != "unchanged" {
					q := m.ExpectExec(upsertOverrideQuery).WithArgs(int64(12), int64(7), true, int64(5))
					if name == "write error" {
						q.WillReturnError(errDBFailure)
						want = errDBFailure
					} else {
						q.WillReturnResult(sqlmock.NewResult(0, 1))
						touch := m.ExpectExec(touchConfigQuery).WithArgs(int64(12), int64(5))
						if name == "touch error" {
							touch.WillReturnError(errDBFailure)
							want = errDBFailure
						} else {
							touch.WillReturnResult(sqlmock.NewResult(0, 1))
							historyWrite(m, true)
						}
					}
				}
			}
			if want != nil {
				m.ExpectRollback()
			} else {
				m.ExpectCommit()
				q := m.ExpectQuery(getOverrideDetailsQuery).WithArgs(int64(12), int64(7))
				if name == "details error" {
					q.WillReturnError(errDBFailure)
					want = errDBFailure
				} else {
					q.WillReturnRows(overrideRows())
				}
			}
			got, err := r.SetOverride(context.Background(), 5, 12, model.UserRef{UserID: 7, Email: "user@example.com"}, true)
			if !errors.Is(err, want) {
				t.Fatalf("got %v want %v", err, want)
			}
			if err == nil && (got.UserID != 7 || !got.Enabled) {
				t.Fatal(got)
			}
		})
	}
}
func TestDeleteOverrideTransaction(t *testing.T) {
	for _, name := range []string{"success", "already absent", "delete error", "touch error"} {
		t.Run(name, func(t *testing.T) {
			r, m := newRepository(t)
			beginAdmin(m)
			m.ExpectQuery(lockConfigQuery).WithArgs(int64(12)).WillReturnRows(configRows("null"))
			q := m.ExpectQuery(deleteOverrideQuery).WithArgs(int64(12), int64(7))
			var want error
			switch name {
			case "already absent":
				q.WillReturnError(sql.ErrNoRows)
			case "delete error":
				q.WillReturnError(errDBFailure)
				want = errDBFailure
			default:
				q.WillReturnRows(sqlmock.NewRows([]string{"enabled", "email"}).AddRow(true, "user@example.com"))
				touch := m.ExpectExec(touchConfigQuery).WithArgs(int64(12), int64(5))
				if name == "touch error" {
					touch.WillReturnError(errDBFailure)
					want = errDBFailure
				} else {
					touch.WillReturnResult(sqlmock.NewResult(0, 1))
					historyWrite(m, true)
				}
			}
			if want != nil {
				m.ExpectRollback()
			} else {
				m.ExpectCommit()
			}
			if err := r.DeleteOverride(context.Background(), 5, 12, 7); !errors.Is(err, want) {
				t.Fatalf("got %v want %v", err, want)
			}
		})
	}
}
