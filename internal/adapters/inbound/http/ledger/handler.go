package ledger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/clodoaldomarques/core-sdk/pkg/zap/logger"
	"github.com/clodoaldomarques/ledger-events/internal/adapters/inbound/http/shared"
	"github.com/clodoaldomarques/ledger-events/internal/core/ledger/domain"
	"github.com/clodoaldomarques/ledger-events/internal/core/ledger/ports"
	"github.com/labstack/echo/v4"
)

type Handler struct {
	uc ports.EventUseCase
}

func NewHandler(uc ports.EventUseCase) *Handler {
	return &Handler{uc: uc}
}

func (h Handler) CreateEvent(c echo.Context) error {
	orgID, cid := shared.GetHeaders(c)
	ctx := c.Request().Context()

	evt := new(EventRequest)
	if err := bindEventRequest(c, evt); err != nil {
		var validationErr domain.ErrValidation
		if errors.As(err, &validationErr) {
			return shared.MapError(c, err)
		}
		return err
	}

	if err := evt.Validate(); err != nil {
		return shared.MapError(c, err)
	}

	saved, err := h.uc.CreateEvent(ctx, cid, evt.ToEntity(orgID), evt.Amounts, evt.Fees)
	if err != nil {
		return shared.MapError(c, err)
	}

	return c.JSON(http.StatusCreated, buildEventResponse(saved))
}

func (h Handler) ListEvents(c echo.Context) error {
	orgID, cid := shared.GetHeaders(c)
	ctx := c.Request().Context()

	if strings.TrimSpace(orgID) == "" {
		return c.JSON(http.StatusUnauthorized, shared.ErrResponse{Message: "missing tenant"})
	}

	filter, err := parseListFilter(c.QueryParams(), orgID)
	if err != nil {
		return mapListError(c, ctx, cid, orgID, err)
	}

	events, hasMore, err := h.uc.ListEvents(ctx, cid, orgID, filter)
	if err != nil {
		return mapListError(c, ctx, cid, orgID, err)
	}

	resp := ListEventsResponse{
		Events: make([]EventListItemResponse, 0, len(events)),
		Pagination: PaginationResponse{
			Limit:   filter.Limit,
			Offset:  filter.Offset,
			HasMore: hasMore,
		},
	}
	for _, e := range events {
		resp.Events = append(resp.Events, buildEventListItemResponse(e))
	}

	return c.JSON(http.StatusOK, resp)
}

func mapListError(c echo.Context, ctx context.Context, cid, orgID string, err error) error {
	var validationErr domain.ErrValidation
	if errors.As(err, &validationErr) {
		return c.JSON(http.StatusBadRequest, shared.ErrResponse{Message: validationErr.Error()})
	}

	logger.Error(ctx, "error on list events", logger.Fields{
		"cid":    cid,
		"org_id": orgID,
		"error":  err.Error(),
	})
	return c.JSON(http.StatusInternalServerError, shared.ErrResponse{Message: "internal server error"})
}

// bindEventRequest keeps the existing bad-request behavior for malformed JSON
// while mapping a non-string JSON account_id to the documented validation error.
func bindEventRequest(c echo.Context, dst *EventRequest) error {
	body, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return echo.ErrBadRequest
	}
	c.Request().Body = io.NopCloser(bytes.NewReader(body))

	if err := c.Bind(dst); err != nil {
		var payload map[string]json.RawMessage
		if json.Unmarshal(body, &payload) == nil {
			if raw, ok := payload["account_id"]; ok && (len(raw) == 0 || raw[0] != '"') {
				return domain.ErrValidation{Msg: "account_id must be a valid UUID"}
			}
		}
		return echo.ErrBadRequest
	}
	return nil
}
