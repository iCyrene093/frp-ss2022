package features

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/onsi/ginkgo/v2"

	"github.com/fatedier/frp/test/e2e/framework"
	"github.com/fatedier/frp/test/e2e/framework/consts"
	"github.com/fatedier/frp/test/e2e/pkg/port"
)

var _ = ginkgo.Describe("[Feature: SS2022]", ginkgo.Label("v1"), func() {
	f := framework.NewDefaultFramework()

	for _, method := range []string{
		"2022-blake3-aes-128-gcm",
		"2022-blake3-aes-256-gcm",
		"2022-blake3-chacha20-poly1305",
	} {
		for _, mode := range []string{"tcp", "tcp-no-mux", "tcp-no-tls", "tcp-v2", "kcp", "quic", "websocket", "wss"} {
			ginkgo.It(method+"/"+mode, func() {
				size := 32
				if method == "2022-blake3-aes-128-gcm" {
					size = 16
				}
				encryption := fmt.Sprintf("ss2022Method = %q\nss2022Password = %q\n",
					method, base64.StdEncoding.EncodeToString(make([]byte, size)))
				server := strings.ReplaceAll(consts.DefaultServerConfig, "ss2022Bypass = 1", encryption)
				client := strings.ReplaceAll(consts.DefaultClientConfig, "ss2022Bypass = 1", encryption)
				protocol := mode
				if strings.HasPrefix(mode, "tcp-") {
					protocol = "tcp"
				}
				client += fmt.Sprintf("\ntransport.protocol = %q\n", protocol)
				var tlsClient string
				switch mode {
				case "tcp-no-mux":
					server += "\ntransport.tcpMux = false\n"
					client += "\ntransport.tcpMux = false\n"
				case "tcp-no-tls":
					client += "\ntransport.tls.enable = false\n"
				case "tcp-v2":
					client += "\ntransport.wireProtocol = \"v2\"\n"
				case "kcp":
					server += fmt.Sprintf("\nkcpBindPort = {{ .%s }}\n", consts.PortServerName)
				case "quic":
					server += fmt.Sprintf("\nquicBindPort = {{ .%s }}\n", consts.PortServerName)
				case "wss":
					tlsPort := port.GenName("SS2022WSS")
					client = strings.ReplaceAll(client,
						fmt.Sprintf("serverPort = {{ .%s }}", consts.PortServerName),
						fmt.Sprintf("serverPort = {{ .%s }}", tlsPort))
					tlsClient = strings.ReplaceAll(consts.DefaultClientConfig, "ss2022Bypass = 1", encryption)
					tlsClient += fmt.Sprintf(`
[[proxies]]
name = "ss2022-wss-termination"
type = "tcp"
remotePort = {{ .%s }}
[proxies.plugin]
type = "https2http"
localAddr = "127.0.0.1:{{ .%s }}"
`, tlsPort, consts.PortServerName)
				}
				tcpPort := port.GenName("SS2022TCP")
				udpPort := port.GenName("SS2022UDP")
				client += fmt.Sprintf(`
[[proxies]]
name = "ss2022-tcp"
type = "tcp"
localPort = {{ .%s }}
remotePort = {{ .%s }}
[[proxies]]
name = "ss2022-udp"
type = "udp"
localPort = {{ .%s }}
remotePort = {{ .%s }}
`, framework.TCPEchoServerPort, tcpPort, framework.UDPEchoServerPort, udpPort)
				if tlsClient != "" {
					f.RunProcesses(server, []string{tlsClient}, framework.WithReadyProxies(0, "ss2022-wss-termination"))
					f.RunClients([]string{client})
				} else {
					f.RunProcesses(server, []string{client})
				}
				framework.NewRequestExpect(f).PortName(tcpPort).Ensure()
				framework.NewRequestExpect(f).Protocol("udp").PortName(udpPort).Ensure()
			})
		}
	}
})
