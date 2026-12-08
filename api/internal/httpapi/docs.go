package httpapi

import "net/http"

// docsPage loads Swagger UI from a CDN. The version is pinned and each file has
// an integrity hash, so the browser refuses a file that was changed: these
// scripts run on the API's own origin and can use the session cookie.
const docsPage = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Marketplace API</title>
<link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5.36.0/swagger-ui.css"
  integrity="sha384-z/AtSaOHGn5MJ5auAHXUypohywlIWLBZo1jeGmhdpVIbCnFhxAH92cwdV41oyINc" crossorigin="anonymous">
</head>
<body>
<div id="swagger-ui"></div>
<script src="https://unpkg.com/swagger-ui-dist@5.36.0/swagger-ui-bundle.js"
  integrity="sha384-fUpRgC19yPykTqzdrUbdAg8NTiu16NEKf9U12J+IJWCg8/1mEI8f2+PEIz60Wyd+" crossorigin="anonymous"></script>
<script>
  // validatorUrl null: never send the spec to the online validator.
  SwaggerUIBundle({ url: "/openapi.yaml", dom_id: "#swagger-ui", validatorUrl: null });
</script>
</body>
</html>
`

// Option adds an optional feature to NewHandler.
type Option func(*http.ServeMux)

// WithDocs serves Swagger UI at GET /docs and spec, an OpenAPI document in
// YAML, at GET /openapi.yaml. It is for development only, so it is off unless
// asked for. It returns the Option to pass to NewHandler.
func WithDocs(spec []byte) Option {
	return func(mux *http.ServeMux) {
		mux.Handle("GET /docs", serveStatic("text/html; charset=utf-8", []byte(docsPage)))
		mux.Handle("GET /openapi.yaml", serveStatic("application/yaml", spec))
	}
}

// serveStatic returns a handler that answers every request with body, labelled
// as contentType.
func serveStatic(contentType string, body []byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(body)
	})
}
