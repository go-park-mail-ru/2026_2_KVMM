package search

import "context"

const BackfillPageSize = 500

// Backfill upserts one page at a time without deleting the live index.
func Backfill[T any](ctx context.Context, load func(context.Context, int, int) ([]T, error), index func(context.Context, []T) error) (int, error) {
	count := 0
	for {
		if err := ctx.Err(); err != nil {
			return count, err
		}
		items, err := load(ctx, count, BackfillPageSize)
		if err != nil {
			return count, err
		}
		if len(items) == 0 {
			return count, nil
		}
		if err = index(ctx, items); err != nil {
			return count, err
		}
		count += len(items)
		if len(items) < BackfillPageSize {
			return count, nil
		}
	}
}
