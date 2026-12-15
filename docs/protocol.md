# Protocol: wfc-gpsp

Internal HTTP defaults to WFC_HTTP_ADDR=:20201. GET /healthz is unauthenticated;
protocol/internal paths require WFC_INTERNAL_KEY. Console HTTP reaches this owner
through wfc-nas; TCP/UDP ports belong directly to their protocol's container.
Runtime frontend/backend net/rpc endpoints stay on loopback inside each TCP
service container. Restarting another protocol does not restart these sockets.

## GameSpy TCP framing

The frontend buffers each connection until a complete `\final\`-terminated
request is available. It forwards consecutive requests in order and keeps an
unfinished tail for the next read. Disconnecting discards that tail.

Each request, including its terminator, must fit in 64 KiB, the standard Go
`bufio.Scanner` buffer limit. Oversized requests close the connection without
forwarding the incomplete request to the backend. A truncated request at
end-of-stream also closes the connection without being parsed.
