//go:build integration

package integration

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

func TestIntegrationTimescaleDB(t *testing.T) {
	tsTargets := slices.DeleteFunc(slices.Clone(targets), func(tgt target) bool { return !tgt.timescale })
	if len(tsTargets) == 0 {
		t.Fatal("targets has no entry with timescale = true, want at least one")
	}

	for _, tgt := range tsTargets {
		t.Run(tgt.name, func(t *testing.T) {
			pool := setupPool(t, tgt)
			t.Cleanup(func() {
				if _, err := pool.Exec(context.Background(), "DROP TABLE IF EXISTS ts_hyper, ts_plain"); err != nil {
					t.Errorf("Exec(drop ts_hyper, ts_plain) error = %v, want nil", err)
				}
			})
			for _, stmt := range []string{
				"DROP TABLE IF EXISTS ts_hyper, ts_plain",
				"CREATE TABLE ts_hyper (time timestamptz NOT NULL, value double precision)",
				"CREATE TABLE ts_plain (time timestamptz NOT NULL, value double precision)",
				"SELECT create_hypertable('ts_hyper', by_range('time'))",
				"INSERT INTO ts_hyper SELECT ts, extract(minute FROM ts) FROM generate_series('2023-12-24 14:00:00+00'::timestamptz, '2023-12-24 14:59:00+00', interval '1 minute') AS ts",
				"INSERT INTO ts_plain SELECT ts, extract(minute FROM ts) FROM generate_series('2023-12-24 14:00:00+00'::timestamptz, '2023-12-24 14:59:00+00', interval '1 minute') AS ts",
			} {
				if _, err := pool.Exec(t.Context(), stmt); err != nil {
					t.Fatalf("Exec(%q) error = %v, want nil", stmt, err)
				}
			}

			const sql = "SELECT $__timeGroupAlias(time,'5m'), avg(value) AS value FROM %s WHERE $__timeFilter(time) GROUP BY 1 ORDER BY 1"
			hyperSQL := fmt.Sprintf(sql, "ts_hyper")
			plainSQL := fmt.Sprintf(sql, "ts_plain")

			hyper := query(t, newDatasource(t, instanceSettings(t, tgt, map[string]any{"timescaledb": true}), 1000), "time_series", hyperSQL)
			plain := query(t, newDatasource(t, instanceSettings(t, tgt, map[string]any{"timescaledb": false}), 1000), "time_series", plainSQL)
			for _, r := range []struct {
				sql string
				res backend.DataResponse
			}{{hyperSQL, hyper}, {plainSQL, plain}} {
				if r.res.Error != nil {
					t.Fatalf("QueryData(%q) error = %v, want nil", r.sql, r.res.Error)
				}
				if len(r.res.Frames) == 0 {
					t.Fatalf("QueryData(%q) frames = 0, want at least 1", r.sql)
				}
			}

			hyperPoints := framePoints(t, hyper.Frames[0])
			if diff := cmp.Diff(framePoints(t, plain.Frames[0]), hyperPoints); diff != "" {
				t.Errorf("QueryData(ts_hyper) points mismatch (-want +got):\n%s", diff)
			}
			if got, want := len(hyperPoints), 12; got != want {
				t.Errorf("QueryData(%q) points = %d, want %d", hyperSQL, got, want)
			}

			for _, c := range []struct {
				sql  string
				res  backend.DataResponse
				want bool
			}{{hyperSQL, hyper, true}, {plainSQL, plain, false}} {
				meta := c.res.Frames[0].Meta
				if meta == nil {
					t.Errorf("QueryData(%q) frame meta = nil, want non-nil", c.sql)
					continue
				}
				if got := strings.Contains(meta.ExecutedQueryString, "time_bucket("); got != c.want {
					t.Errorf("QueryData(%q) executed query %q contains time_bucket( = %v, want %v", c.sql, meta.ExecutedQueryString, got, c.want)
				}
			}
		})
	}
}

type point struct {
	T time.Time
	V float64
}

func framePoints(t testing.TB, frame *data.Frame) []point {
	t.Helper()
	var timeField, valueField *data.Field
	for _, f := range frame.Fields {
		switch f.Type() {
		case data.FieldTypeTime, data.FieldTypeNullableTime:
			timeField = f
		case data.FieldTypeFloat64, data.FieldTypeNullableFloat64:
			valueField = f
		default:
			t.Fatalf("framePoints(%s) field %q type = %s, want time or float64", frame.Name, f.Name, f.Type())
		}
	}
	if timeField == nil || valueField == nil {
		t.Fatalf("framePoints(%s) fields = %d, want one time field and one float64 field", frame.Name, len(frame.Fields))
	}

	points := make([]point, frame.Rows())
	for i := range points {
		ts, tsOK := timeField.ConcreteAt(i)
		v, vOK := valueField.ConcreteAt(i)
		if !tsOK || !vOK {
			t.Fatalf("framePoints(%s) row %d = (%v, %v), want non-null time and value", frame.Name, i, ts, v)
		}
		points[i] = point{T: ts.(time.Time), V: v.(float64)}
	}
	return points
}
