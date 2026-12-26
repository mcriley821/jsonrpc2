# Upgrading

## 1.0 to 1.1

### Code that may need changes

- **Handler errors no longer close the connection.** The error is logged and the peer gets an `InternalError` reply. Typed handlers can still return an `Error` to choose the reply. To close the connection, return a `ShouldCloseError`:

  ```go
  return &jsonrpc2.ShouldCloseError{Err: err}
  ```

- **`Close` no longer waits for handlers to return**, so it can be called from a handler. To let handlers finish first, use `Shutdown`. To only wait for them to return, receive from `Done` after `Close`.
- **`Conn` has a new `Shutdown` method.** Your own implementations of `Conn`, such as test mocks, need to add it.
- **Numeric request IDs are now `json.Number`** instead of `float64`, so large IDs keep their exact value. This affects type assertions on `Request.ID()`.
- **Registering a nil handler on a `Mux` now panics.**

### Other behavior changes

- Requests always get a reply. If a handler returns without replying, the peer gets an `InternalError`.
- Handler panics are recovered and logged, and the peer gets an `InternalError`. They used to crash the process. Set `WithLogger` to see them.
- Malformed messages get an `InvalidRequest` reply instead of closing the connection. Invalid JSON still closes it.
- A request with `"id": null` is treated as a request, not a notification. Its `ID()` is `json.RawMessage("null")`.
- A request sent to a `HandleNotification` method gets an `InvalidRequest` reply, and the handler isn't called.
