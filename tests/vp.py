"""The least of Wayland that a virtual mouse needs. Copied from
syncshell-testing-beds/e2e/harness/vp.py."""

import os, socket, struct, sys, time

def pad(b):
    return b + b"\0" * ((4 - len(b) % 4) % 4)

def wstr(s):
    b = s.encode() + b"\0"
    return struct.pack("<I", len(b)) + pad(b)

class Conn:
    def __init__(self):
        rd = os.environ["XDG_RUNTIME_DIR"]
        name = os.environ.get("WAYLAND_DISPLAY", "wayland-1")
        self.s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        self.s.connect(os.path.join(rd, name))
        self.next_id = 2
        self.buf = b""
        self.globals = {}
        self.done = set()

    def new_id(self):
        i = self.next_id
        self.next_id += 1
        return i

    def send(self, obj, op, payload=b""):
        size = 8 + len(payload)
        self.s.sendall(struct.pack("<II", obj, (size << 16) | op) + payload)

    def roundtrip(self):
        cb = self.new_id()
        self.send(1, 0, struct.pack("<I", cb))
        while cb not in self.done:
            self.read_events()

    def read_events(self):
        data = self.s.recv(65536)
        if not data:
            raise SystemExit("wayland connection closed")
        self.buf += data
        while len(self.buf) >= 8:
            obj, so = struct.unpack("<II", self.buf[:8])
            size, op = so >> 16, so & 0xFFFF
            if len(self.buf) < size:
                break
            body = self.buf[8:size]
            self.buf = self.buf[size:]
            if obj == 1 and op == 0:
                o, code, ln = struct.unpack("<III", body[:12])
                raise SystemExit(f"wayland error obj={o} code={code}: {body[12:12+ln-1].decode()}")
            if obj == self.registry and op == 0:
                gname, ln = struct.unpack("<II", body[:8])
                iface = body[8:8 + ln - 1].decode()
                off = 8 + ln + ((4 - ln % 4) % 4)
                ver, = struct.unpack("<I", body[off:off + 4])
                self.globals[iface] = (gname, ver)
            elif obj not in (1, self.registry) and op == 0:
                self.done.add(obj)

    def setup(self):
        self.registry = self.new_id()
        self.send(1, 1, struct.pack("<I", self.registry))
        self.roundtrip()

    def bind(self, iface, ver):
        gname, gver = self.globals[iface]
        oid = self.new_id()
        self.send(self.registry, 0, struct.pack("<I", gname) + wstr(iface) +
                  struct.pack("<II", min(ver, gver), oid))
        return oid

def ms():
    return int(time.monotonic() * 1000) & 0xFFFFFFFF
