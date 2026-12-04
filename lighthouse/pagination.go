package lighthouse

import (
	"context"
	"encoding/base64"
	"strconv"
	"strings"
)

// pageArgs reads the page size and page number, checked against the limits like Lighthouse.
func pageArgs(p *pagination, args Row) (first, page int, err error) {
	if value, ok := toInt64(args["first"]); ok && args["first"] != nil {
		first = int(value)
	}
	if first < 0 {
		return 0, 0, NewClientError("Requested pagination amount must be non-negative, got %d.", first)
	}
	if p.maxCount > 0 && first > p.maxCount {
		return 0, 0, NewClientError("Maximum number of %d requested items exceeded, got %d. Fetch smaller chunks.", p.maxCount, first)
	}
	page = 1
	if p.kind == connectionKind {
		after := 0
		if cursor, ok := args["after"].(string); ok {
			after = decodeCursor(cursor)
		}
		if first > 0 && after > 0 {
			page = (first + after) / first
		}
		return first, page, nil
	}
	if value, ok := toInt64(args["page"]); ok && args["page"] != nil && value > 0 {
		page = int(value)
	}
	return first, page, nil
}

func decodeCursor(cursor string) int {
	data, err := base64.StdEncoding.DecodeString(cursor)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func encodeCursor(offset int) string {
	return base64.StdEncoding.EncodeToString([]byte(strconv.Itoa(offset)))
}

// paginate runs a paginated query: a count (except for SIMPLE) and the page.
func paginate(ctx context.Context, ds DataSource, q Query, p *pagination, args Row) (any, error) {
	first, page, err := pageArgs(p, args)
	if err != nil {
		return nil, err
	}
	total := 0
	if p.kind != simpleKind {
		count := q.Clone()
		count.Orders, count.Limit, count.Offset = nil, 0, 0
		result, err := ds.Aggregate(ctx, count, Aggregate{Function: AggCount, Column: "*"})
		if err != nil {
			return nil, err
		}
		if len(result) > 0 {
			if n, ok := toInt64(result[0].Value); ok {
				total = int(n)
			}
		}
	}
	var rows []Row
	if first > 0 {
		pageQuery := q.Clone()
		pageQuery.Limit = first
		if p.kind == simpleKind {
			pageQuery.Limit = first + 1
		}
		pageQuery.Offset = (page - 1) * first
		rows, err = ds.Select(ctx, pageQuery)
		if err != nil {
			return nil, err
		}
	}
	return paginatorValue(rows, total, first, page, p.kind), nil
}

// paginatorValue builds the paginator, simple paginator or connection object for a page of rows.
func paginatorValue(rows []Row, total, first, page int, kind paginationKind) Row {
	offset := (page - 1) * first
	simpleMore := false
	if kind == simpleKind && len(rows) > first {
		rows = rows[:first]
		simpleMore = true
	}
	count := len(rows)
	var firstItem, lastItem any
	if count > 0 {
		firstItem = offset + 1
		lastItem = offset + count
	}
	lastPage := 1
	if first > 0 && total > 0 {
		lastPage = (total + first - 1) / first
	}
	hasMore := first > 0 && page < lastPage
	if kind == simpleKind {
		hasMore = simpleMore
	}

	switch kind {
	case connectionKind:
		edges := make([]any, len(rows))
		for i, row := range rows {
			edges[i] = Row{"node": row, "cursor": encodeCursor(offset + 1 + i)}
		}
		var startCursor, endCursor any
		if count > 0 {
			startCursor = encodeCursor(offset + 1)
			endCursor = encodeCursor(offset + count)
		}
		return Row{
			"pageInfo": Row{
				"hasNextPage": hasMore, "hasPreviousPage": page > 1,
				"startCursor": startCursor, "endCursor": endCursor,
				"total": total, "count": count, "currentPage": page, "lastPage": lastPage,
			},
			"edges": edges,
		}
	case simpleKind:
		return Row{
			"paginatorInfo": Row{
				"count": count, "currentPage": page, "firstItem": firstItem, "lastItem": lastItem,
				"perPage": first, "hasMorePages": hasMore,
			},
			"data": rowsToAny(rows),
		}
	default:
		return Row{
			"paginatorInfo": Row{
				"count": count, "currentPage": page, "firstItem": firstItem, "hasMorePages": hasMore,
				"lastItem": lastItem, "lastPage": lastPage, "perPage": first, "total": total,
			},
			"data": rowsToAny(rows),
		}
	}
}
