package app.luma.client;

import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;

// Pure state transitions. The VPN service owns the timers and session tokens.
final class RecoveryPolicy {
    private static final long[] DELAYS = {1000, 3000, 9000};
    private static final long WINDOW_MS = 600000L;
    private Object path;
    // In-memory comparison only. DNS order matters, address enumeration order does not.
    private Set<?> addresses;
    private List<?> servers;
    private boolean lost, portal, validated;
    private int revision;

    int lost(Object network) {
        if (path != null && !path.equals(network)) return 0; // late loss of the previous path
        path = null;
        addresses = null;
        servers = null;
        lost = true;
        return ++revision;
    }

    int available(Object network) {
        if (network.equals(path)) return 0;
        boolean refresh = path != null || lost;
        lost = false;
        path = network;
        portal = validated = false;
        addresses = null;
        servers = null;
        ++revision;
        return refresh ? revision : 0;
    }

    int properties(Object network, List<?> ips, List<?> dns) {
        if (path == null || !path.equals(network)) return 0;
        Set<?> next = new HashSet<>(ips);
        boolean refresh = addresses != null && (!addresses.equals(next) || !servers.equals(dns));
        addresses = next;
        servers = new ArrayList<>(dns);
        return refresh ? ++revision : 0;
    }

    // Some networks require a sign-in page. Never infer loss from a
    // missing validation flag alone (private networks can block the test).
    int capabilities(Object network, boolean captive, boolean verified) {
        if (path == null || !path.equals(network)) return 0;
        boolean changed = portal != captive || (!validated && verified && !captive);
        portal = captive;
        validated = verified;
        return changed ? ++revision : 0;
    }

    boolean owns(Object network) { return path != null && path.equals(network); }
    boolean current(int value) { return !offline() && value != 0 && value == revision; }
    boolean offline() { return lost || portal; }

    // At most three reservations in a ten-minute window. Persist the budget
    // before trying, so a crashing service cannot reset it by relaunching.
    static int next(long start, int attempts, long now) {
        if (now < start || now - start >= WINDOW_MS) return 1;
        return attempts >= 0 && attempts < DELAYS.length ? attempts + 1 : 0;
    }

    // RUNNING_LOW / RUNNING_CRITICAL or MODERATE and above. UI_HIDDEN
    // and ordinary background transitions are not memory-pressure signals.
    static boolean memoryPressure(int level) {
        return (level >= 10 && level < 20) || level >= 60;
    }

    static long delay(int attempt) {
        return attempt > 0 && attempt <= DELAYS.length ? DELAYS[attempt - 1] : -1;
    }

    static boolean mayRestore(boolean enabled, boolean armed, boolean consent, boolean authorized) {
        return enabled && armed && consent && authorized;
    }
}
