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

## Improvements

* Reduced CPU and memory overhead when forwarding UDP packets with the binary codec.

## Fixes

* Fixed a port allocation race in frps where two proxies could be assigned the same port when a proxy reused its reserved port.
* frps now releases listeners that were already opened when service initialization fails.
* Fixed tcpmux and HTTP virtual-host listeners not closing their underlying listener when the muxer failed to start, and made WebSocket listener shutdown release the underlying listener.
* Fixed `pprof_enable` in the legacy server configuration being ignored unless dashboard TLS was enabled.
* xtcp now only serves QUIC connections from the peer address obtained during NAT hole punching.
* Fixed frps delaying new WebSocket and KCP client connections while it waited for the first byte of an idle connection.
* Fixed HTTP vhost requests that match no route being forwarded to the reverse proxy; they now receive a 404 response directly.
* frps now closes a multiplexed connection that opens more than two streams before login or that does not complete login within 30 seconds, and bounds the time it spends writing pre-login error replies.
* Fixed tcpmux httpconnect proxies ignoring `httpPassword` when `httpUser` was empty, so no authentication was performed; either configured field now enables authentication.
* Updated yamux to v0.3.1, which rejects window updates that would overflow a stream's send window.
* Fixed xtcp visitor `allowUsers` not being enforced when the hole punching session was created directly.
