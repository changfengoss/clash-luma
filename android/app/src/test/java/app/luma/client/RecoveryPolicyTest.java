package app.luma.client;

import java.util.Arrays;
import java.util.ArrayList;
import java.util.List;

public final class RecoveryPolicyTest {
    public static void main(String[] args) {
        for (int level : new int[]{0,5,20,40}) assert !RecoveryPolicy.memoryPressure(level);
        for (int level : new int[]{10,15,60,80}) assert RecoveryPolicy.memoryPressure(level);
        RecoveryPolicy link = new RecoveryPolicy();
        assert link.available("wifi") == 0;
        assert link.available("wifi") == 0;
        int first = link.available("cell");
        assert link.current(first);
        assert link.lost("wifi") == 0;
        assert link.current(first) && !link.offline();
        int second = link.available("wifi");
        assert !link.current(first) && link.current(second);
        assert link.lost("wifi") > 0 && link.offline();
        assert !link.current(second);
        int afterGap = link.available("wifi");
        assert link.current(afterGap) && !link.offline();
        assert link.available("wifi") == 0;
        List<String> ips = Arrays.asList("v4", "v6");
        List<String> dns = new ArrayList<>(Arrays.asList("a", "b"));
        assert link.properties("wifi", ips, dns) == 0;
        assert link.properties("wifi", Arrays.asList("v6", "v4"), dns) == 0;
        dns.set(0, "c");
        int renewal = link.properties("wifi", ips, dns);
        assert link.current(renewal);
        assert link.properties("cell", ips, Arrays.asList("stale")) == 0;
        assert link.properties("wifi", ips, dns) == 0 && link.current(renewal);
        int reordered = link.properties("wifi", ips, Arrays.asList("b", "c"));
        assert !link.current(renewal) && link.current(reordered);
        int newAddress = link.properties("wifi", Arrays.asList("v6"), Arrays.asList("b", "c"));
        assert !link.current(reordered) && link.current(newAddress);
        link.lost("wifi");
        assert link.properties("wifi", ips, dns) == 0 && link.offline();
        int restored = link.available("cell");
        assert link.properties("cell", ips, dns) == 0 && link.current(restored);
        int portal = link.capabilities("cell", true, false);
        assert portal > restored && !link.current(portal) && link.offline();
        assert link.capabilities("wifi", false, true) == 0;
        assert link.capabilities("cell", true, false) == 0;
        int verified = link.capabilities("cell", false, true);
        assert verified > portal && link.current(verified) && !link.offline();
        assert link.capabilities("cell", false, true) == 0;
        RecoveryPolicy initialLoss = new RecoveryPolicy();
        initialLoss.lost(null);
        assert initialLoss.offline();
        assert initialLoss.current(initialLoss.available("cell"));
        for (int flags = 0; flags < 16; ++flags) {
            assert RecoveryPolicy.mayRestore((flags & 1)!=0, (flags & 2)!=0,
                    (flags & 4)!=0, (flags & 8)!=0) == (flags == 15);
        }
        int count = 0;
        for (long expected : new long[] {1000, 3000, 9000}) {
            count = RecoveryPolicy.next(1000, count, 1000 + count * 10000);
            assert RecoveryPolicy.delay(count) == expected;
        }
        assert RecoveryPolicy.next(1000, count, 600999) == 0;
        assert RecoveryPolicy.next(1000, count, 601000) == 1;
        assert RecoveryPolicy.next(1000, count, 0) == 1;
        assert RecoveryPolicy.delay(0) < 0 && RecoveryPolicy.delay(4) < 0;
        System.out.println("Verified handover ordering, IP and DNS renewal, offline return, permission gates and retry budget");
    }
}
