package app.luma.client;

public final class UpdatePolicyTest {
    public static void main(String[] args) {
        for (String path : new String[]{"offline", "portal", "unknown", "validated", "unverified"}) {
            for (int i = 0; i < 4; i++) {
                boolean only = (i & 1) != 0, free = (i & 2) != 0;
                boolean ok = UpdatePolicy.allows(path, only, free);
                if ("offline".equals(path) || "portal".equals(path)) assert !ok;
                else if (only) assert ok == free;
                else assert ok;
            }
        }
        System.out.println("Scheduled update policy OK");
    }
}
