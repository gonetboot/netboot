// Copyright Netboot Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package initializers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// slowQuery is how long a query may take before it is worth a warning.
const slowQuery = 200 * time.Millisecond

// queryLog has GORM log as the rest of the server does. Its own logger writes lines of text
// that nothing can parse into the middle of a JSON log.
type queryLog struct {
	log *slog.Logger
}

// LogMode does nothing: how much is logged is the logger's to say.
func (q queryLog) LogMode(logger.LogLevel) logger.Interface { return q }

func (q queryLog) Info(ctx context.Context, format string, args ...any) {
	q.log.InfoContext(ctx, fmt.Sprintf(format, args...))
}

func (q queryLog) Warn(ctx context.Context, format string, args ...any) {
	q.log.WarnContext(ctx, fmt.Sprintf(format, args...))
}

func (q queryLog) Error(ctx context.Context, format string, args ...any) {
	q.log.ErrorContext(ctx, fmt.Sprintf(format, args...))
}

// Trace is given every query once it is done.
//
// The query is logged with a question mark for each value, because the values can be
// password hashes and answer files: see ParamsFilter.
func (q queryLog) Trace(ctx context.Context, begin time.Time, query func() (string, int64), err error) {
	took := time.Since(begin)
	level, what := slog.LevelDebug, "query"
	switch {
	// Looking for something that is not there is how half of all questions are asked, and a
	// client that went away is no fault of the query.
	case err != nil && !errors.Is(err, gorm.ErrRecordNotFound) && !errors.Is(err, context.Canceled):
		level, what = slog.LevelError, "query failed"
	case took > slowQuery:
		level, what = slog.LevelWarn, "slow query"
	}
	if !q.log.Enabled(ctx, level) {
		return
	}
	sql, rows := query()
	attrs := []any{"duration_ms", took.Milliseconds(), "rows", rows, "sql", sql}
	if err != nil {
		attrs = append(attrs, "error", err)
	}
	q.log.Log(ctx, level, what, attrs...)
}

// ParamsFilter keeps the values out of what Trace is given.
func (q queryLog) ParamsFilter(_ context.Context, sql string, _ ...any) (string, []any) {
	return sql, nil
}
