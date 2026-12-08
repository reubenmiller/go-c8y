package measurements

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// CountOptions are the options of [Service.Count]: the filters of
// [ListOptions]. The pagination fields are ignored.
type CountOptions = ListOptions

// Count returns the number of measurements which match the filters of opt.
//
// The platform has no count endpoint for measurements, so the request is the list
// request with pageSize=1 and withTotalPages=true, and the count is
// statistics.totalPages: one page per item. The request has no revert parameter. The platform counts the
// matching items for every call, so a count of a large collection can be slow.
// A response without statistics.totalPages fails with an error which wraps
// core.ErrNoTotal, not with the count 0.
func (s *Service) Count(ctx context.Context, opt CountOptions) op.Result[int64] {
	opt, err := s.resolveSource(ctx, opt)
	if err != nil {
		return httpcore.FailedBefore[int64](err)
	}
	opt.PaginationOptions = pagination.PaginationOptions{PageSize: 1, WithTotalPages: true}
	return httpcore.ExecuteTotal(ctx, httpcore.NewCountRequest(s.svc.Client, apiMeasurements, opt, "revert"))
}
