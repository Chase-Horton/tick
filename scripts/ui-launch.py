#!/usr/bin/env python3
"""Times `tk ui` from exec to its first frame: a pty sized 120x40, a clock
started before fork, stopped when the tree header's text arrives. It answers
the background colour and cursor queries Bubble Tea's init sends, as a
terminal does; without an answer the program waits five seconds. Prints mean,
p95 and max over N runs and exits 1 when the mean is above the gate.

usage: ui-launch.py [-n runs] [--gate ms] -- tk ui"""
import fcntl, os, pty, select, signal, statistics, struct, sys, termios, time

args = sys.argv[1:]
runs, gate = 30, 50.0
while args and args[0] != "--":
    flag, value, args = args[0], args[1], args[2:]
    if flag == "-n":
        runs = int(value)
    elif flag == "--gate":
        gate = float(value)
argv = args[1:]
marker = b"tab switches"
times = []
for _ in range(runs):
    t0 = time.perf_counter()
    pid, fd = pty.fork()
    if pid == 0:
        fcntl.ioctl(0, termios.TIOCSWINSZ, struct.pack("HHHH", 40, 120, 0, 0))
        os.execvp(argv[0], argv)
    buf, first, answered = b"", None, set()
    while first is None:
        ready, _, _ = select.select([fd], [], [], 3)
        if not ready:
            break
        try:
            buf += os.read(fd, 1 << 16)
        except OSError:
            break
        if b"\x1b]11;?" in buf and b"osc" not in answered:
            os.write(fd, b"\x1b]11;rgb:1e1e/1e1e/2e2e\x1b\\")
            answered.add(b"osc")
        if b"\x1b[6n" in buf and b"dsr" not in answered:
            os.write(fd, b"\x1b[1;1R")
            answered.add(b"dsr")
        if marker in buf:
            first = (time.perf_counter() - t0) * 1000
    os.kill(pid, signal.SIGKILL)
    os.waitpid(pid, 0)
    os.close(fd)
    if first is None:
        sys.exit("no first frame within 3 s; output: %r" % buf[-300:])
    times.append(first)
times.sort()
mean = statistics.mean(times)
print("launch to first frame over %d runs: mean %.1f ms, p50 %.1f, p95 %.1f, max %.1f" % (
    runs, mean, times[len(times) // 2], times[int(len(times) * 0.95) - 1], times[-1]))
sys.exit(0 if mean <= gate else 1)
