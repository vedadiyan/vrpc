# Running on Kubernetes

vRPC handlers run on Vapor servers, so the [Vapor guide](https://github.com/vedadiyan/vapor/blob/master/docs/kubernetes.md) applies. It covers shutdown, probes, NATS, networking and security, and has a complete [example](https://github.com/vedadiyan/vapor/tree/master/examples/kubernetes) with a `Dockerfile` and manifests.

Bind the handlers to servers that are wrapped in middleware, and run them with `vapor.App`:

    collector, err := metrics.New(prometheus.DefaultRegisterer)
    if err != nil {
        return err
    }

    admin := http.New()
    if err := admin.HandleFunc("GET /metrics", metrics.Handler(prometheus.DefaultGatherer)); err != nil {
        return err
    }

    api := vapor.Use(
        http.New(http.WithMaxBodyBytes(1<<20)),
        vapor.RequestID(),
        tracing.New("http"),
        collector.Middleware("http"),
        vapor.Logger(slog.Default()),
        vapor.Timeout(10*time.Second),
    )
    if err := vrpc.Bind(api); err != nil {
        return err
    }

    app := vapor.NewApp(vapor.WithHealthServer(admin, ":8081"))
    app.Add(api, ":8080")
    return app.Run(context.Background())

This gives you the following:

- `/livez` and `/readyz` on port 8081 for the probes, and `/metrics` for Prometheus.
- On SIGTERM, the pod stops being ready, keeps serving for 5 seconds, and then waits up to 20 seconds for running services.
- Services receive a context with the deadline and the trace. Pass it on to databases and other services.

Notes for services:

- **Check the dependencies that a service cannot work without** with `app.Health().AddCheck`.
- **Respect the context.** A deadline does not stop a service that ignores it.
- **Limit the size of requests.** Bodies are read into memory, and HTTP has no limit by default.
- **Use a queue group on NATS** with `nats.NewWithQueue`. Otherwise every replica runs the service for each message.
- **Log in JSON** with `slog.SetDefault`. vRPC logs unexpected errors through the default logger, with the name of the service and the ID of the request.
