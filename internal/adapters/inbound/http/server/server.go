package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/clodoaldomarques/core-sdk/pkg/auth"
	otelecho "github.com/clodoaldomarques/core-sdk/pkg/otel/echo"
	"github.com/clodoaldomarques/core-sdk/pkg/otel/tracer"
	"github.com/clodoaldomarques/core-sdk/pkg/zap/logger"
	"github.com/clodoaldomarques/ledger-events/internal/adapters/inbound/http/ledger"
	"github.com/clodoaldomarques/ledger-events/internal/adapters/inbound/http/shared"
	"github.com/clodoaldomarques/ledger-events/internal/core/ledger/ports"
	"github.com/go-playground/validator"
	"github.com/labstack/echo/v4"
)

type Server struct {
	http   *echo.Echo
	health ports.HealthChecker
}

func New(handler *ledger.Handler, health ports.HealthChecker) *Server {
	s := Server{
		http:   echo.New(),
		health: health,
	}
	s.routes(handler)
	return &s
}

func (s *Server) routes(handler *ledger.Handler) {
	s.http.Validator = &CustomValidator{validator: validator.New()}

	// tracer interceptor
	s.http.Use(tracer.Interceptor())

	// logger interceptor
	s.http.Use(logger.Interceptor())

	s.http.Use(otelecho.Interceptor())

	// auth interceptor: exige o tenant injetado pelo gateway. O org_id dos
	// eventos vem do header e nunca do body, então não há checagem de body.
	s.http.Use(auth.InterceptorWithConfig(auth.InterceptorConfig{
		SkipPaths: []string{"/health/live", "/health/ready"},
	}))

	// Health
	s.http.GET("/health/live", s.Liveness)
	s.http.GET("/health/ready", s.Readiness)

	// Events
	s.http.POST("/v1/ledger/events", handler.CreateEvent)
	s.http.GET("/v1/ledger/events", handler.ListEvents)
}

func (s Server) Start(port int) error {
	return s.http.Start(fmt.Sprintf(":%d", port))
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}

func (s *Server) Liveness(c echo.Context) error {
	return c.NoContent(http.StatusOK)
}

func (s *Server) Readiness(c echo.Context) error {
	ctx, cancel := context.WithTimeout(
		c.Request().Context(),
		500*time.Millisecond,
	)
	defer cancel()

	if err := s.health.Health(ctx); err != nil {
		return c.NoContent(http.StatusServiceUnavailable)
	}

	return c.NoContent(http.StatusOK)
}

type CustomValidator struct {
	validator *validator.Validate
}

func (cv *CustomValidator) Validate(i interface{}) error {
	if err := cv.validator.Struct(i); err != nil {
		return err
	}

	r, ok := i.(shared.EntityRequest)
	if !ok {
		return nil
	}

	if err := r.Validate(); err != nil {
		return err
	}
	return nil
}
