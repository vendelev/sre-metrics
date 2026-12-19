package bootstrap

import (
	"net/http"

	"go.uber.org/dig"

	"github.com/vendelev/sre-metrics/pkg/httproute"
)

type rootHandlerIn struct {
	dig.In

	Routes  []httproute.Route `group:"http-routes"`
	Tracing *tracing
}

// rootHandler адаптирует группу маршрутов DI к generic-конструктору
func rootHandler(in rootHandlerIn) (http.Handler, error) {
	handler, err := httproute.NewRouter(in.Routes)
	if err != nil {
		return nil, err
	}
	return in.Tracing.handler(handler), nil
}
