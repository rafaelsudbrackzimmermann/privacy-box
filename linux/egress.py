"""No TAP or IP forwarding. Enforce SNI for opencode.ai and optional public-only HTTP(S) proxy."""
from ipaddress import ip_address
import select
import socket
import socketserver
import ssl
import threading
from urllib.parse import urlsplit

DOMAIN = "opencode.ai"
WEB_PORTS = {80, 443}


def public(addr):
    try:
        ip = ip_address(addr)
    except ValueError:
        return False
    return ip.version == 4 and ip.is_global and not (ip.is_multicast or ip.is_reserved)


def resolve_public(host, port):
    if not host or port not in WEB_PORTS:
        raise ValueError("destino/porta bloqueado")
    if host.startswith("[") or ":" in host:
        raise ValueError("IPv6 bloqueado")
    try:
        ip = ip_address(host)
    except ValueError:
        ip = None
    if ip is not None:
        if not public(host):
            raise ValueError("IP privado bloqueado")
        return host
    ips = [a[4][0] for a in socket.getaddrinfo(host, port, socket.AF_INET, socket.SOCK_STREAM)]
    if not ips or not all(map(public, ips)):
        raise ValueError("DNS privado ou reservado")
    return ips[0]


def splice(c, remote, initial=b""):
    if initial:
        remote.sendall(initial)
    while True:
        ready, _, _ = select.select([c, remote], [], [], 180)
        if not ready:
            return
        for src in ready:
            data = src.recv(65536)
            if not data:
                return
            (remote if src is c else c).sendall(data)


def greeting(client):
    # Let OpenSSL decode the SNI. Never send the synthetic server's response.
    names = []
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ctx.sni_callback = lambda _s, host, _c: names.append(host)
    bio = ssl.MemoryBIO()
    parser = ctx.wrap_bio(bio, ssl.MemoryBIO(), server_side=True)
    data = b""
    while len(data) < 65536:
        part = client.recv(4096)
        if not part:
            break
        data += part
        bio.write(part)
        try:
            parser.do_handshake()
        except ssl.SSLWantReadError:
            continue
        except ssl.SSLError:
            if names == [DOMAIN]:
                return data
        break
    raise ValueError("ClientHello/SNI bloqueado")


def read_head(client, limit=16384):
    buf = b""
    while b"\r\n\r\n" not in buf:
        if len(buf) >= limit:
            raise ValueError("cabeçalho grande demais")
        part = client.recv(4096)
        if not part:
            break
        buf += part
    head, sep, rest = buf.partition(b"\r\n\r\n")
    if not sep:
        raise ValueError("requisição HTTP incompleta")
    return head.decode("latin1"), rest


class Tunnel(socketserver.BaseRequestHandler):
    def handle(self):
        c = self.request
        c.settimeout(10)
        try:
            start = greeting(c)
            # Connect to the literal address just checked, never resolve twice.
            ip = resolve_public(DOMAIN, 443)
            with socket.create_connection((ip, 443), timeout=20) as remote:
                splice(c, remote, start)
        except (OSError, ValueError) as e:
            print("relay:", e, flush=True)


class Proxy(socketserver.BaseRequestHandler):
    """Public-only HTTP/HTTPS proxy (ports 80/443). Blocks loopback, LAN, metadata and IPv6."""
    def handle(self):
        c = self.request
        c.settimeout(15)
        try:
            head, rest = read_head(c)
            lines = head.split("\r\n")
            method, target, version = lines[0].split(" ", 2)
            if not version.startswith("HTTP/1."):
                raise ValueError("versão HTTP não suportada")
            if method == "CONNECT":
                if ":" not in target:
                    raise ValueError("CONNECT sem porta")
                host, port_s = target.rsplit(":", 1)
                port = int(port_s)
                ip = resolve_public(host, port)
                with socket.create_connection((ip, port), timeout=20) as remote:
                    c.sendall(b"HTTP/1.1 200 Connection Established\r\n\r\n")
                    splice(c, remote, rest)
            else:
                u = urlsplit(target)
                if u.scheme != "http" or not u.hostname:
                    raise ValueError("somente HTTP ou CONNECT")
                port = u.port or 80
                ip = resolve_public(u.hostname, port)
                path = (u.path or "/") + (f"?{u.query}" if u.query else "")
                hdrs = [h for h in lines[1:] if h and not h.lower().startswith(("proxy-", "connection:"))]
                if not any(h.lower().startswith("host:") for h in hdrs):
                    hdrs.append(f"Host: {u.netloc}")
                hdrs.append("Connection: close")
                req = (f"{method} {path} {version}\r\n" + "\r\n".join(hdrs) + "\r\n\r\n").encode("latin1") + rest
                with socket.create_connection((ip, port), timeout=20) as remote:
                    splice(c, remote, req)
        except (OSError, ValueError) as e:
            try:
                c.sendall(b"HTTP/1.1 403 Forbidden\r\nConnection: close\r\nContent-Length: 0\r\n\r\n")
            except OSError:
                pass
            print("proxy:", e, flush=True)


class Relay(socketserver.ThreadingUnixStreamServer):
    daemon_threads = True

    def start(self):
        threading.Thread(target=self.serve_forever, args=(0.1,), daemon=True).start()
