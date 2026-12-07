## SS2022 transport encryption

This fork enables SS2022 encryption for frpc/frps control and work connections by default. Add the same two top-level settings to both existing configurations.

```toml
ss2022Method = "2022-blake3-aes-256-gcm"
ss2022Password = "REPLACE_WITH_A_BASE64_ENCODED_32_BYTE_RANDOM_KEY"
```

Generate a 32-byte key with `openssl rand -base64 32`. The packaged sample configurations read the key from `FRP_SS2022_PASSWORD`.

- `ss2022Bypass` defaults to `0` and may be omitted. Both method and password are required in this mode.
- Set `ss2022Bypass = 1` to use upstream frp transport behavior and allow method and password to be omitted. Configure this on both modified peers, or on the modified peer when connecting to an upstream binary.
- Supported methods are `2022-blake3-aes-128-gcm` with a 16-byte key, and `2022-blake3-aes-256-gcm` or `2022-blake3-chacha20-poly1305` with a 32-byte key. Keys use Base64 encoding.
- Encryption covers TCP, KCP, WebSocket, WSS and QUIC while retaining the existing TLS settings. WSS uses the existing TLS termination proxy arrangement.
- Legacy INI uses `ss2022_method`, `ss2022_password` and `ss2022_bypass` in `[common]`. CLI mode accepts the corresponding underscore flags.
- Compatibility tests generate configurations for current and upstream binaries separately, including bypass only for current binaries.

The SS2022 implementation uses `sing` and `sing-shadowsocks` under GPL-3.0-or-later. The binary archives include dependency license notices. The attached source archive includes the application source, vendored Go dependencies and dashboard assets.

## Features

* frpc can verify server certificates using system CAs, optionally combined with CAs from `trustedCaFile`.
* `frpc reload` now refreshes certificate files for unchanged `https2http` and `https2https` proxies without interrupting existing connections. Failed refreshes keep the previous certificate and report the error in proxy status and logs while reload still succeeds.
* Added `metricsServer` to both frps and frpc, a separate listener for health checks, metrics and optional profiling that does not expose the dashboard or the admin API. It is disabled unless `metricsServer.port` is set, defaults to `127.0.0.1`, and has its own credentials and TLS. Setting the port serves `/metrics` on both: frps exposes runtime and business metrics, so `enablePrometheus` is not needed there, and frpc exposes Go runtime metrics only, without linking an extra metrics library.

  The `/healthz`, `/metrics` and pprof endpoints on `webServer`, `webServer.pprofEnable` and `enablePrometheus` still work but are deprecated: configure `metricsServer` instead. They will continue to work until v0.80.0 is released, and may be removed in v0.80.0 or later.

## Fixes

* Fixed proxy and visitor configuration changes being lost when reloading frpc during reconnection.
* Updated yamux to fix a 100% CPU busy loop after a session shuts down and a session close that could hang when the underlying connection (for example WebSocket) blocks on a write, which could also delay reconnection.
* frps now closes the multiplexed session of a replaced or failed control connection immediately, releasing its streams and work connections instead of keeping them until keepalive times out.
* Fixed a data race when frpc updates log prefixes while other goroutines are logging, which could crash the process.
* Fixed HTTPS and tcpmux route listeners leaving a pending connection open when the listener is removed during connection handoff; the connection is now closed instead of leaving the client to wait for a read timeout.
